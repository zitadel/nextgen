package service

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/lockout"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// lockoutPageSize is how many rows each page of the lockout scan reads.
const lockoutPageSize = 500

// refuseLockout refuses a release that leaves existing users unable to sign
// in. It reads the content the release pins, builds the lockout rules' input
// from it and from the project's active users, and answers
// [domain.ErrDeploymentInvalid] naming each group of users left out.
func refuseLockout(ctx context.Context, stmts AllStatements, projectID string, release *domain.Release) error {
	if lockoutAccepted(ctx) {
		return nil
	}
	content, err := lockoutContent(ctx, stmts, projectID, release)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to load the release for the lockout check")
	}
	input, err := lockout.FromRelease(content)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read the release for the lockout check")
	}
	if input.UserKinds, err = userKinds(ctx, stmts, projectID, content); err != nil {
		return err
	}
	findings, err := lockout.Check(ctx, input)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to check the release for lockouts")
	}
	if len(findings) == 0 {
		return nil
	}
	sentences := make([]string, len(findings))
	for i, finding := range findings {
		sentences[i] = finding.String()
	}
	sort.Strings(sentences)
	return domain.ErrDeploymentInvalid().WithMessage(strings.Join(sentences, "; "))
}

// lockoutContent loads what the lockout rules read of the release: its schemas,
// flow definitions and policies. The release's revisions were checked when it
// was made, so a miss here is a server fault, and the loader leaves out the
// kinds the rules do not read.
func lockoutContent(ctx context.Context, stmts AllStatements, projectID string, release *domain.Release) (domain.ReleaseContent, error) {
	var content domain.ReleaseContent
	for _, pointer := range release.Pointers {
		switch pointer.Kind {
		case domain.ReleasePointerKindSchema:
			schema, err := stmts.GetJSONSchemaByID(ctx, projectID, pointer.RevisionID)
			if err != nil {
				return content, err
			}
			content.Schemas = append(content.Schemas, schema)
		case domain.ReleasePointerKindFlowDefinition:
			definition, err := stmts.GetFlowDefinitionByID(ctx, projectID, pointer.RevisionID)
			if err != nil {
				return content, err
			}
			content.FlowDefinitions = append(content.FlowDefinitions, definition)
		case domain.ReleasePointerKindPolicy:
			policy, err := stmts.GetPolicyRevision(ctx, projectID, pointer.RevisionID)
			if err != nil {
				return content, err
			}
			content.Policies = append(content.Policies, policy)
		}
	}
	return content, nil
}

// userKinds groups the project's active users by what the login sees of
// them: their schema's object type, the credentials they hold, and whether
// they lack the attribute the release's schema for that type identifies them
// by. A user holding no credential is left out: they could not sign in under
// any configuration, so a deploy locks nobody out of anything.
//
// This spike reads every active user and every credential row and groups in
// Go. The production version is one indexed GROUP BY over the schema's object
// type and per-credential EXISTS flags, which returns the same few groups
// without reading the users.
func userKinds(ctx context.Context, stmts AllStatements, projectID string, content domain.ReleaseContent) ([]lockout.UserKind, error) {
	identifiers, err := schemaIdentifiers(content)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(identifiers))
	for _, identifier := range identifiers {
		if identifier != "" && !slices.Contains(keys, identifier) {
			keys = append(keys, identifier)
		}
	}

	held, err := heldCredentials(ctx, stmts, projectID)
	if err != nil {
		return nil, err
	}

	objectTypes := map[string]string{}
	options := &database.ListOptions[domain.UserField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
		),
		Pagination: database.Page[domain.UserField]{
			Limit: lockoutPageSize,
			OrderBy: database.OrderBy[domain.UserField]{
				Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
				Direction: database.OrderAsc,
			},
		},
	}
	queryOptions := UserQueryOptions{AttributeKeys: keys, SkipAttributes: len(keys) == 0}
	first, err := stmts.ListUsers(WithAuthzListUnrestricted(ctx), options, queryOptions)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list the users for the lockout check")
	}
	type group struct {
		kind  lockout.UserKind
		count int64
	}
	groups := map[string]*group{}
	for user, err := range first.Iterate(func(cursor []byte) (*database.ListResult[*domain.User], error) {
		options.Pagination.Cursor = cursor
		return stmts.ListUsers(WithAuthzListUnrestricted(ctx), options, queryOptions)
	}) {
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the users for the lockout check")
		}
		credentials := held[user.ID]
		if len(credentials) == 0 {
			continue
		}
		objectType, ok := objectTypes[user.SchemaURL]
		if !ok {
			schema, err := stmts.GetJSONSchemaByID(ctx, projectID, user.SchemaURL)
			if err != nil {
				return nil, domain.ErrInternal(err).WithMessage("failed to read a user's schema for the lockout check")
			}
			if schema.ObjectType != nil {
				objectType = *schema.ObjectType
			}
			objectTypes[user.SchemaURL] = objectType
		}
		var missing []string
		if identifier := identifiers[objectType]; identifier != "" {
			if value, found := user.Attributes.Get(domain.AttributeKey(identifier)); !found || value == nil || value == "" {
				missing = []string{identifier}
			}
		}
		slices.Sort(credentials)
		key := fmt.Sprintf("%s|%v|%v", objectType, credentials, missing)
		if groups[key] == nil {
			groups[key] = &group{kind: lockout.UserKind{Schema: objectType, Has: credentials, Missing: missing}}
		}
		groups[key].count++
	}

	kinds := make([]lockout.UserKind, 0, len(groups))
	for _, g := range groups {
		g.kind.Count = g.count
		kinds = append(kinds, g.kind)
	}
	return kinds, nil
}

// schemaIdentifiers is the x-identifier of each schema the release pins, by
// object type. A user of a type the release does not pin has none.
func schemaIdentifiers(content domain.ReleaseContent) (map[string]string, error) {
	identifiers := map[string]string{}
	for _, schema := range content.Schemas {
		if schema.ObjectType == nil {
			continue
		}
		document, err := schema.Document()
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read a schema for the lockout check")
		}
		identifiers[*schema.ObjectType] = domain.NewSchemaReader(document).String(domain.SchemaAnnotationIdentifier)
	}
	return identifiers, nil
}

// heldCredentials maps each user of the project to the credential kinds they
// hold: password, passkey, sso. A passkey counts verified or not, as the
// sign-in challenge lists every one the user has.
func heldCredentials(ctx context.Context, stmts AllStatements, projectID string) (map[string][]string, error) {
	held := map[string][]string{}
	add := func(userID, credential string) {
		if !slices.Contains(held[userID], credential) {
			held[userID] = append(held[userID], credential)
		}
	}

	passwords := &database.ListOptions[domain.UserPasswordField]{
		Filter: database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		Pagination: database.Page[domain.UserPasswordField]{
			Limit:   lockoutPageSize,
			OrderBy: database.OrderBy[domain.UserPasswordField]{Columns: []database.Column[domain.UserPasswordField]{database.Col(domain.UserPasswordFieldID)}},
		},
	}
	firstPasswords, err := stmts.ListUserPasswords(ctx, passwords)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list the passwords for the lockout check")
	}
	for password, err := range firstPasswords.Iterate(func(cursor []byte) (*database.ListResult[*domain.UserPassword], error) {
		passwords.Pagination.Cursor = cursor
		return stmts.ListUserPasswords(ctx, passwords)
	}) {
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the passwords for the lockout check")
		}
		add(password.UserID, lockout.CredentialPassword)
	}

	passkeys := &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
		Pagination: database.Page[domain.UserPasskeyField]{
			Limit:   lockoutPageSize,
			OrderBy: database.OrderBy[domain.UserPasskeyField]{Columns: []database.Column[domain.UserPasskeyField]{database.Col(domain.UserPasskeyFieldID)}},
		},
	}
	firstPasskeys, err := stmts.ListUserPasskeys(ctx, passkeys)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list the passkeys for the lockout check")
	}
	for passkey, err := range firstPasskeys.Iterate(func(cursor []byte) (*database.ListResult[*domain.UserPasskey], error) {
		passkeys.Pagination.Cursor = cursor
		return stmts.ListUserPasskeys(ctx, passkeys)
	}) {
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the passkeys for the lockout check")
		}
		add(passkey.UserID, lockout.CredentialPasskey)
	}

	links := &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
		Pagination: database.Page[domain.IDPIdentityLinkField]{
			Limit:   lockoutPageSize,
			OrderBy: database.OrderBy[domain.IDPIdentityLinkField]{Columns: []database.Column[domain.IDPIdentityLinkField]{database.Col(domain.IDPIdentityLinkFieldID)}},
		},
	}
	firstLinks, err := stmts.ListIDPIdentityLinks(ctx, links)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list the identity links for the lockout check")
	}
	for link, err := range firstLinks.Iterate(func(cursor []byte) (*database.ListResult[*domain.IDPIdentityLink], error) {
		links.Pagination.Cursor = cursor
		return stmts.ListIDPIdentityLinks(ctx, links)
	}) {
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the identity links for the lockout check")
		}
		add(link.UserID, lockout.CredentialSSO)
	}
	return held, nil
}

type lockoutAcceptedKey struct{}

// WithLockoutAccepted marks a deploy whose lockout is on purpose, so the
// lockout check lets it through. The spike sets it only from code; the
// product version is an explicit override on the deploy request.
func WithLockoutAccepted(ctx context.Context) context.Context {
	return context.WithValue(ctx, lockoutAcceptedKey{}, true)
}

func lockoutAccepted(ctx context.Context) bool {
	accepted, _ := ctx.Value(lockoutAcceptedKey{}).(bool)
	return accepted
}
