package service

import (
	"context"
	"slices"

	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// UserRefResolver is the batch resolution port of ADR 058 §4: it hydrates
// user references for a page of user IDs with one batched attribute query —
// list endpoints must not resolve per row. Missing users are simply absent
// from the result; their refs degrade to the user id at the caller.
type UserRefResolver interface {
	ResolveUserRefs(ctx context.Context, projectID string, userIDs []string) (map[string]domain.UserRef, error)
	// ResolveRefsForUsers resolves refs for users the caller already holds
	// fully hydrated (ADR 058 §3a) — one schema-list query, no user query.
	ResolveRefsForUsers(ctx context.Context, projectID string, users []*domain.User) (map[string]domain.UserRef, error)
}

// refSchemaPageSize pages the user-schema listing during ref resolution.
// Projects hold few schemas; paging is correctness, not tuning.
const refSchemaPageSize = 100

// listUserSchemas pages the project's user schemas, narrowed by any extra
// filters.
func listUserSchemas(ctx context.Context, stmts userSchemaStatements, projectID string, filters ...database.Filter[domain.JSONSchemaField]) func(cursor []byte) (*database.ListResult[*domain.JSONSchema], error) {
	filters = append([]database.Filter[domain.JSONSchemaField]{
		database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
		database.Equal(database.Col(domain.JSONSchemaFieldKind), domain.JSONSchemaKindUserSchema.String()),
	}, filters...)
	return func(cursor []byte) (*database.ListResult[*domain.JSONSchema], error) {
		return stmts.ListJSONSchemas(ctx, &database.ListOptions[domain.JSONSchemaField]{
			Filter: database.And(filters...),
			Pagination: database.Page[domain.JSONSchemaField]{
				Limit:  refSchemaPageSize,
				Cursor: cursor,
				OrderBy: database.OrderBy[domain.JSONSchemaField]{
					Columns:   []database.Column[domain.JSONSchemaField]{database.Col(domain.JSONSchemaFieldRevisionID)},
					Direction: database.OrderAsc,
				},
			},
		}, JSONSchemaQueryOptions{})
	}
}

// ProjectUserSchemas holds a project's user-schema documents by URL and the
// union of attribute keys their designations read. Callers must treat it as
// read-only because cached snapshots are shared across requests.
type ProjectUserSchemas struct {
	Documents     map[string][]byte
	AttributeKeys []string
	// Absent holds schema URLs that users of the project carry but that had
	// no stored user-schema document when this snapshot was loaded (imported
	// users' placeholder schemas, URL-ingested schemas of unknown kind). They
	// resolve to a bare id ref and do not reload the snapshot again until it
	// expires.
	Absent map[string]struct{}
}

// StatementsUserRefResolver resolves refs against the statement surface.
// When Cache is set, user-schema designations are cached per project and
// refreshed automatically whenever a user references a schema URL not present
// in the cached snapshot.
type StatementsUserRefResolver struct {
	Pool  StatementPool
	Cache cache.Cache[string, ProjectUserSchemas]
}

var _ UserRefResolver = StatementsUserRefResolver{}

// ResolveUserRefs loads the project's user-schema documents (every stored
// revision — users pin the schema URL they were created under, so each
// revision's own designations govern its users), lists the requested users
// in one call hydrating only the designated attribute keys, and maps each
// user through its schema's designations.
func (r StatementsUserRefResolver) ResolveUserRefs(ctx context.Context, projectID string, userIDs []string) (map[string]domain.UserRef, error) {
	userIDs = slices.Compact(slices.Sorted(slices.Values(userIDs)))
	if len(userIDs) == 0 {
		return map[string]domain.UserRef{}, nil
	}

	// Both queries below are nested reads keyed on rows the caller already
	// holds (the page's user ids, the project's schemas) — not management
	// lists — so the authz list-filter tripwire and any inherited filter are
	// deliberately skipped, the same choice GetUser makes (#839).
	ctx = WithAuthzListUnrestricted(ctx)

	schemas, fromCache, err := r.cachedDesignatingSchemas(ctx, projectID)
	if err != nil {
		return nil, err
	}

	listed, err := r.listUsersForRefs(ctx, projectID, userIDs, schemas.AttributeKeys)
	if err != nil {
		return nil, err
	}
	// If a cached snapshot missed a newly published schema that one of these
	// users carries, reload the project's schemas once, and re-hydrate only
	// when the designated attribute keys changed.
	if fromCache && hasUnknownSchemaURL(listed.Items, schemas) {
		reloaded, err := r.loadAndCacheDesignatingSchemas(ctx, projectID)
		if err != nil {
			return nil, err
		}
		if !slices.Equal(reloaded.AttributeKeys, schemas.AttributeKeys) {
			listed, err = r.listUsersForRefs(ctx, projectID, userIDs, reloaded.AttributeKeys)
			if err != nil {
				return nil, err
			}
		}
		schemas = reloaded
		// Only a snapshot loaded after the users were read can prove a URL
		// absent: a cold load ran before the user list, and a schema published
		// in between would otherwise be marked absent until the entry expires.
		// The next call then takes this reload branch once and records it.
		r.rememberAbsent(projectID, schemas, listed.Items)
	}

	refs := make(map[string]domain.UserRef, len(listed.Items))
	for _, user := range listed.Items {
		refs[user.ID] = domain.ResolveUserRef(user, schemas.Documents[user.SchemaURL])
	}
	return refs, nil
}

func (r StatementsUserRefResolver) listUsersForRefs(ctx context.Context, projectID string, userIDs, attributeKeys []string) (*database.ListResult[*domain.User], error) {
	idFilters := make([]database.Filter[domain.UserField], 0, len(userIDs))
	for _, userID := range userIDs {
		idFilters = append(idFilters, database.Equal(database.Col(domain.UserFieldID), userID))
	}
	return r.Pool.Statements().ListUsers(ctx, &database.ListOptions[domain.UserField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Or(idFilters...),
		),
		Pagination: database.Page[domain.UserField]{
			Limit: uint32(len(userIDs)),
			OrderBy: database.OrderBy[domain.UserField]{
				Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
				Direction: database.OrderAsc,
			},
		},
	}, UserQueryOptions{AttributeKeys: attributeKeys})
}

// ResolveRefsForUsers maps already-listed users through their own schema's
// designations (ADR 058 §3a). The callers' read paths hydrate the full
// attribute document, a superset of the designated keys, so resolution
// needs only the schema documents — zero additional user queries (§4: list
// endpoints must not resolve per row), and zero schema queries when every
// user's schema URL is already cached.
// Users whose schema URL has no stored document resolve to a bare id ref.
func (r StatementsUserRefResolver) ResolveRefsForUsers(ctx context.Context, projectID string, users []*domain.User) (map[string]domain.UserRef, error) {
	refs := make(map[string]domain.UserRef, len(users))
	if len(users) == 0 {
		return refs, nil
	}
	// Nested read keyed on rows the caller already holds — not a management
	// list; skip the authz list-filter tripwire like GetUser does (#839).
	ctx = WithAuthzListUnrestricted(ctx)
	schemas, fromCache, err := r.cachedDesignatingSchemas(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if fromCache && hasUnknownSchemaURL(users, schemas) {
		schemas, err = r.loadAndCacheDesignatingSchemas(ctx, projectID)
		if err != nil {
			return nil, err
		}
	}
	r.rememberAbsent(projectID, schemas, users)
	for _, user := range users {
		refs[user.ID] = domain.ResolveUserRef(user, schemas.Documents[user.SchemaURL])
	}
	return refs, nil
}

// hasUnknownSchemaURL reports whether a user carries a schema URL the
// snapshot neither holds a document for nor already knows to be absent.
func hasUnknownSchemaURL(users []*domain.User, schemas ProjectUserSchemas) bool {
	for _, user := range users {
		if _, ok := schemas.Documents[user.SchemaURL]; ok {
			continue
		}
		if _, ok := schemas.Absent[user.SchemaURL]; !ok {
			return true
		}
	}
	return false
}

// rememberAbsent caches a copy of schemas whose Absent set also holds the
// users' schema URLs that have no document, so a URL that stays missing
// reloads the snapshot at most once while it is cached.
func (r StatementsUserRefResolver) rememberAbsent(projectID string, schemas ProjectUserSchemas, users []*domain.User) {
	if r.Cache == nil || !hasUnknownSchemaURL(users, schemas) {
		return
	}
	absent := make(map[string]struct{}, len(schemas.Absent)+1)
	for url := range schemas.Absent {
		absent[url] = struct{}{}
	}
	for _, user := range users {
		if _, ok := schemas.Documents[user.SchemaURL]; !ok {
			absent[user.SchemaURL] = struct{}{}
		}
	}
	schemas.Absent = absent
	r.Cache.Add(projectID, schemas)
}

func (r StatementsUserRefResolver) cachedDesignatingSchemas(ctx context.Context, projectID string) (ProjectUserSchemas, bool, error) {
	if r.Cache != nil {
		if cached, ok := r.Cache.Get(projectID); ok {
			return cached, true, nil
		}
	}
	loaded, err := r.loadAndCacheDesignatingSchemas(ctx, projectID)
	if err != nil {
		return ProjectUserSchemas{}, false, err
	}
	return loaded, false, nil
}

func (r StatementsUserRefResolver) loadAndCacheDesignatingSchemas(ctx context.Context, projectID string) (ProjectUserSchemas, error) {
	documents, attributeKeys, err := r.designatingSchemas(ctx, projectID)
	if err != nil {
		return ProjectUserSchemas{}, err
	}
	loaded := ProjectUserSchemas{
		Documents:     documents,
		AttributeKeys: attributeKeys,
	}
	if r.Cache != nil {
		r.Cache.Add(projectID, loaded)
	}
	return loaded, nil
}

// designatingSchemas returns the project's user-schema documents by URL and
// the union of attribute keys their designations read — the hydration set
// for the batched user query. A user whose schema URL is not stored (or
// designates nothing) resolves to a bare user-id ref.
func (r StatementsUserRefResolver) designatingSchemas(ctx context.Context, projectID string) (map[string][]byte, []string, error) {
	list := listUserSchemas(ctx, r.Pool.Statements(), projectID)
	first, err := list(nil)
	if err != nil {
		return nil, nil, err
	}
	documents := make(map[string][]byte)
	var attributeKeys []string
	for schema, err := range first.Iterate(list) {
		if err != nil {
			return nil, nil, err
		}
		documents[schema.RevisionID] = schema.Schema
		for _, key := range domain.DesignatedAttributeKeys(schema.Schema) {
			if !slices.Contains(attributeKeys, key) {
				attributeKeys = append(attributeKeys, key)
			}
		}
	}
	if len(attributeKeys) == 0 {
		// Empty AttributeKeys — nil or not — means "hydrate everything"
		// (UserQueryOptions contract); no designation anywhere means
		// nothing to read, so hydrate a key no property can use and the
		// query returns no attribute rows.
		attributeKeys = []string{""}
	}
	return documents, attributeKeys, nil
}
