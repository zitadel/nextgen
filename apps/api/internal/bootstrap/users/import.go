package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/maputil"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// Import loads bootstrap users from JSON files into the database.
// dialect is the configured database dialect name (e.g. "postgres"); used to reject unsupported backends.
// builtinBases maps a document's schema URL onto the row the project stores
// it under when the two name the same built-in under different bases.
func Import(ctx context.Context, v2Pool service.StatementPool, hashValidator crypto.HashValidator, dialect string, builtinBases domain.BuiltinSchemaBases, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	if err := checkDialectSupported(dialect); err != nil {
		return err
	}

	for _, path := range paths {
		if err := importFile(ctx, v2Pool, hashValidator, builtinBases, path); err != nil {
			return fmt.Errorf("user file %q: %w", path, err)
		}
	}
	return nil
}

func importFile(
	ctx context.Context,
	v2Pool service.StatementPool,
	hashValidator crypto.HashValidator,
	builtinBases domain.BuiltinSchemaBases,
	path string,
) error {
	doc, err := ParseFile(path)
	if err != nil {
		return err
	}
	if err := Validate(doc, hashValidator); err != nil {
		return err
	}
	pw, err := parsePasswordAuthenticator(doc.Authenticators)
	if err != nil {
		return err
	}

	// Before the placeholder below can stand in for it: a document naming the
	// default schema under a legacy base meets a project seeded under the
	// current one, and the user must point at the seeded row to sign in.
	doc.Header.SchemaURL, err = storedSchemaURL(ctx, v2Pool.Statements(), builtinBases, doc.Header)
	if err != nil {
		return err
	}

	if err := ensureDependencies(ctx, v2Pool, doc.Header); err != nil {
		return err
	}

	exists, err := userExists(ctx, v2Pool.Statements(), doc.Header)
	if err != nil {
		return fmt.Errorf("check existing user: %w", err)
	}
	if exists {
		slog.Info("bootstrap user: skipped user because they already exists)", slog.String("path", path), slog.String("id", doc.Header.ID))
		return nil
	}

	schema, err := loadUserSchema(ctx, v2Pool.Statements(), doc.Header)
	if err != nil {
		return err
	}
	attrs, err := buildCreateAttributes(doc.Attributes, schema, doc.Header.TeamID)
	if err != nil {
		return err
	}

	var participationTeamID *string
	if doc.Header.TeamID != "" {
		tid := doc.Header.TeamID
		participationTeamID = &tid
	}

	schemaJSON, err := json.Marshal(schema)
	if err != nil {
		return fmt.Errorf("marshal user schema for audit: %w", err)
	}

	if err := v2Pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		// ensureDependencies created a missing team but keeps a deactivated one.
		// Holding the team active makes a deactivation at the same moment wait
		// for this transaction, or refuses the user when it came first.
		if participationTeamID != nil {
			if err := tx.Statements().LockActiveTeam(ctx, doc.Header.ProjectID, *participationTeamID); err != nil {
				if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
					return fmt.Errorf("team %q is not active", *participationTeamID)
				}
				return fmt.Errorf("lock team %q: %w", *participationTeamID, err)
			}
		}
		createUser := &domain.CreateUser{
			ProjectID:               doc.Header.ProjectID,
			SchemaURL:               doc.Header.SchemaURL,
			ID:                      doc.Header.ID,
			InitialMembershipTeamID: participationTeamID,
			Attributes:              attrs,
		}
		if err := tx.Statements().CreateUser(ctx, createUser); err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		attrMap, err := attrs.Attributes().ToMap()
		if err != nil {
			return fmt.Errorf("flatten user attributes for audit: %w", err)
		}
		attrKeys, attrValues := audit.UserAttributeAuditFields(attrMap, schemaJSON)
		if err := audit.EmitSystem(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeUserCreated,
			Category:   domain.EventCategoryEntity,
			ProjectID:  createUser.ProjectID,
			EntityType: "user",
			EntityID:   createUser.ID,
			UserID:     createUser.ID,
			Payload: domain.UserCreatedPayload{
				SchemaID:      createUser.SchemaURL,
				AttributeKeys: attrKeys,
				Attributes:    attrValues,
			},
		}); err != nil {
			return err
		}
		if participationTeamID != nil {
			if err := audit.EmitSystem(ctx, tx.Statements(), audit.EmitSpec{
				Type:       domain.EventTypeTeamMembershipUpdated,
				Category:   domain.EventCategoryAdmin,
				ProjectID:  createUser.ProjectID,
				EntityType: "team",
				EntityID:   *participationTeamID,
				UserID:     createUser.ID,
				Payload: domain.TeamMembershipUpdatedPayload{
					UserID: createUser.ID,
					TeamID: *participationTeamID,
					Status: domain.MembershipStatusActive.String(),
				},
			}); err != nil {
				return err
			}
			// Membership gives nothing (ADR 099 §1). A bootstrap user named on
			// a team of the platform is the one its operator set it up for,
			// such as the local admin `zitadel start` creates, so the user
			// administers the team, as the migration to team roles made every
			// existing member. A customer project's team is one of its tenants
			// and holds no team roles.
			if createUser.ProjectID == domain.PlatformProjectID {
				admin := domain.NewTeamAdminAssignment(createUser.ProjectID, *participationTeamID, createUser.ID)
				if err := tx.Statements().CreateAuthzAssignment(ctx, admin); err != nil {
					return fmt.Errorf("make user admin of team %q: %w", *participationTeamID, err)
				}
				if err := audit.EmitSystem(ctx, tx.Statements(), audit.EmitSpec{
					Type:       domain.EventTypeRoleAssignmentCreated,
					Category:   domain.EventCategoryAdmin,
					ProjectID:  admin.ProjectID,
					EntityType: "authz_assignment",
					EntityID:   admin.ID,
					UserID:     admin.PrincipalUserID(),
					Payload:    domain.NewRoleAssignmentCreatedPayload(admin),
				}); err != nil {
					return err
				}
			}
		}
		pwSet := &domain.SetUserPassword{
			ProjectID:   doc.Header.ProjectID,
			UserID:      doc.Header.ID,
			EncodedHash: domain.ImportedPasswordHash(pw.EncodedHash),
		}
		if err := tx.Statements().SetUserPassword(ctx, pwSet); err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		return audit.EmitSystem(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthFactorPasswordSet,
			Category:   domain.EventCategoryAuth,
			ProjectID:  pwSet.ProjectID,
			EntityType: "user_password",
			EntityID:   pwSet.ID,
			UserID:     pwSet.UserID,
			Payload: domain.AuthFactorPayload{
				UserID:   pwSet.UserID,
				FactorID: pwSet.ID,
			},
		})
	}); err != nil {
		// Several replicas starting at once (a serverless platform brings up
		// one process per request from cold, all reading the same document)
		// can each pass the lookup above and race the insert. A unique
		// violation that left the user in place is the other replica's import
		// of this same document, not a conflict to report; one on another
		// index, with the user still missing, is.
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			if exists, checkErr := userExists(ctx, v2Pool.Statements(), doc.Header); checkErr == nil && exists {
				slog.Info("bootstrap user: skipped user because another replica imported them first", slog.String("path", path), slog.String("id", doc.Header.ID))
				return nil
			}
		}
		return err
	}

	slog.Info("bootstrap user: loaded user", slog.String("path", path), slog.String("id", doc.Header.ID))

	return nil
}

// userExists reports whether the document's user is already in the database.
func userExists(ctx context.Context, stmts service.AllStatements, h Header) (bool, error) {
	_, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), h.ProjectID),
		database.Equal(database.Col(domain.UserFieldID), h.ID),
	), service.UserQueryOptions{})
	if err == nil {
		return true, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return false, nil
	}
	return false, err
}

// buildCreateAttributes registers each attribute's uniqueness the way user
// creation does (domain.CreateAttributesFromMap): from the property's
// `x-unique` annotation in the user's schema. Without that, a bootstrap user
// whose schema identifies users by `email` cannot be found at sign-in, because
// identifier resolution looks the value up among the unique claims.
// `username` stays project-unique regardless, as it always was for bootstrap
// users.
func buildCreateAttributes(
	attrs map[domain.AttributeKey]json.RawMessage,
	schema map[string]any,
	teamID string,
) (domain.CreateAttributes, error) {
	out := make(domain.CreateAttributes, 0, len(attrs))
	for key, raw := range attrs {
		value, err := decodeScalar(raw, key)
		if err != nil {
			return nil, err
		}
		if err := checkFormatFromSchema(schema, key, value); err != nil {
			return nil, err
		}
		scope := uniqueScopeFromSchema(schema, key)
		// A team-scoped attribute on a document with no team would be stored
		// under the empty team, which the users table reads as project-wide:
		// it would claim the value at a scope the schema never asked for, so
		// leave it unregistered instead.
		if scope == domain.AttributeUniquenessTeam && teamID == "" {
			scope = domain.AttributeUniquenessUnspecified
		}
		if key == attrKeyUsername {
			scope = domain.AttributeUniquenessProject
		}
		attr, err := domain.NewCreateAttribute(key, value, scope)
		if err != nil {
			return nil, fmt.Errorf("attribute %q: %w", key, err)
		}
		out = append(out, *attr)
	}
	out.MarkSearchable(domain.SearchableAttributeKeys(schema))
	return out, nil
}

// storedSchemaURL returns the id the project stores the document's schema under:
// the row at the header's URL or the same built-in under another base, else the
// deployed default schema, else the header's own URL.
func storedSchemaURL(ctx context.Context, stmts service.AllStatements, builtinBases domain.BuiltinSchemaBases, h Header) (string, error) {
	stored, err := builtinBases.GetJSONSchema(ctx, stmts, h.ProjectID, h.SchemaURL)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		stored, err = deployedDefaultSchema(ctx, stmts, builtinBases, h)
	}
	if err != nil {
		return "", fmt.Errorf("look up json_schema %q: %w", h.SchemaURL, err)
	}
	if stored == nil {
		return h.SchemaURL, nil
	}
	return stored.RevisionID, nil
}

// deployedDefaultSchema finds the schema a document means by the built-in
// default URL in a project that deployed it: a release stores that schema under
// an id it mints, so only its objectType finds it. It is nil for any other URL.
func deployedDefaultSchema(ctx context.Context, stmts service.AllStatements, builtinBases domain.BuiltinSchemaBases, h Header) (*domain.JSONSchema, error) {
	if rel, ok := builtinBases.RelPath(h.SchemaURL); !ok || rel != defaultSchemaPath {
		return nil, nil
	}
	return service.LatestSchemaByObjectType(ctx, stmts, h.ProjectID, defaultSchemaObjectType)
}

const (
	// defaultSchemaPath is the default user schema's path under the built-in
	// schema namespace.
	defaultSchemaPath = "default-human-user.json"
	// defaultSchemaObjectType is the objectType that schema declares.
	defaultSchemaObjectType = "human-user"
)

// loadUserSchema reads the user's schema document so attribute uniqueness can
// follow its `x-unique` annotations. The row always exists by now:
// ensureDependencies created an empty placeholder when the schema was missing,
// and an empty document simply declares nothing unique.
func loadUserSchema(ctx context.Context, stmts service.AllStatements, h Header) (map[string]any, error) {
	stored, err := stmts.GetJSONSchemaRevision(ctx, h.ProjectID, h.SchemaURL)
	if err != nil {
		return nil, fmt.Errorf("load json_schema %q: %w", h.SchemaURL, err)
	}
	schema := map[string]any{}
	if len(stored.Schema) == 0 {
		return schema, nil
	}
	if err := json.Unmarshal(stored.Schema, &schema); err != nil {
		return nil, fmt.Errorf("decode json_schema %q: %w", h.SchemaURL, err)
	}
	return schema, nil
}

// uniqueScopeFromSchema reads a property's `x-unique` annotation and maps it
// through domain.UniqueScopeOf, as domain.CreateAttributesFromMap does.
// Bootstrap attribute keys are flattened dotted paths, so a nested property
// is addressed the way the recursive walk addresses it: every node but the
// last sits behind its own `properties` object.
func uniqueScopeFromSchema(schema map[string]any, key domain.AttributeKey) domain.AttributeUniqueness {
	scope, _ := maputil.GetNested[string](schema, propertyKeywordPath(key, domain.SchemaAnnotationUnique))
	return domain.UniqueScopeOf(scope)
}

// checkFormatFromSchema holds a value to its property's `format`, as a user
// write does (ADR 009 §5). Only that keyword: a document carries markers its
// schema does not declare and may meet an empty placeholder schema, so it
// cannot be validated as a whole. The message leaves the value out, as this
// ends up in the server's start-up error.
func checkFormatFromSchema(schema map[string]any, key domain.AttributeKey, value any) error {
	text, isString := value.(string)
	if !isString {
		return nil
	}
	format, _ := maputil.GetNested[string](schema, propertyKeywordPath(key, "format"))
	if format == "" || domain.AttributeFormatValid(format, text) {
		return nil
	}
	return fmt.Errorf("attribute %q does not match its schema's format %q", key, format)
}

// propertyKeywordPath addresses a keyword of the property a flattened dotted
// key names: every node sits behind its own `properties` object.
func propertyKeywordPath(key domain.AttributeKey, keyword string) []string {
	path := make([]string, 0, len(key.Nodes())*2+1)
	for _, node := range key.Nodes() {
		path = append(path, "properties", node)
	}
	return append(path, keyword)
}

// DialectFromConfig returns the sole configured database dialect name, or "" if unset.
func DialectFromConfig(raw map[string]any) string {
	for name := range raw {
		return name
	}
	return ""
}
