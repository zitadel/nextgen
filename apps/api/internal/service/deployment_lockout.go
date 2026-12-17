package service

import (
	"context"
	"sort"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/lockout"
)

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
// them: their schema's object type, the credentials they hold (one sso
// credential per connection they are linked to), and whether
// they lack the attribute the release's schema for that type identifies them
// by. A user holding no credential is left out: they could not sign in under
// any configuration, so a deploy locks nobody out of anything. The grouping
// is one statement, so the cost does not grow with the users.
func userKinds(ctx context.Context, stmts AllStatements, projectID string, content domain.ReleaseContent) ([]lockout.UserKind, error) {
	identifiers, err := schemaIdentifiers(content)
	if err != nil {
		return nil, err
	}
	groups, err := stmts.ListUserLoginGroups(ctx, projectID, identifiers)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to group the users for the lockout check")
	}
	kinds := make([]lockout.UserKind, 0, len(groups))
	for _, group := range groups {
		kind := lockout.UserKind{Schema: group.ObjectType, Has: []string{}, Count: group.Count}
		if group.HasPasskey {
			kind.Has = append(kind.Has, lockout.CredentialPasskey)
		}
		if group.HasPassword {
			kind.Has = append(kind.Has, lockout.CredentialPassword)
		}
		for _, slug := range group.SSOConnections {
			kind.Has = append(kind.Has, lockout.SSOCredential(slug))
		}
		if group.MissingIdentifier {
			kind.Missing = []string{identifiers[group.ObjectType]}
		}
		kinds = append(kinds, kind)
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
