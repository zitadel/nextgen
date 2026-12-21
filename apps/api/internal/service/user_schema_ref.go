package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

type userSchemaReader interface {
	GetJSONSchemaRevision(ctx context.Context, projectID, schemaID string) (*domain.JSONSchema, error)
}

type userSchemaStatements interface {
	userSchemaReader
	GetJSONSchema(ctx context.Context, projectID, id string) (*domain.JSONSchema, error)
	ListJSONSchemas(ctx context.Context, filter *database.ListOptions[domain.JSONSchemaField], opts JSONSchemaQueryOptions) (*database.ListResult[*domain.JSONSchema], error)
	ListUserSchemaRevisionIDs(ctx context.Context, projectID, schemaID string) ([]string, error)
}

// resolveUserSchema returns the user schema revision ref names. ref is an
// objectType, or a schema id or revision id that stands for its objectType. A `$id` under one of the built-in bases resolves under
// every base bases knows (domain.BuiltinSchemaBases).
//
// The revision is the one the request's release pins for the handle.
func resolveUserSchema(ctx context.Context, stmts userSchemaStatements, bases domain.BuiltinSchemaBases, projectID, ref string) (*domain.JSONSchema, error) {
	pins, err := runtimePins(ctx, domain.ReleasePointerKindSchema)
	if err != nil {
		return nil, err
	}
	var (
		loaded *domain.JSONSchema
		handle string
	)
	if isUserSchemaID(ref) {
		loaded, err = userSchemaByRef(ctx, stmts, bases, projectID, ref)
		handle, err = schemaObjectType(loaded, err)
	} else {
		handle = ref
	}
	if err != nil {
		return nil, err
	}
	pin, ok := pins[handle]
	if !ok {
		return nil, domain.ErrInternal(nil).WithMessage(fmt.Sprintf("release does not pin user schema %q", handle))
	}
	if loaded != nil && loaded.RevisionID == pin.RevisionID {
		return loaded, nil
	}
	schema, err := stmts.GetJSONSchemaRevision(ctx, projectID, pin.RevisionID)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, domain.ErrInternal(err).WithMessage(fmt.Sprintf("release pins a missing user schema %q", handle))
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to get schema from database")
	}
	return schema, nil
}

func userSchemaHandle(ctx context.Context, stmts userSchemaStatements, bases domain.BuiltinSchemaBases, projectID, ref string) (string, error) {
	if !isUserSchemaID(ref) {
		return ref, nil
	}
	return schemaObjectType(userSchemaByRef(ctx, stmts, bases, projectID, ref))
}

// userSchemaByRef reads the schema revision ref names, or the newest revision
// when ref is a schema id.
func userSchemaByRef(ctx context.Context, stmts userSchemaStatements, bases domain.BuiltinSchemaBases, projectID, ref string) (*domain.JSONSchema, error) {
	schema, err := bases.GetJSONSchema(ctx, stmts, projectID, ref)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return stmts.GetJSONSchema(ctx, projectID, ref)
	}
	return schema, err
}

// newestUserSchema is the catalog read for flow-definition create and release
// build, which name a schema no release pins yet.
func newestUserSchema(ctx context.Context, stmts userSchemaStatements, bases domain.BuiltinSchemaBases, projectID, ref string) (*domain.JSONSchema, error) {
	handle, err := userSchemaHandle(ctx, stmts, bases, projectID, ref)
	if err != nil {
		return nil, err
	}
	result, err := stmts.ListJSONSchemas(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.JSONSchemaField]{
		Filter: database.And(
			database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
			database.Equal(database.Col(domain.JSONSchemaFieldObjectType), handle),
		),
		Pagination: database.Page[domain.JSONSchemaField]{Limit: 1},
	}, JSONSchemaQueryOptions{LatestRevision: true})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list schemas from database")
	}
	if len(result.Items) == 0 {
		return nil, domain.ErrJSONSchemaNotFound()
	}
	return result.Items[0], nil
}

// userSchemaObjectType returns the objectType the schema revision id (a `$id`
// URL or a minted id) is a revision of. Every revision of a schema shares it.
func userSchemaObjectType(ctx context.Context, stmts userSchemaReader, projectID, schemaID string) (string, error) {
	return schemaObjectType(stmts.GetJSONSchemaRevision(ctx, projectID, schemaID))
}

// pinnedUserSchema returns the document of the revision pins holds for the
// objectType schemaURL is a revision of, nil when pins holds none of that
// objectType. declared is false when the schema declares no objectType, which
// the caller decides: a passkey check refuses it, a password read takes it as
// on. Every failure is an internal error.
func pinnedUserSchema(ctx context.Context, stmts userSchemaReader, pins domain.ReleasePins, projectID, schemaURL string) (document *jsonschema.Schema, declared bool, err error) {
	objectType, err := userSchemaObjectType(ctx, stmts, projectID, schemaURL)
	if errors.Is(err, domain.ErrJSONSchemaNotFound()) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, domain.ErrInternal(err).WithMessage("failed to get the user schema")
	}
	pin, ok := pins[objectType]
	if !ok {
		return nil, true, nil
	}
	schema, err := stmts.GetJSONSchemaRevision(ctx, projectID, pin.RevisionID)
	if err != nil {
		return nil, true, domain.ErrInternal(err).WithMessage("failed to get the user schema the release pins")
	}
	document, err = schema.Document()
	if err != nil {
		return nil, true, domain.ErrInternal(err).WithMessage("failed to parse the user schema the release pins")
	}
	return document, true, nil
}

// schemaObjectType maps a schema read onto the objectType it declares.
func schemaObjectType(schema *domain.JSONSchema, err error) (string, error) {
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return "", domain.ErrJSONSchemaNotFound()
	}
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to get schema from database")
	}
	if schema.ObjectType == nil {
		return "", domain.ErrJSONSchemaNotFound()
	}
	return *schema.ObjectType, nil
}

// sameUserSchema reports whether a user's schema revision and a flow's schema
// revision are revisions of one user schema. A user keeps the revision it was
// created under (users.schema_url) while a flow runs against the revision it
// resolved, so comparing the revision ids would treat each existing user as a
// user of another schema once the schema changes (#1507: users on older
// revisions keep signing in). Equal ids need no read.
func sameUserSchema(ctx context.Context, stmts userSchemaReader, projectID, userSchemaID, flowSchemaID string) (bool, error) {
	if userSchemaID == flowSchemaID {
		return true, nil
	}
	userSchema, err := userSchemaRevision(ctx, stmts, projectID, userSchemaID)
	if err != nil {
		return false, err
	}
	flowSchema, err := userSchemaRevision(ctx, stmts, projectID, flowSchemaID)
	if err != nil {
		return false, err
	}
	return userSchema.ID == flowSchema.ID, nil
}

// userSchemaRevision reads a user schema revision; a miss is not-found.
func userSchemaRevision(ctx context.Context, stmts userSchemaReader, projectID, revisionID string) (*domain.JSONSchema, error) {
	schema, err := stmts.GetJSONSchemaRevision(ctx, projectID, revisionID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrJSONSchemaNotFound()
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to get schema from database")
	}
	return schema, nil
}

// userSchemaRevisionIDs returns the id of every revision of the user schema
// schemaID is a revision of. A user keeps the revision it was created under
// (users.schema_url), so a lookup scoped to one schema must accept them all
// (#1507).
func userSchemaRevisionIDs(ctx context.Context, stmts userSchemaStatements, projectID, schemaID string) ([]string, error) {
	urls, err := stmts.ListUserSchemaRevisionIDs(ctx, projectID, schemaID)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, domain.ErrJSONSchemaNotFound()
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list schemas from database")
	}
	if len(urls) == 0 {
		return nil, domain.ErrInternal(nil).WithMessage("bound user schema has no revisions")
	}
	return urls, nil
}

func isUserSchemaID(ref string) bool {
	if domain.PrefixJSONSchemaRevision.Matches(ref) || domain.PrefixJSONSchema.Matches(ref) {
		return true
	}
	u, err := url.Parse(ref)
	return err == nil && u.IsAbs()
}

// PinnedSignIn is the set of ways in a user's schema, as the release that
// serves the request pins it, lets the user sign in.
type PinnedSignIn struct {
	Password bool
	Passkey  bool
	// SSOAll is set when nothing is pinned, so every linked account counts.
	SSOAll bool
	// SSOConnectionIDs are the connections whose linked accounts count: the
	// providers the schema turns SSO on for, each at the revision the release
	// pins. A provider the release does not pin counts for nothing.
	SSOConnectionIDs []string
}

// pinnedSignInStatements reads the schema revisions a release pins and the
// identity provider revisions it pins beside them.
type pinnedSignInStatements interface {
	userSchemaReader
	GetIDPConnectionRevision(ctx context.Context, projectID, revisionID string) (*domain.IDPConnection, error)
}

// pinnedSignInMethods reads which ways in the user's schema, as the release that
// serves the request pins it, turns on. A request with no release, or a release
// that pins no revision of the schema, turns nothing off.
//
// @param ctx the request context, which carries the release that serves it.
// @param stmts reads the schema revisions and the identity provider revisions.
// @param projectID the project the user lives in.
// @param schemaURL the schema the user record names.
// @returns the ways in the schema turns on.
// @throws domain.ErrInternal when the schema, a pinned revision or a pinned identity provider cannot be read or parsed.
func pinnedSignInMethods(ctx context.Context, stmts pinnedSignInStatements, projectID, schemaURL string) (PinnedSignIn, error) {
	resolution := RuntimeResolutionFromContext(ctx)
	if resolution == nil || resolution.Release == nil {
		return PinnedSignIn{Password: true, Passkey: true, SSOAll: true}, nil
	}
	document, _, err := pinnedUserSchema(ctx, stmts, resolution.Release.Pins(domain.ReleasePointerKindSchema), projectID, schemaURL)
	if err != nil {
		return PinnedSignIn{}, err
	}
	// A schema that declares no objectType, and a release that pins none of it,
	// both leave the document nil and turn nothing off.
	if document == nil {
		return PinnedSignIn{Password: true, Passkey: true, SSOAll: true}, nil
	}
	authMethods, err := domain.NewSchemaReader(document).AuthMethods()
	if err != nil {
		return PinnedSignIn{}, domain.ErrInternal(err).WithMessage("failed to read user schema auth methods")
	}
	methods := PinnedSignIn{Password: authMethods.IsEnabled("password"), Passkey: authMethods.IsEnabled("passkey")}
	if !authMethods.IsEnabled("sso") {
		return methods, nil
	}
	pins := resolution.Release.Pins(domain.ReleasePointerKindIDP)
	for _, slug := range authMethods.SSOProviders() {
		pin, ok := pins[slug]
		if !ok {
			continue
		}
		connection, err := stmts.GetIDPConnectionRevision(ctx, projectID, pin.RevisionID)
		if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
			continue
		}
		if err != nil {
			return PinnedSignIn{}, domain.ErrInternal(err).WithMessage("failed to read pinned identity provider")
		}
		methods.SSOConnectionIDs = append(methods.SSOConnectionIDs, connection.ID)
	}
	return methods, nil
}
