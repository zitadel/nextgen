package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/ianlancetaylor/jsonschema"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/maputil"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	PrefixJSONSchema ResourcePrefix = "sch"
)

// JSONSchemaKind is the `kind` a stored schema document declares. It is the
// discriminator the meta-schemas are keyed on, not the `kind` of a create
// request — `schema-url` describes how a schema was supplied, and the document
// fetched from that URL declares its own kind like any other.
//
//go:generate go tool enumer -type JSONSchemaKind -trimprefix JSONSchemaKind -linecomment -sql
type JSONSchemaKind uint8

const (
	// JSONSchemaKindUnknown is recorded when a schema is persisted without its
	// document being parsed, so no declared kind was ever read. Filtering by
	// kind never matches it.
	JSONSchemaKindUnknown    JSONSchemaKind = iota // unknown
	JSONSchemaKindUserSchema                       // user-schema
)

func ErrJSONSchemaNotFound() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("not_found"), "schema not found", nil, nil)
}

func ErrJSONSchemaInvalid() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("invalid_request"), "invalid request", nil, nil)
}

func ErrJSONSchemaAlreadyExists() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("already_exists"), "a schema with the given id already exists", nil, nil)
}

// ErrJSONSchemaRevisionConflict reports that another revision of the same
// object type already holds this creation timestamp. Which of the two is the
// latest would be undecidable, so the loser is rejected and the caller can
// simply retry.
func ErrJSONSchemaRevisionConflict() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("revision_conflict"), "another revision of the same object type was created at the same instant", nil, nil)
}

func ErrJSONSchemaPermissionDenied() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("permission_denied"), "the schema management API requires the project secret", nil, nil)
}

// The fetch_* errors report why ingesting a caller-supplied schema URL (or a
// $ref it follows) was refused. The caller chose the URL, so each failure
// mode gets its own code and the failing URL rides along as details.

func ErrJSONSchemaFetchDenied() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("fetch_denied"), "the schema URL resolves to an address blocked by the egress policy", nil, nil)
}

func ErrJSONSchemaFetchTooLarge() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("fetch_too_large"), "the schema or a document it refers to is too large", nil, nil)
}

func ErrJSONSchemaFetchTooManyRedirects() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("fetch_too_many_redirects"), "fetching the schema URL exceeded the redirect limit", nil, nil)
}

func ErrJSONSchemaFetchDowngrade() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("fetch_downgrade"), "fetching the schema URL was redirected from https to http, which is not allowed", nil, nil)
}

func ErrJSONSchemaFetchTimeout() Error {
	return newError(PrefixJSONSchema.ErrorCodePrefix("fetch_timeout"), "fetching the schema URL timed out", nil, nil)
}

// SchemaFetchDetails names the URL a fetch_* error is about — the submitted
// URL or a nested $ref target (ADR 030: details are explicitly attached,
// caller-supplied data only).
type SchemaFetchDetails struct {
	URL string `json:"url"`
}

var absoluteScheme = regexp.MustCompile(`^https?://`)

type JSONSchema struct {
	ProjectID  string
	URL        string
	ObjectType *string
	Kind       JSONSchemaKind
	CreatedAt  time.Time
	Schema     []byte
	InUse      *bool
}

// Document parses the stored schema document.
func (s *JSONSchema) Document() (*jsonschema.Schema, error) {
	var document *jsonschema.Schema
	if err := json.Unmarshal(s.Schema, &document); err != nil {
		return nil, err
	}
	return document, nil
}

// Title is the document's `title`, the name a person gives the schema. Empty
// when the document carries none or cannot be read.
func (s *JSONSchema) Title() string {
	var root struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(s.Schema, &root); err != nil {
		return ""
	}
	return root.Title
}

// JSONSchemaField enumerates the fields of JSONSchema which can be used for
// filtering and ordering in list operations.
type JSONSchemaField uint8

const (
	JSONSchemaFieldUnspecified JSONSchemaField = iota
	JSONSchemaFieldProjectID
	JSONSchemaFieldURL
	JSONSchemaFieldObjectType
	JSONSchemaFieldCreatedAt
	JSONSchemaFieldKind
)

func NewJSONSchema(projectID string, schemabs []byte) (_ *JSONSchema, err error) {
	var schema map[string]any
	if err := json.Unmarshal(schemabs, &schema); err != nil {
		return nil, ErrJSONSchemaInvalid().WithParent(err)
	}

	schemaID, _ := maputil.Get[string](schema, "$id")

	if props, ok := maputil.Get[map[string]any](schema, "properties"); ok {
		if _, ok := maputil.Get[any](props, "id"); ok {
			return nil, ErrJSONSchemaInvalid().WithMessage("schema cannot have property id")
		}
		if _, ok := maputil.Get[any](props, "metadata"); ok {
			return nil, ErrJSONSchemaInvalid().WithMessage("schema cannot have property metadata")
		}
	}

	var objectType *string
	if ot, ok := maputil.Get[string](schema, "objectType"); ok {
		objectType = &ot
	}

	// A document declaring no kind, or one this server does not know, is
	// rejected by the meta-schema moments later — but NewJSONSchema runs first,
	// so an unrecognised value maps to unknown rather than failing here.
	kind := JSONSchemaKindUnknown
	if k, ok := maputil.Get[string](schema, "kind"); ok {
		if parsed, err := JSONSchemaKindString(k); err == nil {
			kind = parsed
		}
	}

	return &JSONSchema{
		ProjectID:  projectID,
		URL:        schemaID,
		ObjectType: objectType,
		Kind:       kind,
		CreatedAt:  time.Now().UTC(),
		Schema:     schemabs,
	}, nil
}

// JSONSchemaStore is the persistence port for JSON schemas used by
// [JSONSchemaResolver] and service callers that only need get/create.
// Because schema validation happens on data writes in domain logic,
// schemas are immutable. They can only be created and deleted (if no data
// references them). Schemas can use versioned URLs to support multiple
// versions of the same schema.
//
// Method names match the v2 statement surface so pool/tx statements satisfy
// this interface without an adapter.
type JSONSchemaStore interface {
	GetJSONSchemaByID(ctx context.Context, projectID, schemaID string) (*JSONSchema, error)
	CreateJSONSchema(ctx context.Context, schema *JSONSchema) error
}

const (
	DefaultMaxJSONSchemaResolveDepth = 10
	// DefaultJSONSchemaResolveTimeout bounds one whole schema ingest,
	// $ref chain included, so resolve depth cannot multiply the egress
	// client's per-request timeout into sequential waits (#1114).
	DefaultJSONSchemaResolveTimeout = 30 * time.Second

	// maxSchemaDocuments and maxSchemaBytes are the limits of [CheckSchemaSize].
	maxSchemaDocuments = 50
	maxSchemaBytes     = 256 << 10

	// The cache counts schemas, whatever their size, so those of more than
	// largeSchemaBytes have one of their own with room for cachedLargeSchemas.
	largeSchemaBytes   = 8 << 10
	cachedLargeSchemas = 16

	// jsonSchemaResolverCacheKeySep separates project ID and schema URL in [JSONSchemaResolverCacheKey].
	// Project IDs must not contain this rune (true for typical IDs).
	jsonSchemaResolverCacheKeySep = "\x00"
)

// builtinSchemas maps relative schema filename (e.g. "user-schema.json") to raw JSON bytes.
var builtinSchemas map[string][]byte

func init() {
	m := make(map[string][]byte)
	entries, err := fs.ReadDir(apischemas.FS, ".")
	if err != nil {
		panic(fmt.Sprintf("domain: read builtin schemas: %v", err))
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := apischemas.FS.ReadFile(e.Name())
		if err != nil {
			panic(fmt.Sprintf("domain: read builtin schema %q: %v", e.Name(), err))
		}
		m[e.Name()] = raw
	}
	if len(m) == 0 {
		panic("domain: no builtin JSON schemas found")
	}
	builtinSchemas = m
}

// jsonSchemaResolverCacheKey is the string used as an LRU key for a resolved schema for this project and URL.
func jsonSchemaResolverCacheKey(projectID, schemaURL string) string {
	return projectID + jsonSchemaResolverCacheKeySep + schemaURL
}

// JSONSchemaResolver retrieves JSON schemas by their URL recursively,
// starting from the given schema URL and following all references in the schema.
// It uses a [JSONSchemaStore] to load and persist them, and may keep resolved
// schemas in memory.
type JSONSchemaResolver struct {
	// cache of fully resolved JSON schemas,
	// keyed by projectID and schemaURL; nil for a resolver that ingests, whose
	// schemas are not stored yet
	cache *lru.TwoQueueCache[string, *jsonschema.Schema]
	// largeCache is the cache of schemas of more than largeSchemaBytes.
	largeCache      *lru.Cache[string, *jsonschema.Schema]
	maxResolveDepth int
	resolveTimeout  time.Duration
	httpClient      *http.Client
	// builtinBases is the namespace of product-built-in schemas: the configured
	// public base and the other [KnownBuiltinSchemaBases]. When disabled, builtin
	// embedded schemas are off and resolution uses only the store / HTTP ingest.
	builtinBases BuiltinSchemaBases
}

// NewJSONSchemaResolver wires a resolver with an optional LRU cache, resolve limits,
// an optional HTTP client for ingestion, and an optional builtinPublicBase URL.
// Without a cache it compiles a schema each time, as a resolver must whose
// schemas may not be stored in the end.
// When builtinPublicBase is non-nil, schema URLs under that prefix, or under one
// of the other [KnownBuiltinSchemaBases], are loaded from embedded templates
// instead of the database; they are not persisted via [JSONSchemaStore.CreateJSONSchema].
// No URL under those bases is ever fetched over HTTP.
// Persistence is supplied per [JSONSchemaResolver.Resolve] call via [JSONSchemaStore].
// resolveTimeout bounds one whole [JSONSchemaResolver.Resolve] call including
// every $ref fetch; 0 means [DefaultJSONSchemaResolveTimeout]. [CheckSchemaSize]
// limits a schema with everything it refers to; the size of one response is the
// httpClient's job (MaxBodySize when built from [httputil.ClientConfig]).
func NewJSONSchemaResolver(
	cache *lru.TwoQueueCache[string, *jsonschema.Schema],
	maxResolveDepth int,
	resolveTimeout time.Duration,
	httpClient *http.Client,
	builtinPublicBase *url.URL,
) *JSONSchemaResolver {
	if maxResolveDepth == 0 {
		maxResolveDepth = DefaultMaxJSONSchemaResolveDepth
	}
	if resolveTimeout == 0 {
		resolveTimeout = DefaultJSONSchemaResolveTimeout
	}
	var bases BuiltinSchemaBases
	if builtinPublicBase != nil {
		bases = BuiltinSchemaBasesFor(builtinPublicBase.String())
	}
	largeCache, err := lru.New[string, *jsonschema.Schema](cachedLargeSchemas)
	if err != nil {
		panic(err)
	}
	return &JSONSchemaResolver{
		cache:           cache,
		largeCache:      largeCache,
		maxResolveDepth: maxResolveDepth,
		resolveTimeout:  resolveTimeout,
		httpClient:      httpClient,
		builtinBases:    bases,
	}
}

// Resolve retrieves a JSON schema by its URL recursively,
// starting from the given schema URL and following all references in the schema.
// It first tries to find the fully resolved schema in the cache.
// If not found in the cache, it looks for the schema and all its references by URL from the store.
// When the resolver has an HTTP client, it can fetch a missing schema from its URL and persist it.
func (r *JSONSchemaResolver) Resolve(
	ctx context.Context,
	store JSONSchemaStore,
	projectID string,
	schemaURL string,
	rootSchema []byte,
) (*jsonschema.Schema, error) {
	cacheKey := jsonSchemaResolverCacheKey(projectID, schemaURL)
	if r.cache != nil {
		if schema, ok := r.cache.Get(cacheKey); ok {
			return schema, nil
		}
		if schema, ok := r.largeCache.Get(cacheKey); ok {
			return schema, nil
		}
	}
	// One envelope over the whole $ref chain: without it, resolve depth
	// multiplies the egress client's per-request timeout into sequential
	// waits (#1114). Only the ingest path can egress, so the storage-only
	// resolver stays unbounded.
	if r.httpClient != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.resolveTimeout)
		defer cancel()
	}
	schema, size, err := r.resolveRecursively(ctx, store, projectID, schemaURL, 0, rootSchema, nil)
	if err != nil {
		return nil, err
	}
	// Compilation itself does no I/O and never observes ctx, so the
	// envelope could expire between the last fetch and this point; an
	// expired resolve must fail, not be cached as success. ctx.Err alone
	// misses that: it reports a deadline only once the runtime has fired
	// the deadline's timer, which can trail the deadline itself, so the
	// deadline is read against the clock too. Returned raw (not classified
	// into a fetch_* code): the schema service classifies it, so operations
	// whose resolver cannot egress never advertise fetch errors in their
	// inferred error sets.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= 0 {
		return nil, context.DeadlineExceeded
	}
	switch {
	case r.cache == nil:
	case size > largeSchemaBytes:
		r.largeCache.Add(cacheKey, schema)
	default:
		r.cache.Add(cacheKey, schema)
	}
	return schema, nil
}

// Timeout is how long one [JSONSchemaResolver.Resolve] may take to fetch. A
// caller that resolves several schemas for one request gives them this long
// together.
func (r *JSONSchemaResolver) Timeout() time.Duration {
	return r.resolveTimeout
}

// resolveRecursively also returns the size of all documents it compiled.
func (r *JSONSchemaResolver) resolveRecursively(
	ctx context.Context,
	store JSONSchemaStore,
	projectID string,
	schemaURL string,
	depth int,
	schemaData []byte,
	cache map[string]*jsonschema.Schema,
) (_ *jsonschema.Schema, size int, _ error) {
	// this cache is used for resolved schemas during recursive resolution;
	// if a schema is referenced again or self-referenced,
	// the already-resolved schema is returned, preventing infinite recursion.
	if cache == nil {
		cache = make(map[string]*jsonschema.Schema)
	}
	// The jsonschema library flattens loader errors into strings, so a typed
	// fetch error (fetch_denied, fetch_timeout, ...) raised while chasing a
	// $ref would not survive schema.Resolve. Capture the first one, prefer it
	// over the flattened wrapper, and load nothing after it.
	var loadErr error
	documents := 0
	count := func(url string, data []byte) error {
		documents++
		size += len(data)
		err := CheckSchemaSize(url, documents, size)
		if err != nil && r.httpClient == nil {
			// Stored before there was a limit: the request that uses it is not at
			// fault.
			return ErrInternal(err).WithMessage("the stored schema is too large")
		}
		return err
	}
	if len(schemaData) > 0 {
		if err := count(schemaURL, schemaData); err != nil {
			return nil, 0, err
		}
	}
	loader := func(url string) (data []byte, _ error) {
		if loadErr == nil {
			data, loadErr = r.loadSchemaPayload(ctx, store, projectID, url)
		}
		if loadErr == nil {
			loadErr = count(url, data)
		}
		return data, loadErr
	}
	schema, err := compileSchema(schemaURL, schemaData, depth, r.maxResolveDepth, cache, loader)
	if err != nil {
		if loadErr != nil {
			if domErr, ok := errors.AsType[Error](loadErr); ok {
				return nil, 0, domErr
			}
			// A nested lookup that observed the envelope's deadline must
			// stay recognizable too, or the service reports internal
			// instead of a timeout.
			if errors.Is(loadErr, context.DeadlineExceeded) {
				return nil, 0, loadErr
			}
		}
		return nil, 0, err
	}
	return schema, size, nil
}

// CheckSchemaSize limits a schema together with every document it refers to,
// and what one request fetches. schemaURL is the document that went over the
// limit.
func CheckSchemaSize(schemaURL string, documents, size int) error {
	if documents <= maxSchemaDocuments && size <= maxSchemaBytes {
		return nil
	}
	return ErrJSONSchemaFetchTooLarge().
		WithMessage(fmt.Sprintf("a schema and the documents it refers to may be at most %d documents and %d bytes together", maxSchemaDocuments, maxSchemaBytes)).
		WithDetails(SchemaFetchDetails{URL: redactSchemaURL(schemaURL)})
}

func (r *JSONSchemaResolver) loadSchemaPayload(ctx context.Context, store JSONSchemaStore, projectID, schemaURL string) ([]byte, error) {
	if relPath, ok := r.builtinBases.RelPath(schemaURL); ok {
		if _, isBuiltin := builtinSchemas[relPath]; isBuiltin {
			// Rendered under the URL that was asked for, so a legacy base
			// yields a document whose $id and $refs stay under that base.
			return loadBuiltinSchemaBytes(relPath, schemaURL)
		}
	}
	return r.getFromDatabase(ctx, store, projectID, schemaURL)
}

func loadBuiltinSchemaBytes(relPath, canonicalSchemaURL string) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteBuiltinJSONSchema(&buf, relPath, canonicalSchemaURL); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteBuiltinJSONSchema renders a built-in JSON schema to w.
// schemaPath is the URL path after the configured public base, including the .json filename
// (for example user/v1/user.schema.json for URL https://iam.example.com/schema/user/v1/user.schema.json
// when the public base is https://iam.example.com/schema).
// canonicalDocumentURL must be the absolute schema URL used as JSON Schema $id and for resolution
// (typically the request URL used to serve this document).
//
// The hosted cloud publishes the built-ins rendered the same way, by
// scripts/render-builtin-schemas.mjs; a change here belongs there too.
func WriteBuiltinJSONSchema(w io.Writer, schemaPath string, canonicalDocumentURL string) error {
	raw, ok := builtinSchemas[schemaPath]
	if !ok {
		return fmt.Errorf("unknown builtin JSON schema path %q", schemaPath)
	}

	base, err := url.Parse(canonicalDocumentURL)
	if err != nil {
		return fmt.Errorf("invalid canonicalDocumentURL %q: %w", canonicalDocumentURL, err)
	}
	if !base.IsAbs() {
		return fmt.Errorf("canonicalDocumentURL %q must be absolute", canonicalDocumentURL)
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse builtin schema %q: %w", schemaPath, err)
	}
	doc["$id"] = canonicalDocumentURL

	resolved, err := resolveRefs(doc, base)
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(resolved)
}

func isRelativeRef(ref string) bool {
	// Leave JSON Pointer anchors (#/...) and absolute URIs alone
	if len(ref) == 0 || ref[0] == '#' {
		return false
	}
	return !absoluteScheme.MatchString(ref)
}

// resolveRefs walks a parsed JSON document and rewrites relative $ref values
// (e.g. "auth-method.json") to absolute URLs using baseURL as the prefix.
func resolveRefs(node any, base *url.URL) (any, error) {
	var walk func(any) (any, error)
	walk = func(node any) (any, error) {
		switch v := node.(type) {
		case map[string]any:
			out := make(map[string]any, len(v))
			for key, val := range v {
				if key == "$ref" {
					if ref, ok := val.(string); ok && isRelativeRef(ref) {
						resolved, err := base.Parse(ref)
						if err != nil {
							return nil, fmt.Errorf("resolve $ref %q: %w", ref, err)
						}
						out[key] = resolved.String()
						continue
					}
				}
				walked, err := walk(val)
				if err != nil {
					return nil, err
				}
				out[key] = walked
			}
			return out, nil
		case []any:
			out := make([]any, len(v))
			for i, item := range v {
				walked, err := walk(item)
				if err != nil {
					return nil, err
				}
				out[i] = walked
			}
			return out, nil
		default:
			return v, nil
		}
	}
	return walk(node)
}

func (r *JSONSchemaResolver) getFromDatabase(ctx context.Context, store JSONSchemaStore, projectID, schemaURL string) ([]byte, error) {
	dbSchema, err := r.builtinBases.GetJSONSchema(ctx, store, projectID, schemaURL)
	if err == nil {
		return dbSchema.Schema, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return nil, err
	}
	if r.httpClient == nil {
		return nil, fmt.Errorf("schema not found in database: %w", err)
	}
	// The built-in namespace names documents, it does not locate them: a
	// project without the row has nothing to fetch, and a legacy base is not
	// ours to fetch from.
	if _, inNamespace := r.builtinBases.RelPath(schemaURL); inNamespace {
		return nil, fmt.Errorf("schema not found in database: %w", err)
	}

	data, err := r.resolveFromURL(ctx, schemaURL)
	if err != nil {
		return nil, err
	}
	// TODO(#812): a fetched document is persisted without being parsed or
	// validated, so its declared kind is never read and ObjectType/CreatedAt go
	// unset too. #812 routes this path through NewJSONSchema and settles how a
	// $ref fragment differs from a root schema; until then the kind is unknown.
	dbSchema = &JSONSchema{
		ProjectID: projectID,
		URL:       schemaURL,
		Kind:      JSONSchemaKindUnknown,
		Schema:    data,
	}
	if err := store.CreateJSONSchema(ctx, dbSchema); err != nil {
		return nil, err
	}
	return data, nil
}

func (r *JSONSchemaResolver) resolveFromURL(ctx context.Context, url string) ([]byte, error) {
	data, err := httputil.Get(ctx, url, r.httpClient, "application/json")
	if err != nil {
		return nil, classifyFetchError(url, err)
	}
	return data, nil
}

// classifyFetchError maps hardened-client failures onto distinct fetch_*
// error codes so the caller learns exactly why the URL it chose (or a $ref
// inside it) was refused. Anything else passes through for the service
// layer's internal-error fallback.
func classifyFetchError(schemaURL string, err error) error {
	var denied *httputil.AddressDeniedError
	var domErr Error
	switch {
	case errors.As(err, &denied):
		domErr = ErrJSONSchemaFetchDenied()
	case errors.Is(err, httputil.ErrResponseTooLarge):
		domErr = ErrJSONSchemaFetchTooLarge()
	case errors.Is(err, httputil.ErrTooManyRedirects):
		domErr = ErrJSONSchemaFetchTooManyRedirects()
	case errors.Is(err, httputil.ErrHTTPSDowngrade):
		domErr = ErrJSONSchemaFetchDowngrade()
	case isFetchTimeout(err):
		domErr = ErrJSONSchemaFetchTimeout()
	default:
		return err
	}
	// On a redirect failure the URL that actually failed is the hop the
	// client last attempted, reported via *url.Error, not the URL the
	// caller asked for.
	failingURL := schemaURL
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.URL != "" {
		failingURL = urlErr.URL
	}
	return domErr.WithDetails(SchemaFetchDetails{URL: redactSchemaURL(failingURL)}).WithParent(err)
}

// redactSchemaURL strips userinfo, query, and fragment before a failing URL
// enters client-facing details (ADR 030; ADR 061 decision 8): a $ref or
// redirect target is not necessarily caller-chosen and may embed credentials
// or signed tokens. An unparseable string passes through, since it then
// cannot carry structured components either.
func redactSchemaURL(schemaURL string) string {
	u, err := url.Parse(schemaURL)
	if err != nil {
		return schemaURL
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// isFetchTimeout matches both the resolve envelope's context deadline and the
// client's own per-request and dial timeouts.
func isFetchTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func unmarshalJSONSchema(schemaURL string, data []byte) (*jsonschema.Schema, error) {
	var dst any
	if err := json.Unmarshal(data, &dst); err != nil {
		return nil, err
	}
	return jsonschema.SchemaFromJSON(schemaURL, nil, dst)
}

// compileSchema recursively compiles a JSON schema from schemaURL using loader to fetch bytes
// for any $ref targets. cache prevents infinite recursion and duplicate compilation.
func compileSchema(
	schemaURL string,
	schemaData []byte,
	depth, maxDepth int,
	cache map[string]*jsonschema.Schema,
	loader func(url string) ([]byte, error),
) (*jsonschema.Schema, error) {
	if depth > maxDepth {
		return nil, ErrMaxResolveDepthReached
	}
	if s, ok := cache[schemaURL]; ok {
		return s, nil
	}
	if len(schemaData) == 0 {
		var err error
		schemaData, err = loader(schemaURL)
		if err != nil {
			return nil, err
		}
	}
	schema, err := unmarshalJSONSchema(schemaURL, schemaData)
	if err != nil {
		return nil, err
	}
	cache[schemaURL] = schema
	err = schema.Resolve(&jsonschema.ResolveOpts{
		Loader: func(_ string, uri *url.URL) (*jsonschema.Schema, error) {
			return compileSchema(uri.String(), nil, depth+1, maxDepth, cache, loader)
		},
	})
	if err != nil {
		return nil, err
	}
	return schema, nil
}
