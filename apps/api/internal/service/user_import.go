package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/flowdefinition"
)

// MaxImportUsers is the most users one importUsers call takes.
const MaxImportUsers = 500

// maxImportUserIDBytes bounds the source's id for a user, as the vouch call
// bounds the app's id: both are the subject of an app: link.
const maxImportUserIDBytes = 255

// ImportUsersInput is one importUsers call (docs/design/api/on-ramp.md §3).
type ImportUsersInput struct {
	ProjectID string
	// Source is the slug of an application of the project: every user is
	// linked to it as app:<Source> with the source's id.
	Source string
	Users  []ImportUser
	// CheckExisting, when set, is asked before an existing user is changed;
	// its refusal fails that user. The handler holds the cover check here
	// (ADR 094 §4): the import may set a password, which lets someone in.
	CheckExisting func(ctx context.Context, userID string) error
	// LoginConfig is the project's live login config, nil for none. A user
	// that names no schema gets the one the config signs users up with.
	LoginConfig *domain.Release
}

// ImportUser is one user of an import.
type ImportUser struct {
	// ID is the source's id for the user; the import is idempotent by it.
	ID string
	// SchemaURL is the user's schema; empty takes the one sign-up uses.
	SchemaURL     string
	Attributes    map[string]any
	EmailVerified bool
	// EncodedHash is the password hash the source wrote, empty for none.
	EncodedHash   string
	IdentityLinks []ImportIdentityLink
}

// ImportIdentityLink links an imported user to an identity provider of the
// project.
type ImportIdentityLink struct {
	ConnectionID string
	Subject      string
}

// ImportUserStatus is what the import did with one user.
type ImportUserStatus string

const (
	ImportUserCreated   ImportUserStatus = "created"
	ImportUserUpdated   ImportUserStatus = "updated"
	ImportUserUnchanged ImportUserStatus = "unchanged"
	ImportUserFailed    ImportUserStatus = "failed"
)

// ImportUserResult answers for one user, in the order the call listed them.
type ImportUserResult struct {
	ID     string
	UserID string
	Status ImportUserStatus
	// Err is set when Status is failed: a domain error, never a server fault.
	Err *domain.Error
}

// ImportUsers creates or updates each user in a transaction of its own, so
// one user's failure leaves the others in place. It answers a server fault as
// an error for the whole call: the users before it are committed, and a
// retry of the same call finds them unchanged.
func (s *userService) ImportUsers(ctx context.Context, input ImportUsersInput) (_ []ImportUserResult, err error) {
	ctx, end := startSpan(ctx, "UserService.ImportUsers")
	defer end(&err)

	if len(input.Users) == 0 || len(input.Users) > MaxImportUsers {
		return nil, domain.ErrUserInvalid().WithMessage(fmt.Sprintf("An import takes 1 to %d users; send the rest in another call.", MaxImportUsers))
	}
	application, err := s.requireImportSource(ctx, input.ProjectID, input.Source)
	if err != nil {
		return nil, err
	}
	source := domain.AppIdentityLinkSource(input.Source)
	var signUpSchema string
	var signUpErr error
	if slices.ContainsFunc(input.Users, func(user ImportUser) bool { return user.SchemaURL == "" }) {
		signUpSchema, signUpErr = s.signUpUserSchema(ctx, input.ProjectID, application.ID, input.LoginConfig)
		if signUpErr != nil && domain.IsServerFault(signUpErr) {
			return nil, signUpErr
		}
	}

	results := make([]ImportUserResult, len(input.Users))
	seen := make(map[string]bool, len(input.Users))
	for i, user := range input.Users {
		results[i] = ImportUserResult{ID: user.ID}
		if seen[user.ID] {
			failImport(&results[i], domain.ErrUserInvalid().WithMessage("The id appears more than once in this import; each user is listed once."))
			continue
		}
		seen[user.ID] = true
		if user.SchemaURL == "" {
			if signUpErr != nil {
				de, _ := errors.AsType[domain.Error](signUpErr)
				failImport(&results[i], de)
				continue
			}
			user.SchemaURL = signUpSchema
		}
		userID, status, err := s.importUser(ctx, input, source, user)
		if err != nil {
			if de, ok := errors.AsType[domain.Error](err); ok && !domain.IsServerFault(de) {
				results[i].UserID = userID
				failImport(&results[i], de)
				continue
			}
			if !domain.IsServerFault(err) {
				err = domain.ErrInternal(err).WithMessage("failed to import a user")
			}
			return nil, err
		}
		results[i].UserID = userID
		results[i].Status = status
	}
	return results, nil
}

func failImport(result *ImportUserResult, err domain.Error) {
	result.Status = ImportUserFailed
	result.Err = &err
}

// requireImportSource holds the import to an application of the project, the
// one whose ids its users are linked by.
func (s *userService) requireImportSource(ctx context.Context, projectID, slug string) (*domain.Application, error) {
	application, err := s.v2Pool.Statements().GetApplication(ctx, database.And(
		database.Equal(database.Col(domain.ApplicationFieldProjectID), projectID),
		database.Equal(database.Col(domain.ApplicationFieldSlug), slug),
	))
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrUserInvalid().WithMessage(
			"source names no application of this project. Use the slug of the application whose users these are, as getLoginConfig lists it.")
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to look up the import's application")
	}
	return application, nil
}

// signUpUserSchema returns the user schema revision the project's live login
// config signs the application's users up with, the one a vouch without a
// schema of its own creates users of too.
func (s *userService) signUpUserSchema(ctx context.Context, projectID, applicationID string, release *domain.Release) (string, error) {
	noSignUp := domain.ErrUserInvalid().WithMessage(
		"schema is missing, and the project's login config has no sign-up to take it from. Name the schema, as listSchemas lists it.")
	if release == nil {
		return "", noSignUp
	}
	pinned := release.Pins(domain.ReleasePointerKindFlowDefinition)
	if len(pinned) == 0 {
		return "", noSignUp
	}
	revisionIDs := make([]string, 0, len(pinned))
	for _, pin := range pinned {
		revisionIDs = append(revisionIDs, pin.RevisionID)
	}
	stmts := s.v2Pool.Statements()
	definitions, err := stmts.ListFlowDefinitions(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.FlowDefinitionField]{
		Filter: flowdefinition.ByIDs(projectID, revisionIDs),
	}, FlowDefinitionQueryOptions{})
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to read the login config's flows")
	}
	signUp, err := flowengine.EntryByAudience(definitions.Items, flowengine.EntryCriteria{
		Purpose: domain.FlowDefinitionPurposeRegister,
		Hint:    flowengine.EntryHint{AppID: &applicationID},
	})
	if err != nil {
		return "", noSignUp
	}
	handle, err := userSchemaHandle(ctx, stmts, s.builtinBases, projectID, signUp.UserSchema)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to resolve the sign-up's user schema")
	}
	pin, ok := release.Pins(domain.ReleasePointerKindSchema)[handle]
	if !ok {
		return "", domain.ErrInternal(nil).WithMessage(fmt.Sprintf("login config does not pin user schema %q", handle))
	}
	return pin.RevisionID, nil
}

func (s *userService) importUser(ctx context.Context, input ImportUsersInput, source string, user ImportUser) (string, ImportUserStatus, error) {
	if user.ID == "" || len(user.ID) > maxImportUserIDBytes {
		return "", "", domain.ErrUserInvalid().WithMessage(fmt.Sprintf("id must be 1 to %d bytes.", maxImportUserIDBytes))
	}
	for _, link := range user.IdentityLinks {
		if link.ConnectionID == "" || link.Subject == "" {
			return "", "", domain.ErrUserInvalid().WithMessage("Each identity link names an idp_id and a subject.")
		}
	}
	var password *SetPasswordUserAction
	if user.EncodedHash != "" {
		password = NewSetUserPasswordAction(SetPasswordInput{
			ProjectID:   input.ProjectID,
			EncodedHash: user.EncodedHash,
			Source:      domain.EventSourceImport,
		}, s.hashers, s.passwords)
		// The user id is set once known; Prepare only validates the hash.
		if err := password.Prepare(ctx); err != nil {
			return "", "", err
		}
	}

	existing, err := s.v2Pool.Statements().GetIDPIdentityLink(ctx, database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), input.ProjectID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSource), source),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSubject), user.ID),
	))
	switch {
	case err == nil:
		return s.updateImportedUser(ctx, input, existing.UserID, user, password)
	case isNoRow(err):
		userID, err := s.createImportedUser(ctx, input, source, user, password)
		return userID, ImportUserCreated, err
	default:
		return "", "", domain.ErrInternal(err).WithMessage("failed to look up the user's link")
	}
}

// importedVerifiedEmail is the email the source says the user proved: the
// email attribute, when the import marks it verified. Empty for none.
func importedVerifiedEmail(user ImportUser) string {
	if !user.EmailVerified {
		return ""
	}
	email, _ := user.Attributes["email"].(string)
	return strings.TrimSpace(email)
}

func isNoRow(err error) bool {
	_, ok := errors.AsType[*database.NoRowFoundError](err)
	return ok
}

func (s *userService) createImportedUser(ctx context.Context, input ImportUsersInput, source string, user ImportUser, password *SetPasswordUserAction) (string, error) {
	create := NewCreateUserAction(CreateUserInput{
		ProjectID:  input.ProjectID,
		SchemaURL:  user.SchemaURL,
		Attributes: user.Attributes,
		Source:     domain.EventSourceImport,
	}, s.schemaStore)
	if err := create.Prepare(ctx); err != nil {
		return "", err
	}
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// A retry replays the closure, so the user id is minted afresh.
		create.CreateUser.ID = ""
		if err := create.Apply(ctx, stmts); err != nil {
			return err
		}
		userID := create.CreateUser.ID
		if err := createImportLink(ctx, stmts, &domain.IDPIdentityLink{
			ProjectID: input.ProjectID, Source: source, Subject: user.ID, UserID: userID,
		}); err != nil {
			return err
		}
		if password != nil {
			password.UserID = userID
			password.NewUser = true
			if err := password.Apply(ctx, stmts); err != nil {
				return err
			}
		}
		for _, link := range user.IdentityLinks {
			if err := createImportLink(ctx, stmts, &domain.IDPIdentityLink{
				ProjectID: input.ProjectID, ConnectionID: link.ConnectionID, Subject: link.Subject, UserID: userID,
			}); err != nil {
				return err
			}
		}
		if email := importedVerifiedEmail(user); email != "" {
			return SetUserVerifiedEmail(ctx, stmts, input.ProjectID, userID, email)
		}
		return nil
	})
	if err != nil {
		if unique, ok := errors.AsType[*database.UniqueError](err); ok {
			// The user's attributes are the likely loser; name them as
			// createUser does.
			keys, lookupErr := listConflictingUniqueAttributes(ctx, s.v2Pool.Statements(), input.ProjectID, create.CreateUser.ID,
				create.CreateUser.Attributes, create.CreateUser.Attributes.UniqueTeamScopes(nil, create.CreateUser.AttributeTeamScope()))
			if lookupErr == nil && len(keys) > 0 {
				return "", domain.ErrUserAlreadyExists().WithParent(unique).WithDetails(domain.UserAttributesDetails{Keys: keys})
			}
			return "", domain.ErrUserConflict().WithParent(unique).
				WithMessage("Another user holds this id or one of these identity links. Send the call again: a user imported meanwhile is updated.")
		}
		return "", err
	}
	return create.CreateUser.ID, nil
}

func (s *userService) updateImportedUser(ctx context.Context, input ImportUsersInput, userID string, user ImportUser, password *SetPasswordUserAction) (string, ImportUserStatus, error) {
	current, err := s.v2Pool.Statements().GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), UserQueryOptions{})
	if err != nil {
		if isNoRow(err) {
			return userID, "", domain.ErrUserConflict().WithMessage("The user was deleted while it was imported. Send the call again.")
		}
		return userID, "", domain.ErrInternal(err).WithMessage("failed to get user from database")
	}

	var actions []UserAction
	patch, err := s.importPatch(ctx, input.ProjectID, current, user)
	if err != nil {
		return userID, "", err
	}
	if patch != nil {
		actions = append(actions, patch)
	}
	if password != nil {
		hasPassword, err := s.hasPassword(ctx, input.ProjectID, userID)
		if err != nil {
			return userID, "", err
		}
		// An imported password never replaces one the user has.
		if !hasPassword {
			password.UserID = userID
			password.EndPersonalAccessTokensIn(s.tokenProjectID)
			actions = append(actions, password)
		}
	}
	var links []*domain.IDPIdentityLink
	for _, link := range user.IdentityLinks {
		held, err := s.v2Pool.Statements().GetIDPIdentityLink(ctx, database.And(
			database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), input.ProjectID),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldConnectionID), link.ConnectionID),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldSubject), link.Subject),
		))
		switch {
		case err == nil && held.UserID == userID:
			continue
		case err == nil:
			return userID, "", domain.ErrUserInvalid().WithMessage("An identity link names a provider account another user is linked to.")
		case !isNoRow(err):
			return userID, "", domain.ErrInternal(err).WithMessage("failed to look up an identity link")
		}
		links = append(links, &domain.IDPIdentityLink{
			ProjectID: input.ProjectID, ConnectionID: link.ConnectionID, Subject: link.Subject, UserID: userID,
		})
	}
	// A verified email the source sends is recorded unless it is the one
	// recorded; an unverified one leaves what the user proved since.
	verifiedEmail := importedVerifiedEmail(user)
	if verifiedEmail != "" {
		recorded, err := s.v2Pool.Statements().GetUserVerifiedEmail(ctx, input.ProjectID, userID)
		if err != nil {
			return userID, "", domain.ErrInternal(err).WithMessage("failed to read the user's verified email")
		}
		if recorded == verifiedEmail {
			verifiedEmail = ""
		}
	}
	if len(actions) == 0 && len(links) == 0 && verifiedEmail == "" {
		return userID, ImportUserUnchanged, nil
	}
	if input.CheckExisting != nil {
		if err := input.CheckExisting(ctx, userID); err != nil {
			return userID, "", err
		}
	}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		for _, action := range actions {
			if err := action.Apply(ctx, tx.Statements()); err != nil {
				return err
			}
		}
		for _, link := range links {
			link.ID = ""
			if err := createImportLink(ctx, tx.Statements(), link); err != nil {
				return err
			}
		}
		if verifiedEmail != "" {
			return SetUserVerifiedEmail(ctx, tx.Statements(), input.ProjectID, userID, verifiedEmail)
		}
		return nil
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return userID, "", domain.ErrUserConflict().WithParent(err).
				WithMessage("Another user took one of these values or links meanwhile. Send the call again.")
		}
		return userID, "", err
	}
	return userID, ImportUserUpdated, nil
}

// importPatch replaces the user's attributes and schema with the import's,
// or answers nil when they already match.
func (s *userService) importPatch(ctx context.Context, projectID string, current *domain.User, user ImportUser) (*PatchUserAction, error) {
	schema, err := s.schemaStore.GetJSONSchemaByID(ctx, projectID, user.SchemaURL)
	if err != nil {
		if isNoRow(err) {
			return nil, domain.ErrUserInvalid().
				WithMessage("schema is not known to the system. First create a schema, then import users.").
				WithDetails(domain.UserSchemaUnknownDetails{Schema: user.SchemaURL})
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get schema from database")
	}
	have, err := current.Attributes.ToMap()
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the user's attributes")
	}
	same, err := sameJSON(have, user.Attributes)
	if err != nil {
		return nil, domain.ErrUserInvalid().WithMessage("attributes cannot be read as JSON.").WithParent(err)
	}
	if same && schema.URL == current.SchemaURL {
		return nil, nil
	}
	// A merge patch that drops what the import leaves out replaces the
	// attributes as a whole.
	attrs := make(map[string]any, len(user.Attributes)+len(have))
	for key := range have {
		attrs[key] = nil
	}
	maps.Copy(attrs, user.Attributes)
	in := PatchUserInput{ProjectID: projectID, UserID: current.ID, Attributes: attrs, Source: domain.EventSourceImport}
	if schema.URL != current.SchemaURL {
		in.SchemaURL = &schema.URL
	}
	patch := NewPatchUserAction(in, s.v2Pool, s.schemaStore)
	if err := patch.Prepare(ctx); err != nil {
		return nil, err
	}
	return patch, nil
}

func (s *userService) hasPassword(ctx context.Context, projectID, userID string) (bool, error) {
	_, err := s.v2Pool.Statements().GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	if isNoRow(err) {
		return false, nil
	}
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to get user password from database")
	}
	return true, nil
}

// sameJSON compares two attribute maps as JSON documents, so a number read
// back from storage equals the one a request sent.
func sameJSON(a, b map[string]any) (bool, error) {
	var na, nb any
	for _, pair := range []struct {
		in  map[string]any
		out *any
	}{{a, &na}, {b, &nb}} {
		raw, err := json.Marshal(pair.in)
		if err != nil {
			return false, err
		}
		if err := json.Unmarshal(raw, pair.out); err != nil {
			return false, err
		}
	}
	return reflect.DeepEqual(na, nb), nil
}

// createImportLink stores one link and records it. A connection that is not
// the project's fails the user.
func createImportLink(ctx context.Context, stmts AllStatements, link *domain.IDPIdentityLink) error {
	if err := stmts.CreateIDPIdentityLink(ctx, link); err != nil {
		if _, ok := errors.AsType[*database.ForeignKeyError](err); ok {
			return domain.ErrUserInvalid().WithParent(err).
				WithMessage("An identity link's idp_id names no identity provider of this project. Use an id that queryIdps lists.")
		}
		return err
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeIDPIdentityLinkCreated,
		Category:   domain.EventCategoryEntity,
		ProjectID:  link.ProjectID,
		EntityType: "idp_identity_link",
		EntityID:   link.ID,
		UserID:     link.UserID,
		Payload: domain.IDPIdentityLinkCreatedPayload{
			ConnectionID: link.ConnectionID,
			Source:       link.Source,
			UserID:       link.UserID,
		},
	})
}
