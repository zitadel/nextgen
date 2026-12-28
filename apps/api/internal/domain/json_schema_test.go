package domain_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	domainmock "github.com/zitadel/nextgen/internal/domain/mock"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func mustJSONSchemaCache(t *testing.T, size int) *lru.TwoQueueCache[string, *jsonschema.Schema] {
	t.Helper()
	cache, err := lru.New2Q[string, *jsonschema.Schema](size)
	require.NoError(t, err)
	return cache
}

func newTestResolver(t *testing.T, httpClient *http.Client) *domain.JSONSchemaResolver {
	t.Helper()
	return domain.NewJSONSchemaResolver(mustJSONSchemaCache(t, 128), 0, 0, httpClient, nil)
}

func newTestResolverWithDepth(t *testing.T, maxResolveDepth int, httpClient *http.Client) *domain.JSONSchemaResolver {
	t.Helper()
	return domain.NewJSONSchemaResolver(mustJSONSchemaCache(t, 128), maxResolveDepth, 0, httpClient, nil)
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	return u
}

func TestJSONSchemaResolver_Resolve(t *testing.T) {
	ctx := context.Background()
	const (
		projectID    = "proj-1"
		simpleURL    = "https://example.test/schemas/simple.json"
		simpleSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}`
	)

	tests := []struct {
		name string
		run  func(t *testing.T, ctrl *gomock.Controller)
	}{
		{
			name: "cache hit",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, simpleURL).Return(&domain.JSONSchema{
					Schema: []byte(simpleSchema),
				}, nil).Times(1)

				resolver := newTestResolver(t, nil)

				got1, err := resolver.Resolve(ctx, store, projectID, simpleURL, nil)
				require.NoError(t, err)
				require.NotNil(t, got1)

				got2, err := resolver.Resolve(ctx, store, projectID, simpleURL, nil)
				require.NoError(t, err)
				require.NotNil(t, got2)
				assert.Same(t, got1, got2)
			},
		},
		{
			name: "large schemas have a small cache of their own",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				const allowed = 16
				reads := map[string]int{}
				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, gomock.Any()).
					DoAndReturn(func(_ context.Context, _, schemaURL string) (*domain.JSONSchema, error) {
						reads[schemaURL]++
						if schemaURL == simpleURL {
							return &domain.JSONSchema{Schema: []byte(simpleSchema)}, nil
						}
						return &domain.JSONSchema{
							Schema: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$comment":"` + strings.Repeat("x", 8<<10) + `"}`),
						}, nil
					}).AnyTimes()

				resolver := newTestResolver(t, nil)
				resolve := func(schemaURL string) {
					_, err := resolver.Resolve(ctx, store, projectID, schemaURL, nil)
					require.NoError(t, err)
				}
				large := func(i int) string { return fmt.Sprintf("https://example.test/large/%d.json", i) }
				resolve(simpleURL)
				for i := range allowed {
					resolve(large(i))
					resolve(large(i))
				}
				assert.Equal(t, 1, reads[large(0)])
				resolve(large(allowed))
				resolve(large(0))
				assert.Equal(t, 2, reads[large(0)], "the oldest made room")
				resolve(simpleURL)
				assert.Equal(t, 1, reads[simpleURL])
			},
		},
		{
			name: "database hit without HTTP",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, simpleURL).Return(&domain.JSONSchema{
					Schema: []byte(simpleSchema),
				}, nil)

				resolver := newTestResolver(t, nil)

				got, err := resolver.Resolve(ctx, store, projectID, simpleURL, nil)
				require.NoError(t, err)
				require.NotNil(t, got)
			},
		},
		{
			name: "database miss without HTTP client",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, simpleURL).Return(nil, database.NewNoRowFoundError(nil))

				resolver := newTestResolver(t, nil)

				_, err := resolver.Resolve(ctx, store, projectID, simpleURL, nil)
				require.Error(t, err)
				assert.ErrorContains(t, err, "schema not found")
			},
		},
		{
			name: "database miss fetch via HTTP and persist",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(simpleSchema))
				}))
				t.Cleanup(srv.Close)

				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, srv.URL).Return(nil, database.NewNoRowFoundError(nil))
				store.EXPECT().CreateJSONSchema(gomock.Any(), gomock.AssignableToTypeOf(&domain.JSONSchema{})).
					DoAndReturn(func(_ context.Context, schema *domain.JSONSchema) error {
						assert.Equal(t, projectID, schema.ProjectID)
						assert.Equal(t, srv.URL, schema.URL)
						assert.NotNil(t, schema.Schema)
						return nil
					})

				resolver := newTestResolver(t, srv.Client())

				_, err := resolver.Resolve(ctx, store, projectID, srv.URL, nil)
				require.NoError(t, err)
			},
		},
		{
			name: "Get returns non-not-found error",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				dbErr := errors.New("db error")
				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, simpleURL).Return(nil, dbErr)

				resolver := newTestResolver(t, nil)

				_, err := resolver.Resolve(ctx, store, projectID, simpleURL, nil)
				require.Error(t, err)
				assert.Equal(t, dbErr, err)
			},
		},
		{
			name: "max resolve depth",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				const (
					urlA    = "https://example.test/a.json"
					schemaA = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$ref":"https://example.test/b.json"}`
					schemaB = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$ref":"https://example.test/c.json"}`
				)

				store := domainmock.NewMockJSONSchemaStore(ctrl)

				var getCalls int
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, gomock.Any()).DoAndReturn(
					func(_ context.Context, _, schemaURL string) (*domain.JSONSchema, error) {
						getCalls++
						switch getCalls {
						case 1:
							assert.Equal(t, urlA, schemaURL)
							return &domain.JSONSchema{Schema: []byte(schemaA)}, nil
						case 2:
							return &domain.JSONSchema{Schema: []byte(schemaB)}, nil
						default:
							t.Fatalf("unexpected GetJSONSchemaByID call %d", getCalls)
							return nil, errors.New("unexpected")
						}
					},
				).Times(2)

				resolver := newTestResolverWithDepth(t, 1, nil)

				_, err := resolver.Resolve(ctx, store, projectID, urlA, nil)
				require.Error(t, err)
				assert.ErrorContains(t, err, "max resolve depth")
				assert.Equal(t, 2, getCalls)
			},
		},
		{
			name: "Create fails after HTTP fetch",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				persistErr := errors.New("persist failed")
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(simpleSchema))
				}))
				t.Cleanup(srv.Close)

				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, srv.URL).Return(nil, database.NewNoRowFoundError(nil))
				store.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any()).Return(persistErr)

				resolver := newTestResolver(t, srv.Client())

				_, err := resolver.Resolve(ctx, store, projectID, srv.URL, nil)
				require.Error(t, err)
				assert.Equal(t, persistErr, err)
			},
		},
		{
			name: "HTTP returns body that is not a valid schema",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					// type keyword expects a string or array, not a boolean.
					_, _ = w.Write([]byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","type":true}`))
				}))
				t.Cleanup(srv.Close)

				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, srv.URL).Return(nil, database.NewNoRowFoundError(nil))
				store.EXPECT().CreateJSONSchema(gomock.Any(), gomock.AssignableToTypeOf(&domain.JSONSchema{})).Return(nil)

				resolver := newTestResolver(t, srv.Client())

				_, err := resolver.Resolve(ctx, store, projectID, srv.URL, nil)
				require.Error(t, err)
			},
		},
		{
			name: "root schema bypasses initial repository lookup",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				store := domainmock.NewMockJSONSchemaStore(ctrl)
				resolver := newTestResolver(t, nil)

				got, err := resolver.Resolve(ctx, store, projectID, simpleURL, []byte(simpleSchema))
				require.NoError(t, err)
				require.NotNil(t, got)
			},
		},
		{
			name: "invalid root schema payload returns error",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				store := domainmock.NewMockJSONSchemaStore(ctrl)
				resolver := newTestResolver(t, nil)

				_, err := resolver.Resolve(ctx, store, projectID, simpleURL, []byte(`{"type":`))
				require.Error(t, err)
			},
		},
		{
			name: "root schema with ref still resolves dependencies",
			run: func(t *testing.T, ctrl *gomock.Controller) {
				const (
					rootURL    = "https://example.test/root.json"
					refURL     = "https://example.test/ref.json"
					rootSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$ref":"https://example.test/ref.json"}`
					refSchema  = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}`
				)

				store := domainmock.NewMockJSONSchemaStore(ctrl)
				store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, refURL).Return(&domain.JSONSchema{
					Schema: []byte(refSchema),
				}, nil).Times(1)

				resolver := newTestResolver(t, nil)

				got, err := resolver.Resolve(ctx, store, projectID, rootURL, []byte(rootSchema))
				require.NoError(t, err)
				require.NotNil(t, got)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			tt.run(t, ctrl)
		})
	}
}

func TestWriteBuiltinJSONSchema(t *testing.T) {
	t.Run("writes valid JSON", func(t *testing.T) {
		var buf bytes.Buffer
		canonical := "https://example.test/app/schemas/user-schema.json"
		require.NoError(t, domain.WriteBuiltinJSONSchema(&buf, "user-schema.json", canonical))
		assert.True(t, json.Valid(buf.Bytes()))
		assert.Contains(t, buf.String(), canonical)
	})
	t.Run("unknown schema path", func(t *testing.T) {
		var buf bytes.Buffer
		err := domain.WriteBuiltinJSONSchema(&buf, "nope/not-there.json", "https://example.test/x")
		require.Error(t, err)
	})
	t.Run("relative url", func(t *testing.T) {
		var buf bytes.Buffer
		err := domain.WriteBuiltinJSONSchema(&buf, "user-schema.json", "not-absolute")
		require.Error(t, err)
		assert.ErrorContains(t, err, "must be absolute")
	})
	t.Run("invalid url", func(t *testing.T) {
		var buf bytes.Buffer
		err := domain.WriteBuiltinJSONSchema(&buf, "user-schema.json", "://bad url")
		require.Error(t, err)
		assert.ErrorContains(t, err, "invalid canonicalDocumentURL")
	})
}

func TestJSONSchemaResolver_BuiltinEmbedded(t *testing.T) {
	ctx := context.Background()
	base := mustParseURL(t, "https://example.test/app/schemas")
	full := "https://example.test/app/schemas/user-schema.json"

	t.Run("resolve skips repository", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		store := domainmock.NewMockJSONSchemaStore(ctrl)
		r := domain.NewJSONSchemaResolver(mustJSONSchemaCache(t, 128), 0, 0, nil, base)
		schema, err := r.Resolve(ctx, store, "proj-1", full, nil)
		require.NoError(t, err)
		require.NotNil(t, schema)
	})
	t.Run("URL under base but unknown path falls back to DB and errors when not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		store := domainmock.NewMockJSONSchemaStore(ctrl)
		// The same path under every other known base names the same document.
		for _, candidate := range domain.BuiltinSchemaBasesFor(base.String()).Equivalents("https://example.test/app/schemas/unknown/v.json") {
			store.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj-1", candidate).Return(nil, database.NewNoRowFoundError(nil))
		}
		r := domain.NewJSONSchemaResolver(mustJSONSchemaCache(t, 128), 0, 0, nil, base)
		_, err := r.Resolve(ctx, store, "proj-1", "https://example.test/app/schemas/unknown/v.json", nil)
		require.Error(t, err)
	})
	t.Run("schema URL equals base only falls back to DB and errors when not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		store := domainmock.NewMockJSONSchemaStore(ctrl)
		store.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj-1", base.String()).Return(nil, database.NewNoRowFoundError(nil))
		r := domain.NewJSONSchemaResolver(mustJSONSchemaCache(t, 128), 0, 0, nil, base)
		_, err := r.Resolve(ctx, store, "proj-1", base.String(), nil)
		require.Error(t, err)
	})
	t.Run("URL under base but unknown path resolves from DB when found", func(t *testing.T) {
		const userSchemaURL = "https://example.test/app/schemas/user.json"
		const userSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}`
		ctrl := gomock.NewController(t)
		store := domainmock.NewMockJSONSchemaStore(ctrl)
		store.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj-1", userSchemaURL).Return(&domain.JSONSchema{Schema: []byte(userSchema)}, nil)
		r := domain.NewJSONSchemaResolver(mustJSONSchemaCache(t, 128), 0, 0, nil, base)
		schema, err := r.Resolve(ctx, store, "proj-1", userSchemaURL, nil)
		require.NoError(t, err)
		require.NotNil(t, schema)
	})
}

func TestNewJSONSchema_ReservedProperties(t *testing.T) {
	const projectID = "proj-1"

	// The user object carries `id` and `metadata` as system-managed fields
	// (see api/openapi/endpoints/users/user.yaml), so a tenant schema must not
	// declare them itself.
	t.Run("rejected", func(t *testing.T) {
		tests := []struct {
			name    string
			schema  string
			message string
		}{
			{
				name:    "id",
				schema:  `{"type":"object","properties":{"id":{"type":"string"}}}`,
				message: "schema cannot have property id",
			},
			{
				name:    "metadata",
				schema:  `{"type":"object","properties":{"metadata":{"type":"object"}}}`,
				message: "schema cannot have property metadata",
			},
			{
				name:    "id alongside legitimate properties",
				schema:  `{"type":"object","properties":{"email":{"type":"string"},"id":{"type":"string"}}}`,
				message: "schema cannot have property id",
			},
			{
				name:    "metadata alongside legitimate properties",
				schema:  `{"type":"object","properties":{"email":{"type":"string"},"metadata":{"type":"object"}}}`,
				message: "schema cannot have property metadata",
			},
			{
				// id is checked first, so it is the one reported.
				name:    "both reserved properties reports id",
				schema:  `{"type":"object","properties":{"id":{"type":"string"},"metadata":{"type":"object"}}}`,
				message: "schema cannot have property id",
			},
			{
				// The check tests for the key, not for a well-formed subschema.
				name:    "id holding a non-schema value",
				schema:  `{"type":"object","properties":{"id":true}}`,
				message: "schema cannot have property id",
			},
			{
				name:    "metadata holding a non-schema value",
				schema:  `{"type":"object","properties":{"metadata":"reserved"}}`,
				message: "schema cannot have property metadata",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				schema, err := domain.NewJSONSchema(projectID, []byte(tt.schema))
				require.Error(t, err)
				assert.Nil(t, schema)
				assert.ErrorIs(t, err, domain.ErrJSONSchemaInvalid())
				assert.EqualError(t, err, tt.message)
			})
		}
	})

	t.Run("accepted", func(t *testing.T) {
		tests := []struct {
			name   string
			schema string
		}{
			{
				name:   "no properties at all",
				schema: `{"type":"object"}`,
			},
			{
				name:   "empty properties",
				schema: `{"type":"object","properties":{}}`,
			},
			{
				name:   "only customer-defined properties",
				schema: `{"type":"object","properties":{"email":{"type":"string"},"givenName":{"type":"string"}}}`,
			},
			{
				// Only the top level is reserved: a nested object may still
				// carry its own id, e.g. an address with its own identifier.
				name:   "id nested inside another property",
				schema: `{"type":"object","properties":{"address":{"type":"object","properties":{"id":{"type":"string"},"metadata":{"type":"object"}}}}}`,
			},
			{
				// The reserved keys are matched exactly, so differently-cased
				// names remain available to customers.
				name:   "differently cased names",
				schema: `{"type":"object","properties":{"ID":{"type":"string"},"Id":{"type":"string"},"Metadata":{"type":"object"}}}`,
			},
			{
				name:   "names merely containing the reserved words",
				schema: `{"type":"object","properties":{"identifier":{"type":"string"},"metadataUrl":{"type":"string"}}}`,
			},
			{
				// properties is not an object, so there are no keys to reserve;
				// such a schema fails later, at JSON Schema compilation.
				name:   "properties is not an object",
				schema: `{"type":"object","properties":"nonsense"}`,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				schema, err := domain.NewJSONSchema(projectID, []byte(tt.schema))
				require.NoError(t, err)
				require.NotNil(t, schema)
				assert.Equal(t, projectID, schema.ProjectID)
				assert.Equal(t, []byte(tt.schema), schema.Schema)
			})
		}
	})

	t.Run("a reserved key with a null value is not rejected", func(t *testing.T) {
		// Characterisation test, not an endorsement: maputil.Get[any] reports a
		// JSON null as absent, because a type assertion on a nil interface
		// fails. Switching the check to a plain `_, ok := props["id"]` lookup
		// would close this gap — flip these to require.Error if that happens.
		for _, schema := range []string{
			`{"type":"object","properties":{"id":null}}`,
			`{"type":"object","properties":{"metadata":null}}`,
		} {
			got, err := domain.NewJSONSchema(projectID, []byte(schema))
			require.NoError(t, err)
			require.NotNil(t, got)
		}
	})
}

func TestNewJSONSchema_Metadata(t *testing.T) {
	const projectID = "proj-1"

	t.Run("uses $id as the URL when present", func(t *testing.T) {
		schema, err := domain.NewJSONSchema(projectID, []byte(`{"$id":"https://example.test/user.json","type":"object"}`))
		require.NoError(t, err)
		assert.Equal(t, "https://example.test/user.json", schema.URL)
	})

	t.Run("carries objectType through when present", func(t *testing.T) {
		schema, err := domain.NewJSONSchema(projectID, []byte(`{"type":"object","objectType":"human-user"}`))
		require.NoError(t, err)
		require.NotNil(t, schema.ObjectType)
		assert.Equal(t, "human-user", *schema.ObjectType)
	})

	t.Run("leaves objectType nil when absent", func(t *testing.T) {
		schema, err := domain.NewJSONSchema(projectID, []byte(`{"type":"object"}`))
		require.NoError(t, err)
		assert.Nil(t, schema.ObjectType)
	})

	t.Run("rejects a payload that is not JSON", func(t *testing.T) {
		schema, err := domain.NewJSONSchema(projectID, []byte(`{not json`))
		require.Error(t, err)
		assert.Nil(t, schema)
		assert.ErrorIs(t, err, domain.ErrJSONSchemaInvalid())
	})
}

func TestNewJSONSchema_Kind(t *testing.T) {
	const projectID = "proj-1"

	tests := []struct {
		name   string
		schema string
		want   domain.JSONSchemaKind
	}{
		{
			name:   "declared kind is read from the document",
			schema: `{"type":"object","kind":"user-schema"}`,
			want:   domain.JSONSchemaKindUserSchema,
		},
		{
			// The meta-schema requires kind and rejects the document, but
			// NewJSONSchema runs first and still has to store something.
			name:   "absent kind is unknown",
			schema: `{"type":"object"}`,
			want:   domain.JSONSchemaKindUnknown,
		},
		{
			name:   "unrecognised kind is unknown rather than stored verbatim",
			schema: `{"type":"object","kind":"not-a-kind"}`,
			want:   domain.JSONSchemaKindUnknown,
		},
		{
			name:   "non-string kind is unknown",
			schema: `{"type":"object","kind":42}`,
			want:   domain.JSONSchemaKindUnknown,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			schema, err := domain.NewJSONSchema(projectID, []byte(tc.schema))
			require.NoError(t, err)
			assert.Equal(t, tc.want, schema.Kind)
		})
	}
}

// pastDeadlineContext reports a deadline that has already passed while its
// Done channel stays open: the state a context is in between its deadline and
// the runtime firing the deadline's timer, held for as long as the test runs.
type pastDeadlineContext struct {
	context.Context
	deadline time.Time
}

func (c pastDeadlineContext) Deadline() (time.Time, bool) {
	return c.deadline, true
}

// TestJSONSchemaResolver_EgressGuards covers #1114's acceptance criteria:
// distinct errors for a denied address, an oversized document, a slow origin,
// and a $ref chain that exceeds the whole-resolution envelope.
func TestJSONSchemaResolver_EgressGuards(t *testing.T) {
	ctx := context.Background()
	const projectID = "proj-1"

	newStore := func(ctrl *gomock.Controller) *domainmock.MockJSONSchemaStore {
		store := domainmock.NewMockJSONSchemaStore(ctrl)
		store.EXPECT().GetJSONSchemaByID(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(nil, database.NewNoRowFoundError(nil)).AnyTimes()
		store.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
		return store
	}
	newEgressClient := func(t *testing.T, cfg httputil.ClientConfig) *http.Client {
		t.Helper()
		client, err := cfg.NewClient()
		require.NoError(t, err)
		return client
	}
	serveJSON := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}
	}
	const simpleSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}`

	t.Run("denied address yields fetch_denied with the URL in details", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		srv := httptest.NewServer(serveJSON(simpleSchema))
		defer srv.Close()

		client := newEgressClient(t, httputil.ClientConfig{DenyList: []string{"127.0.0.0/8", "::1/128"}})
		resolver := newTestResolver(t, client)

		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, srv.URL, nil)
		require.ErrorIs(t, err, domain.ErrJSONSchemaFetchDenied())
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		assert.Equal(t, domain.SchemaFetchDetails{URL: srv.URL}, de.Details)
	})

	t.Run("oversized document yields fetch_too_large", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		srv := httptest.NewServer(serveJSON(`{"padding":"` + strings.Repeat("x", 256) + `"}`))
		defer srv.Close()

		client := newEgressClient(t, httputil.ClientConfig{MaxBodySize: 64})
		resolver := newTestResolver(t, client)

		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, srv.URL, nil)
		require.ErrorIs(t, err, domain.ErrJSONSchemaFetchTooLarge())
	})

	t.Run("a schema that refers to too many documents yields fetch_too_large", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		const allowed = 50
		var requests atomic.Int64
		// Every document refers to two others.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
			serveJSON(fmt.Sprintf(`{"$schema":"https://json-schema.org/draft/2020-12/schema","allOf":[{"$ref":"http://%[1]s/%[2]d"},{"$ref":"http://%[1]s/%[3]d"}]}`, r.Host, 2*n, 2*n+1))(w, r)
		}))
		defer srv.Close()

		resolver := newTestResolverWithDepth(t, 1000, newEgressClient(t, httputil.ClientConfig{}))
		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, srv.URL+"/1", nil)
		require.ErrorIs(t, err, domain.ErrJSONSchemaFetchTooLarge())
		assert.ErrorContains(t, err, "at most 50 documents")
		assert.LessOrEqual(t, requests.Load(), int64(allowed+1), "nothing is fetched after the limit")
	})

	t.Run("documents that are too large together yield fetch_too_large", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		const size = 80 << 10
		var requests atomic.Int64
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			serveJSON(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$comment":"`+strings.Repeat("x", size)+`"}`)(w, r)
		}))
		defer srv.Close()

		resolver := newTestResolver(t, newEgressClient(t, httputil.ClientConfig{}))
		root := func(refs int) []byte {
			var allOf []string
			for i := range refs {
				allOf = append(allOf, fmt.Sprintf(`{"$ref":"%s/%d"}`, srv.URL, i))
			}
			return fmt.Appendf(nil, `{"$schema":"https://json-schema.org/draft/2020-12/schema","allOf":[%s]}`, strings.Join(allOf, ","))
		}
		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, "https://example.test/three.json", root(3))
		require.NoError(t, err)
		requests.Store(0)
		_, err = resolver.Resolve(ctx, newStore(ctrl), projectID, "https://example.test/ten.json", root(10))
		require.ErrorIs(t, err, domain.ErrJSONSchemaFetchTooLarge())
		assert.EqualValues(t, 4, requests.Load(), "nothing is fetched after the limit")
	})

	t.Run("a stored schema that is too large is the server's fault", func(t *testing.T) {
		store := domainmock.NewMockJSONSchemaStore(gomock.NewController(t))
		store.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, "https://example.test/stored.json").Return(&domain.JSONSchema{
			Schema: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$comment":"` + strings.Repeat("x", 256<<10) + `"}`),
		}, nil)

		_, err := newTestResolver(t, nil).Resolve(ctx, store, projectID, "https://example.test/stored.json", nil)
		require.ErrorIs(t, err, domain.ErrInternal(nil))
		assert.ErrorContains(t, err, "too large")
	})

	t.Run("slow origin yields fetch_timeout", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(simpleSchema))
		}))
		defer srv.Close()

		client := newEgressClient(t, httputil.ClientConfig{Timeout: 50 * time.Millisecond})
		resolver := newTestResolver(t, client)

		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, srv.URL, nil)
		require.ErrorIs(t, err, domain.ErrJSONSchemaFetchTimeout())
	})

	t.Run("oversized body behind a redirect names the final hop", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mux := http.NewServeMux()
		srv := httptest.NewServer(mux)
		defer srv.Close()
		mux.HandleFunc("/start.json", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, srv.URL+"/big.json", http.StatusFound)
		})
		mux.HandleFunc("/big.json", func(w http.ResponseWriter, r *http.Request) {
			// Chunked (no Content-Length), so the overrun surfaces mid-read,
			// after redirects, where no *url.Error wraps it by default.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			_, _ = w.Write([]byte(`{"padding":"` + strings.Repeat("x", 256) + `"}`))
		})

		client := newEgressClient(t, httputil.ClientConfig{MaxBodySize: 64, MaxRedirects: 5})
		resolver := newTestResolver(t, client)

		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, srv.URL+"/start.json", nil)
		require.ErrorIs(t, err, domain.ErrJSONSchemaFetchTooLarge())
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		assert.Equal(t, domain.SchemaFetchDetails{URL: srv.URL + "/big.json"}, de.Details,
			"details must name the hop the oversized body came from, not the requested URL")
	})

	t.Run("redirect loop yields fetch_too_many_redirects", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mux := http.NewServeMux()
		srv := httptest.NewServer(mux)
		defer srv.Close()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, srv.URL, http.StatusFound)
		})

		client := newEgressClient(t, httputil.ClientConfig{MaxRedirects: 2})
		resolver := newTestResolver(t, client)

		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, srv.URL, nil)
		require.ErrorIs(t, err, domain.ErrJSONSchemaFetchTooManyRedirects())
	})

	t.Run("an envelope that expires during compilation is not cached as success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		// The root document is supplied inline, so compilation performs no
		// I/O that would observe the context; only the post-compile check
		// can catch the already-expired envelope.
		client := newEgressClient(t, httputil.ClientConfig{})
		resolver := domain.NewJSONSchemaResolver(mustJSONSchemaCache(t, 128), 0, -time.Second, client, nil)

		// The resolver reports the expiry raw; the schema service is what
		// classifies it into fetch_timeout, keeping fetch codes off
		// operations whose resolver cannot egress.
		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, "https://example.test/inline.json", []byte(simpleSchema))
		require.ErrorIs(t, err, context.DeadlineExceeded)

		_, err = resolver.Resolve(ctx, newStore(ctrl), projectID, "https://example.test/inline.json", []byte(simpleSchema))
		require.ErrorIs(t, err, context.DeadlineExceeded, "the expired result must not have been cached")
	})

	t.Run("a deadline that passed before its timer fired is not cached as success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		// ctx.Err stays nil until the runtime fires a deadline's timer, which
		// the 1ns envelope above reaches only some of the time. This context
		// never leaves that gap, so only a check that reads the clock fails
		// the resolve.
		expired := pastDeadlineContext{Context: ctx, deadline: time.Now().Add(-time.Second)}
		resolver := newTestResolver(t, newEgressClient(t, httputil.ClientConfig{}))

		_, err := resolver.Resolve(expired, newStore(ctrl), projectID, "https://example.test/inline.json", []byte(simpleSchema))
		require.ErrorIs(t, err, context.DeadlineExceeded)

		_, err = resolver.Resolve(expired, newStore(ctrl), projectID, "https://example.test/inline.json", []byte(simpleSchema))
		require.ErrorIs(t, err, context.DeadlineExceeded, "the expired result must not have been cached")
	})

	t.Run("a nested lookup's deadline error survives the ref loader", func(t *testing.T) {
		// The jsonschema library flattens loader errors; a store lookup that
		// observed the expired envelope must still surface as a deadline
		// error (which the service classifies), not as a flattened string
		// that becomes internal.
		ctrl := gomock.NewController(t)
		store := domainmock.NewMockJSONSchemaStore(ctrl)
		store.EXPECT().GetJSONSchemaByID(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(nil, fmt.Errorf("query aborted: %w", context.DeadlineExceeded)).AnyTimes()

		client := newEgressClient(t, httputil.ClientConfig{})
		resolver := newTestResolver(t, client)
		root := `{"$schema":"https://json-schema.org/draft/2020-12/schema","$ref":"https://example.test/leaf.json"}`

		_, err := resolver.Resolve(ctx, store, projectID, "https://example.test/root.json", []byte(root))
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("resolve timeout bounds the whole ref chain, not each hop", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mux := http.NewServeMux()
		srv := httptest.NewServer(mux)
		defer srv.Close()
		// Each hop stays comfortably inside the generous per-request timeout;
		// only their sum exceeds the 150ms envelope.
		mux.HandleFunc("/root.json", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$ref":"` + srv.URL + `/leaf.json"}`))
		})
		mux.HandleFunc("/leaf.json", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(simpleSchema))
		})

		client := newEgressClient(t, httputil.ClientConfig{Timeout: time.Second})
		resolver := domain.NewJSONSchemaResolver(mustJSONSchemaCache(t, 128), 0, 150*time.Millisecond, client, nil)

		_, err := resolver.Resolve(ctx, newStore(ctrl), projectID, srv.URL+"/root.json", nil)
		require.ErrorIs(t, err, domain.ErrJSONSchemaFetchTimeout())
	})
}
