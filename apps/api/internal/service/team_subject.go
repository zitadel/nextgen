package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ResolveTeamSubjectInput names a person by what a team connection's
// provider asserted about them, outside a sign-in: an identity assertion
// grant's verified claims. The caller verified the assertion (signature,
// audience, expiry); this only decides who it is about.
type ResolveTeamSubjectInput struct {
	ProjectID string
	// Issuer is the assertion's iss, the issuer of the team connection's
	// document, compared exactly.
	Issuer string
	// Subject is the assertion's sub at that issuer.
	Subject string
	// Email and EmailVerified are what the provider asserted about the
	// email; they matter only when no account is linked to the subject.
	Email         string
	EmailVerified bool
}

// ResolvedTeamSubject is the user an assertion is about, and the team
// connection that vouches for them.
type ResolvedTeamSubject struct {
	UserID       string
	TeamID       string
	ConnectionID string
	// Created reports that the user was created for this assertion.
	Created bool
}

// TeamSubjectService finds, or creates, the user a team connection's
// provider asserts, by the rules a sign-in through the connection follows:
// the identity link decides, and without one a user is created only for a
// verified email of the connection's domains, owned by the team. It never
// links an account by its email.
type TeamSubjectService struct {
	db           *DB
	teams        *TeamConnectionService
	flows        FlowService
	users        UserService
	schemaStore  domain.JSONSchemaStore
	builtinBases domain.BuiltinSchemaBases
}

// NewTeamSubjectService builds the service. flows picks the user schema a
// new user gets: the one the project's login flow for the team creates
// users with.
func NewTeamSubjectService(db *DB, teams *TeamConnectionService, flows FlowService, users UserService, schemaStore domain.JSONSchemaStore, builtinBases domain.BuiltinSchemaBases) *TeamSubjectService {
	return &TeamSubjectService{db: db, teams: teams, flows: flows, users: users, schemaStore: schemaStore, builtinBases: builtinBases}
}

// Resolve returns the user in's assertion is about. It answers
// [domain.ErrTeamConnectionNotFound] when no live team connection of the
// project has the issuer, [domain.ErrTeamConnectionInvalid] when several
// do, [domain.ErrTeamConnectionCreationRefused] when nobody is linked and
// the connection may not create the user, and
// [domain.ErrUserAlreadyExists] when an account holds the email: the
// person signs in through the login once, which asks that account's proof.
func (s *TeamSubjectService) Resolve(ctx context.Context, in ResolveTeamSubjectInput) (_ *ResolvedTeamSubject, err error) {
	ctx, end := startSpan(ctx, "TeamSubjectService.Resolve")
	defer end(&err)

	if in.ProjectID == "" || in.Issuer == "" || in.Subject == "" {
		return nil, domain.ErrRequestInvalid().WithMessage("an assertion names its project, issuer and subject")
	}
	connection, err := s.teams.ByIssuer(ctx, in.ProjectID, in.Issuer)
	if err != nil {
		return nil, err
	}
	resolved := &ResolvedTeamSubject{TeamID: connection.TeamID, ConnectionID: connection.ConnectionID}

	stmts := s.db.Statements()
	link, err := stmts.GetIDPIdentityLink(ctx, database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), in.ProjectID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldConnectionID), connection.ConnectionID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSubject), in.Subject),
	))
	switch _, missing := errors.AsType[*database.NoRowFoundError](err); {
	case err == nil:
		// Only an active user: a deactivated one acts for no one.
		user, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), in.ProjectID),
			database.Equal(database.Col(domain.UserFieldID), link.UserID),
			database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
		), UserQueryOptions{})
		if _, gone := errors.AsType[*database.NoRowFoundError](err); gone {
			return nil, domain.ErrUserNotFound()
		}
		if err != nil {
			return nil, fmt.Errorf("resolve team subject: read the linked user: %w", err)
		}
		resolved.UserID = user.ID
		return resolved, nil
	case !missing:
		return nil, fmt.Errorf("resolve team subject: read the identity link: %w", err)
	}

	if !in.EmailVerified || !connection.HoldsEmail(in.Email) {
		return nil, domain.ErrTeamConnectionCreationRefused()
	}
	schemaURL, err := s.userSchema(ctx, in.ProjectID, connection.TeamID)
	if err != nil {
		return nil, err
	}
	userID, err := stmts.NewManagedID(string(domain.PrefixUser))
	if err != nil {
		return nil, fmt.Errorf("resolve team subject: mint user id: %w", err)
	}
	teamID := connection.TeamID
	create := NewCreateUserAction(CreateUserInput{
		ProjectID:            in.ProjectID,
		SchemaURL:            schemaURL,
		Attributes:           map[string]any{"email": in.Email},
		ID:                   userID,
		LifecycleOwnerTeamID: &teamID,
	}, s.schemaStore)
	link = &domain.IDPIdentityLink{
		ProjectID:    in.ProjectID,
		ConnectionID: connection.ConnectionID,
		Subject:      in.Subject,
		UserID:       userID,
	}
	if err := s.users.ApplyActions(ctx, create, &teamSubjectLinkAction{link: link}); err != nil {
		if unique, ok := errors.AsType[*database.UniqueError](err); ok {
			// Audited like a create through the user API.
			emitUserCreateFailedBestEffort(ctx, stmts, in.ProjectID, unique)
		}
		if domain.IsUserInvalid(err) {
			// The schema needs more than the email the assertion carries:
			// the person signs in through the login, which collects it.
			return nil, domain.ErrTeamConnectionCreationRefused().WithParent(err)
		}
		return nil, err
	}
	resolved.UserID = userID
	resolved.Created = true
	return resolved, nil
}

// userSchema returns the schema the project's login flow for the team
// creates users with, read from the release the request serves, else from
// the one the project's newest primary origin serves.
func (s *TeamSubjectService) userSchema(ctx context.Context, projectID, teamID string) (string, error) {
	stmts := s.db.Statements()
	if resolution := RuntimeResolutionFromContext(ctx); resolution == nil || resolution.Release == nil {
		deployment, err := newestPrimary(ctx, stmts, projectID)
		if err != nil {
			return "", fmt.Errorf("resolve team subject: read the live login config: %w", err)
		}
		if deployment == nil {
			return "", domain.ErrTeamConnectionCreationRefused().WithMessage("the project serves no login config to create users by")
		}
		if ctx, err = withDeploymentRelease(ctx, stmts, projectID, deployment.ID); err != nil {
			return "", err
		}
	}
	definition, err := s.flows.Resolve(ctx, ResolveFlowRequest{
		ProjectID: projectID,
		Purpose:   domain.FlowDefinitionPurposeLogin,
		Hint:      flowengine.EntryHint{TeamID: &teamID},
	})
	if err != nil {
		return "", err
	}
	schema, err := resolveUserSchema(ctx, stmts, s.builtinBases, projectID, definition.UserSchema)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage(fmt.Sprintf("failed to resolve user schema %q of flow definition %s", definition.UserSchema, definition.ID))
	}
	return schema.URL, nil
}

// teamSubjectLinkAction links the subject to the user created in the same
// transaction.
type teamSubjectLinkAction struct {
	link *domain.IDPIdentityLink
}

func (a *teamSubjectLinkAction) Prepare(context.Context) error { return nil }

func (a *teamSubjectLinkAction) Apply(ctx context.Context, stmts AllStatements) error {
	if err := stmts.CreateIDPIdentityLink(ctx, a.link); err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			// Another request linked the subject first.
			return domain.ErrUserAlreadyExists().WithParent(err)
		}
		return fmt.Errorf("resolve team subject: link identity: %w", err)
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeIDPIdentityLinkCreated,
		Category:   domain.EventCategoryEntity,
		ProjectID:  a.link.ProjectID,
		EntityType: "idp_identity_link",
		EntityID:   a.link.ID,
		UserID:     a.link.UserID,
		Payload:    domain.IDPIdentityLinkCreatedPayload{ConnectionID: a.link.ConnectionID, UserID: a.link.UserID},
	})
}

var _ UserAction = (*teamSubjectLinkAction)(nil)

// ResolveTeamMemberInput is an assertion from a team's trusted issuer, whose
// subject means nothing here: only its email names the person.
type ResolveTeamMemberInput struct {
	ProjectID string
	TeamID    string
	Email     string
}

// ResolveMember returns the one member of the team whose email is the
// address, whole and with case ignored. It never creates a user and never
// links one. The address must be a unique claim of the user's (its schema
// marks email x-unique), so no second account holds it; with no match, or
// with more than one through claims of different scopes, it answers
// [domain.ErrUserNotFound]. Only an active user with an active membership
// counts: the team vouches for its members, not for anyone with the
// address.
func (s *TeamSubjectService) ResolveMember(ctx context.Context, in ResolveTeamMemberInput) (_ *ResolvedTeamSubject, err error) {
	ctx, end := startSpan(ctx, "TeamSubjectService.ResolveMember")
	defer end(&err)

	if in.ProjectID == "" || in.TeamID == "" || in.Email == "" {
		return nil, domain.ErrRequestInvalid().WithMessage("an assertion names its project, team and email")
	}
	teamID := in.TeamID
	// Limit 2: one is the answer, a second makes it ambiguous. The grant
	// resolves for the assertion, not for a caller's view of the users.
	listed, err := s.db.Statements().ListUsers(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.UserField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), in.ProjectID),
			database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
		),
		Pagination: database.Page[domain.UserField]{
			Limit: 2,
			OrderBy: database.OrderBy[domain.UserField]{
				Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
				Direction: database.OrderAsc,
			},
		},
	}, UserQueryOptions{
		AttributeKeys:        []string{"email"},
		Attributes:           []domain.Attribute{{Key: "email", Value: in.Email}},
		UniqueAttributesOnly: true,
		MembershipTeamID:     &teamID,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve team member: list users: %w", err)
	}
	if len(listed.Items) != 1 {
		return nil, domain.ErrUserNotFound()
	}
	return &ResolvedTeamSubject{UserID: listed.Items[0].ID, TeamID: in.TeamID}, nil
}
