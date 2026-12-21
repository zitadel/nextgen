package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/muhlemmer/gu"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	v2user "github.com/zitadel/nextgen/internal/storage/user"
)

const (
	userFieldCreatedAt            = "created_at"
	userFieldID                   = "id"
	userFieldIdentifier           = "identifier"
	userFieldSchema               = "schema"
	userFieldSchemaObjectType     = "schema_object_type"
	userFieldStatus               = "status"
	userFieldTeamID               = "team_id"
	userFieldLifecycleOwnerTeamID = "lifecycle_owner_team_id"
)

// ---- Input types -------------------------------------------------------------

type CreateUserInput struct {
	ProjectID string
	TeamID    *string
	// LifecycleOwnerTeamID makes that team the owner of the user's lifecycle
	// and the user a member of it (ADR 024); nil creates a self-owned user.
	LifecycleOwnerTeamID *string
	// SchemaURL names the schema Attributes is validated against.
	SchemaURL string
	// Attributes is the schema-defined content only, without envelope fields.
	Attributes map[string]any
	ID         string
}

type UserAction interface {
	Prepare(ctx context.Context) error
	Apply(ctx context.Context, stmts AllStatements) error
}

type SetPasswordInput struct {
	ProjectID string
	UserID    string
	Password  string
	// SelfService is true when the user sets their own password. Only then
	// does the password policy compare it with the user's kept passwords: an
	// administrator setting it, or a new user, has none to compare with, and an
	// administrator must not learn whether a guess matches an old one.
	// ChangeMyPassword sets it.
	SelfService bool
	// SessionID is the session of a self-service set, which its event records.
	SessionID string
	// NewUser is true when the set is part of creating the user, who does not
	// exist when the password is checked.
	NewUser bool
	// EarlyCheck is true for a check ahead of the set itself, which checks
	// again: its decision is not recorded.
	EarlyCheck bool
}

type GetUserInput struct {
	ProjectID string
	TeamID    *string
	UserID    string
}

type PatchUserInput struct {
	ProjectID string
	UserID    string
	// SchemaURL, when non-nil, moves the user's schema pointer (ADR 009 §4);
	// the merged attributes are validated against the new schema.
	SchemaURL *string
	// Attributes is the partial attribute patch; nil values delete.
	Attributes map[string]any
	// DryRun answers what the patch would answer now and writes nothing.
	DryRun bool
	// IdentifierChange, when set, is asked before a patch that changes what
	// a sign-in identifies the user by (domain.IdentifierChanged), a dry run
	// included; its error refuses the patch (ADR 094 §4). It runs outside
	// the write's transaction, with the state the patch was computed from.
	IdentifierChange func(ctx context.Context) error
}

type PatchMyUserInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self domain.Self
	// Attributes is the partial attribute patch; nil values delete. The
	// schema pointer is not self-service: it stays where it is.
	Attributes map[string]any
	// IdentifierChange, when set, is asked before a patch that changes what
	// a sign-in identifies the user by, as on PatchUserInput.
	IdentifierChange func(ctx context.Context) error
}

// UnlinkMyIdentityInput is a user removing a provider account from their own
// user.
type UnlinkMyIdentityInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self   domain.Self
	LinkID string
}

// DeleteMyPasskeyInput is a user removing one of their own passkeys.
type DeleteMyPasskeyInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self      domain.Self
	PasskeyID string
	// AuthAttemptID is the attempt on the caller's session that proves the
	// removal with a check of another passkey (ADR 097 §4.6, rule 5); empty
	// when the request names none, and the session must have signed in recently.
	AuthAttemptID string
}

// DeletePasskeyInput is an administrator removing a passkey of a user.
type DeletePasskeyInput struct {
	ProjectID string
	UserID    string
	PasskeyID string
}

// RenameMyPasskeyInput is a user renaming one of their own passkeys.
type RenameMyPasskeyInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self      domain.Self
	PasskeyID string
	Name      string
}

// UnlinkMyIdentityInput is a user removing a provider account from their own
// user.
type UnlinkMyIdentityInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self   domain.Self
	LinkID string
}

// RecentSignInInput names the caller, whose session is the one they ask with.
type RecentSignInInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self domain.Self
}

// DeleteMyUserInput is a user deleting their own account.
type DeleteMyUserInput struct {
	Self domain.Self
}

// ChangeMyPasswordInput is a user changing their own password.
type ChangeMyPasswordInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self            domain.Self
	CurrentPassword string
	NewPassword     string
}

type ListUsersInput struct {
	ProjectID string
	PageToken string
	Limit     int
	Sorting   *Sorting // optional; defaults to createdAt desc
	Filters   []Filter
	// IncludeTeams embeds each user's team memberships (ADR 059).
	IncludeTeams bool
	// IncludeLifecycleOwnerTeam embeds the team that owns each user's
	// lifecycle (ADR 059).
	IncludeLifecycleOwnerTeam bool
}

type ListPasskeysInput struct {
	ProjectID string
	UserID    string
	PageToken string
	Limit     int
	// UserVerified indicates the caller already verified the user exists in
	// ProjectID (e.g. via resource_scope_index), so an empty page skips the
	// fallback UserExists check.
	UserVerified bool
}

type GetPasswordInput struct {
	ProjectID    string
	UserID       string
	UserVerified bool
}

// GetPasskeySignInInput names the user whose passkey sign-in is read.
type GetPasskeySignInInput struct {
	ProjectID string
	UserID    string
	// SchemaURL is the user's schema, when the caller has read the user; the
	// user is then not read again.
	SchemaURL string
}

type ListIdentityLinksInput struct {
	ProjectID    string
	UserID       string
	PageToken    string
	Limit        int
	UserVerified bool
}

type ListUserTeamsInput struct {
	ProjectID    string
	UserID       string
	PageToken    string
	Limit        int
	UserVerified bool
}

type GetMyUserInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self domain.Self
}

type DeleteUserInput struct {
	ProjectID string
	UserID    string
}

type ListUsersOutput struct {
	Items         []*domain.User
	NextPageToken string
}

// SearchUsersInput asks for the users of a project a text finds.
type SearchUsersInput struct {
	ProjectID string
	// Query is matched, ignoring case, against the start of each user's
	// identifier and of each part of their display name.
	Query string
	// Limit is the most users returned.
	Limit int
}

// SearchUsersOutput holds the users found, the best match first: a user whose
// value is the whole query comes before the users it only starts.
// SearchUsersInProjectsInput asks for the users of several projects whose
// identifier or a part of whose display name a text starts (ADR 087 §6).
type SearchUsersInProjectsInput struct {
	ProjectIDs []string
	Query      string
	// Limit is the most users returned, from all the projects together.
	Limit int
}

type SearchUsersOutput struct {
	Items []*domain.User
	// More reports that further users match.
	More bool
}

type ListUserTeamsOutput struct {
	Items         []*domain.UserTeam
	NextPageToken string
}

// ---- Interface -------------------------------------------------------------

type UserService interface {
	ApplyActions(ctx context.Context, actions ...UserAction) (err error)
	CreateUser(ctx context.Context, input CreateUserInput) (*domain.User, error)
	DeleteUser(ctx context.Context, input DeleteUserInput) error
	ListUsers(ctx context.Context, input ListUsersInput) (*ListUsersOutput, error)
	// SearchUsers finds users by the start of their identifier or of a part of
	// their display name, from the search index (ADR 058). Like ListUsers it
	// is a management list: the caller's list filter narrows it.
	SearchUsers(ctx context.Context, input SearchUsersInput) (*SearchUsersOutput, error)
	// SearchUsersInProjects is SearchUsers across projects whose list gate
	// allows the caller every user, decided before the call (ctx carries the
	// one-shot skip). Its reads do not grow with the projects: one of their
	// user schemas, one of the search index across all of them, and one list of
	// the users it answers with. Each user carries their best MatchedText.
	SearchUsersInProjects(ctx context.Context, input SearchUsersInProjectsInput) (*SearchUsersOutput, error)
	ListPasskeys(ctx context.Context, input ListPasskeysInput) (passkeys []*domain.UserPasskey, nextPage string, err error)
	ListIdentityLinks(ctx context.Context, input ListIdentityLinksInput) (links []*domain.IDPIdentityLink, nextPage string, err error)
	ListUserTeams(ctx context.Context, input ListUserTeamsInput) (*ListUserTeamsOutput, error)
	GetUserByID(ctx context.Context, input GetUserInput) (*domain.User, error)
	PatchUser(ctx context.Context, input PatchUserInput) (*domain.User, error)
	SetPassword(ctx context.Context, input SetPasswordInput) (err error)
	// GetPasswordSetAt reports when the user's current password was set, or
	// nil when the user has none.
	GetPasswordSetAt(ctx context.Context, input GetPasswordInput) (*time.Time, error)
	// PasswordSignInEnabled reports whether the user's schema turns password
	// sign-in on, in the revision the release carried by ctx pins.
	PasswordSignInEnabled(ctx context.Context, input GetPasswordInput) (bool, error)
	// ChangeMyPassword sets the caller's own password, after checking the one
	// they have now when they have one, and ends the user's other sessions.
	ChangeMyPassword(ctx context.Context, input ChangeMyPasswordInput) error
	// UnlinkMyIdentity removes one provider account from the caller's user,
	// unless it is the only way they can sign in.
	UnlinkMyIdentity(ctx context.Context, input UnlinkMyIdentityInput) error
	// RequireRecentSignIn refuses unless the caller's session signed in
	// recently, which a change to how they sign in needs.
	RequireRecentSignIn(ctx context.Context, input RecentSignInInput) error
	// DeleteMyUser deletes the caller's own account, as DeleteUser does, when
	// their session signed in recently.
	DeleteMyUser(ctx context.Context, input DeleteMyUserInput) error
	GetMyUser(ctx context.Context, input GetMyUserInput) (*domain.User, error)
	GetMyUserSchema(ctx context.Context, input GetMyUserInput) (*domain.JSONSchema, error)
	PatchMyUser(ctx context.Context, input PatchMyUserInput) (*domain.User, error)
	// UnlinkMyIdentity removes one provider account from the caller's user,
	// unless it is the only way they can sign in.
	UnlinkMyIdentity(ctx context.Context, input UnlinkMyIdentityInput) error
	// DeleteMyPasskey removes one of the caller's passkeys, unless it is their
	// only one, and ends their other sessions. It needs a recent sign-in, or an
	// attempt that verifies another of their passkeys.
	DeleteMyPasskey(ctx context.Context, input DeleteMyPasskeyInput) error
	// DeletePasskey removes a passkey of a user on an administrator's request,
	// the last one included, and ends all the user's sessions.
	DeletePasskey(ctx context.Context, input DeletePasskeyInput) error
	// RenameMyPasskey changes the name of one of the caller's own passkeys.
	RenameMyPasskey(ctx context.Context, input RenameMyPasskeyInput) (*domain.UserPasskey, error)
}

// ---- Implementation -------------------------------------------------------------

type userService struct {
	v2Pool      StatementPool
	schemaStore domain.JSONSchemaStore
	hashers     ProjectHasherResolver
	passwords   PasswordGate
	refs        UserRefResolver
	// builtinBases lets a filter on a built-in schema's `$id` match the users
	// stored under any of its bases, the way schemaStore resolves one.
	builtinBases domain.BuiltinSchemaBases
	// tokenProjectID is the project whose people hold personal access
	// tokens (ADR 095 §1). A password set there ends them; empty ends none.
	tokenProjectID string
}

// UserServiceOption configures what NewUserService builds.
type UserServiceOption func(*userService)

// WithPersonalAccessTokenProject names the project whose people hold
// personal access tokens, the platform project (ADR 095 §1): setting a
// password there ends the person's tokens (§3). Without it no password set
// ends any, and none costs the delete: on Spanner that delete has no named
// index on a token's user to hold it to that person's rows.
func WithPersonalAccessTokenProject(projectID string) UserServiceOption {
	return func(s *userService) { s.tokenProjectID = projectID }
}

// NewUserService returns the interface rather than *userService, deliberately
// against "accept interfaces, return structs". The OpenAPI error generator
// reflects the API handler's fields to find which services an operation calls,
// and only an interface-typed field gives it something to key on — a handler
// holding *userService drops this service out of the reflected floor that
// backstops the call-graph walk.
func NewUserService(
	v2Pool StatementPool,
	schemaStore domain.JSONSchemaStore,
	hashers ProjectHasherResolver,
	passwords PasswordGate,
	refs UserRefResolver,
	builtinBases domain.BuiltinSchemaBases,
	opts ...UserServiceOption,
) UserService {
	s := &userService{
		v2Pool:       v2Pool,
		schemaStore:  schemaStore,
		hashers:      hashers,
		passwords:    passwords,
		refs:         refs,
		builtinBases: builtinBases,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *userService) ApplyActions(ctx context.Context, actions ...UserAction) (err error) {
	ctx, end := startSpan(ctx, "UserService.ApplyActions")
	defer end(&err)

	for _, action := range actions {
		// Every password set and passkey removal runs through here, whoever
		// built its action, so this is where it learns whose tokens it ends.
		if ender, ok := action.(interface{ EndPersonalAccessTokensIn(string) }); ok {
			ender.EndPersonalAccessTokensIn(s.tokenProjectID)
		}
		err = action.Prepare(ctx)
		if err != nil {
			return err
		}
	}

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		for _, action := range actions {
			if err := action.Apply(ctx, tx.Statements()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to commit transaction")
	}
	return nil
}

func emitUserCreateFailedBestEffort(ctx context.Context, stmts AllStatements, projectID string, unique *database.UniqueError) {
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeUserCreateFailed,
		Category:   domain.EventCategoryEntity,
		ProjectID:  projectID,
		EntityType: "user",
		Payload:    domain.UserCreateFailedPayload{KeyName: unique.Constraint()},
	}); err != nil {
		slog.WarnContext(ctx, "failed to emit user.create.failed", slog.String("project_id", projectID), slog.Any("error", err))
	}
}

func (s *userService) CreateUser(ctx context.Context, input CreateUserInput) (_ *domain.User, err error) {
	ctx, end := startSpan(ctx, "UserService.CreateUser")
	defer end(&err)

	action := NewCreateUserAction(input, s.schemaStore)
	if err := s.ApplyActions(ctx, action); err != nil {
		unique, ok := errors.AsType[*database.UniqueError](err)
		if !ok {
			return nil, err
		}
		user := action.CreateUser
		emitUserCreateFailedBestEffort(ctx, s.v2Pool.Statements(), user.ProjectID, unique)
		conflictingKeys, lookupErr := listConflictingUniqueAttributes(ctx, s.v2Pool.Statements(),
			user.ProjectID, user.ID, user.Attributes, user.Attributes.UniqueTeamScopes(nil, user.AttributeTeamScope()))
		if lookupErr != nil || len(conflictingKeys) == 0 {
			return nil, err
		}
		return nil, domain.ErrUserAlreadyExists().WithParent(unique).WithDetails(domain.UserAttributesDetails{Keys: conflictingKeys})
	}

	// The insert does not report the row's timestamps or status.
	// TODO(vitorbari): have the insert return the row so create needs no read-back.
	user, err := s.v2Pool.Statements().GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID),
		database.Equal(database.Col(domain.UserFieldID), action.CreateUser.ID),
	), UserQueryOptions{})
	if err != nil {
		return nil, domain.ErrInternal(err).
			WithMessage("The user was created but could not be read back. Fetch it by id rather than retrying the create.").
			WithDetails(domain.CreatedUserDetails{UserID: action.CreateUser.ID})
	}
	// The identity ref is derived decoration and the create has already
	// committed: a resolution failure must not fail the create — the caller
	// would retry and hit the unique constraints — so the response simply
	// carries no ref fields and clients fall back to the id (ADR 058).
	if refs, err := s.refs.ResolveRefsForUsers(ctx, input.ProjectID, []*domain.User{user}); err == nil {
		if ref, ok := refs[user.ID]; ok {
			user.Ref = &ref
		}
	}

	return user, nil
}

// attachUserRefs resolves the derived identity (ADR 058 §3a) onto each
// user's Ref — one batch per page, per §4.
func (s *userService) attachUserRefs(ctx context.Context, projectID string, users ...*domain.User) error {
	refs, err := s.refs.ResolveRefsForUsers(ctx, projectID, users)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to resolve user identities")
	}
	for _, user := range users {
		if ref, ok := refs[user.ID]; ok {
			user.Ref = &ref
		}
	}
	return nil
}

func (s *userService) DeleteUser(ctx context.Context, input DeleteUserInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.DeleteUser")
	defer end(&err)

	action := NewDeleteUserAction(input)
	return s.ApplyActions(ctx, action)
}

// DeleteMyUser implements [UserService]. A known limit: a user whose lifecycle a
// team manages can still delete their own account. This is accepted; an app
// that does not want it leaves the delete section off.
func (s *userService) DeleteMyUser(ctx context.Context, input DeleteMyUserInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.DeleteMyUser")
	defer end(&err)

	projectID, userID := input.Self.ProjectID(), input.Self.UserID()
	return s.ApplyActions(ctx,
		NewRecentSignInUserAction(projectID, userID, input.Self.SessionID()),
		NewDeleteUserAction(DeleteUserInput{ProjectID: projectID, UserID: userID}),
	)
}

func (s *userService) ListUsers(ctx context.Context, input ListUsersInput) (_ *ListUsersOutput, err error) {
	ctx, end := startSpan(ctx, "UserService.ListUsers")
	defer end(&err)

	columnFilters, queryOpts, err := splitUserFilters(input.Filters)
	if err != nil {
		return nil, err
	}
	queryOpts.IncludeTeams = input.IncludeTeams
	queryOpts.IncludeLifecycleOwnerTeam = input.IncludeLifecycleOwnerTeam

	filters := make([]database.Filter[domain.UserField], 0, len(columnFilters)+1)
	filters = append(filters, database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID))
	for _, f := range columnFilters {
		if f.Field == userFieldIdentifier {
			// The storage option holds one search and ADR 031 ANDs filters,
			// so a second term would silently win over the first.
			if queryOpts.Search != nil {
				return nil, domain.ErrRequestInvalid().
					WithDetails(fmt.Sprintf("%s may only be given once", userFieldIdentifier))
			}
			queryOpts.Search, err = userIdentifierSearch(ctx, s.v2Pool.Statements(), input.ProjectID, f)
			if err != nil {
				return nil, err
			}
			continue
		}
		filter, err := userFilter(f, s.builtinBases)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	// Newest-first by default, unlike the ascending default the other list
	// services use: the users list is read as "who signed up recently".
	orderBy, err := listOrderBy(input.Sorting, domain.UserFieldCreatedAt, database.OrderDesc, userField, domain.UserFieldID)
	if err != nil {
		return nil, err
	}
	if queryOpts.Search != nil {
		// A search comes back in the order of the search index. Any other
		// order would have the database collect every match before it could
		// return the first page.
		if input.Sorting != nil {
			return nil, domain.ErrRequestInvalid().
				WithDetails(fmt.Sprintf("sorting cannot be combined with an %s filter, which orders the users by identifier", userFieldIdentifier))
		}
		orderBy = v2user.SearchOrder()
	}

	result, err := s.v2Pool.Statements().ListUsers(ctx, &database.ListOptions[domain.UserField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.UserField]{
			Limit:   uint32(normalizeLimit(input.Limit)),
			Cursor:  []byte(input.PageToken),
			OrderBy: orderBy,
		},
	}, queryOpts)
	if err != nil {
		return nil, mapListError(err, "failed to list users from database")
	}
	if err := s.attachUserRefs(ctx, input.ProjectID, result.Items...); err != nil {
		return nil, err
	}

	return &ListUsersOutput{
		Items:         result.Items,
		NextPageToken: string(result.NextCursor),
	}, nil
}

func (s *userService) SearchUsers(ctx context.Context, input SearchUsersInput) (_ *SearchUsersOutput, err error) {
	ctx, end := startSpan(ctx, "UserService.SearchUsers")
	defer end(&err)

	term, ok := domain.SearchText(input.Query)
	if !ok {
		return &SearchUsersOutput{}, nil
	}
	limit := normalizeLimit(input.Limit)
	keys, perUser, err := designatedSearchKeys(ctx, s.v2Pool.Statements(), input.ProjectID)
	if err != nil {
		return nil, mapListError(err, "failed to list schemas from database")
	}
	search := &UserSearch{ProjectID: input.ProjectID, Prefix: term, Arms: make([]UserSearchArm, 0, len(keys))}
	for _, key := range keys {
		// No schema narrows an arm: an attribute carries search text only
		// when the user's own schema designates it.
		search.Arms = append(search.Arms, UserSearchArm{Key: key})
	}

	// A user is returned once per property they match on, at most perUser
	// times, so this many rows hold limit+1 different users whenever that
	// many match: enough to fill the answer and to know whether more follow.
	rows := (limit + 1) * max(perUser, 1)
	result, err := s.v2Pool.Statements().ListUsers(ctx, &database.ListOptions[domain.UserField]{
		Filter:     database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID),
		Pagination: database.Page[domain.UserField]{Limit: uint32(rows), OrderBy: v2user.SearchOrder()},
	}, UserQueryOptions{Search: search})
	if err != nil {
		return nil, mapListError(err, "failed to search users in database")
	}

	// The rows come best match first, so the first row of a user is their
	// best match.
	found := make([]*domain.User, 0, limit+1)
	seen := make(map[string]struct{}, limit+1)
	for _, user := range result.Items {
		if _, dup := seen[user.ID]; dup {
			continue
		}
		seen[user.ID] = struct{}{}
		found = append(found, user)
		if len(found) > limit {
			break
		}
	}
	out := &SearchUsersOutput{Items: found}
	if len(found) > limit {
		out.Items, out.More = found[:limit], true
	}
	if err := s.attachUserRefs(ctx, input.ProjectID, out.Items...); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *userService) SearchUsersInProjects(ctx context.Context, input SearchUsersInProjectsInput) (_ *SearchUsersOutput, err error) {
	ctx, end := startSpan(ctx, "UserService.SearchUsersInProjects")
	defer end(&err)

	term, ok := domain.SearchText(input.Query)
	if !ok || len(input.ProjectIDs) == 0 {
		return &SearchUsersOutput{}, nil
	}
	limit := normalizeLimit(input.Limit)
	stmts := s.v2Pool.Statements()
	designations, attributeKeys, err := searchDesignations(WithAuthzListUnrestricted(ctx), stmts, input.ProjectIDs)
	if err != nil {
		return nil, mapListError(err, "failed to list schemas from database")
	}
	var ranges []domain.UserSearchRange
	perUser := 1
	for _, projectID := range input.ProjectIDs {
		d := designations[projectID]
		if d == nil {
			continue
		}
		perUser = max(perUser, d.perUser)
		for _, key := range d.searchKeys {
			ranges = append(ranges, domain.UserSearchRange{ProjectID: projectID, Key: key})
		}
	}
	// As in SearchUsers: a user is a row per property they match on, so this
	// many rows a range hold limit+1 different users whenever that many match.
	read, err := stmts.SearchUserIndex(ctx, ranges, term, (limit+1)*perUser)
	if err != nil {
		return nil, mapListError(err, "failed to search users in database")
	}

	type candidate struct{ projectID, userID, text string }
	better := func(a, b string) bool {
		if (a == term) != (b == term) {
			return a == term
		}
		return a < b
	}
	byUser := make(map[[2]string]*candidate)
	more := false
	for _, r := range read {
		more = more || r.Full
		for _, hit := range r.Hits {
			key := [2]string{r.ProjectID, hit.UserID}
			if c, ok := byUser[key]; !ok || better(hit.MatchedText, c.text) {
				byUser[key] = &candidate{projectID: r.ProjectID, userID: hit.UserID, text: hit.MatchedText}
			}
		}
	}
	candidates := make([]*candidate, 0, len(byUser))
	for _, c := range byUser {
		candidates = append(candidates, c)
	}
	slices.SortFunc(candidates, func(a, b *candidate) int {
		switch {
		case better(a.text, b.text):
			return -1
		case better(b.text, a.text):
			return 1
		}
		return cmp.Or(cmp.Compare(a.projectID, b.projectID), cmp.Compare(a.userID, b.userID))
	})
	if len(candidates) > limit {
		candidates, more = candidates[:limit], true
	}
	if len(candidates) == 0 {
		return &SearchUsersOutput{More: more}, nil
	}

	// The users answered with, from every project in one list, with the
	// attributes their names are made of. These are rows the read above
	// already chose, not a list of the project, so no gate applies.
	idsByProject := make(map[string][]database.Filter[domain.UserField])
	var projects []string
	for _, c := range candidates {
		if _, ok := idsByProject[c.projectID]; !ok {
			projects = append(projects, c.projectID)
		}
		idsByProject[c.projectID] = append(idsByProject[c.projectID], database.Equal(database.Col(domain.UserFieldID), c.userID))
	}
	perProject := make([]database.Filter[domain.UserField], 0, len(projects))
	for _, projectID := range projects {
		perProject = append(perProject, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Or(idsByProject[projectID]...),
		))
	}
	listed, err := stmts.ListUsers(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.UserField]{
		Filter: database.Or(perProject...),
		Pagination: database.Page[domain.UserField]{
			Limit: uint32(len(candidates)),
			OrderBy: database.OrderBy[domain.UserField]{
				Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
				Direction: database.OrderAsc,
			},
		},
	}, UserQueryOptions{AttributeKeys: attributeKeys})
	if err != nil {
		return nil, mapListError(err, "failed to read users from database")
	}
	users := make(map[[2]string]*domain.User, len(listed.Items))
	for _, user := range listed.Items {
		users[[2]string{user.ProjectID, user.ID}] = user
	}
	out := &SearchUsersOutput{More: more, Items: make([]*domain.User, 0, len(candidates))}
	for _, c := range candidates {
		user, ok := users[[2]string{c.projectID, c.userID}]
		if !ok {
			// Gone between the two reads.
			continue
		}
		user.MatchedText = c.text
		ref := domain.ResolveUserRef(user, designations[c.projectID].documents[user.SchemaURL])
		user.Ref = &ref
		out.Items = append(out.Items, user)
	}
	return out, nil
}

// projectDesignations is what one project's user schemas designate, for a
// search across projects.
type projectDesignations struct {
	// documents are the project's user schema revisions by URL.
	documents map[string][]byte
	// searchKeys are the properties any revision designates as identifier or
	// display part; perUser the most of them one revision designates.
	searchKeys []domain.AttributeKey
	perUser    int
}

// searchDesignations reads the user schemas of projectIDs in one paged list
// and returns each project's designations, and the attribute keys a user's
// name is made of in any of them.
func searchDesignations(ctx context.Context, stmts AllStatements, projectIDs []string) (map[string]*projectDesignations, []string, error) {
	projectFilters := make([]database.Filter[domain.JSONSchemaField], 0, len(projectIDs))
	for _, projectID := range projectIDs {
		projectFilters = append(projectFilters, database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID))
	}
	list := func(cursor []byte) (*database.ListResult[*domain.JSONSchema], error) {
		return stmts.ListJSONSchemas(ctx, &database.ListOptions[domain.JSONSchemaField]{
			Filter: database.And(
				database.Or(projectFilters...),
				database.Equal(database.Col(domain.JSONSchemaFieldKind), domain.JSONSchemaKindUserSchema.String()),
			),
			Pagination: database.Page[domain.JSONSchemaField]{
				Limit:  refSchemaPageSize,
				Cursor: cursor,
				OrderBy: database.OrderBy[domain.JSONSchemaField]{
					Columns: []database.Column[domain.JSONSchemaField]{
						database.Col(domain.JSONSchemaFieldProjectID),
						database.Col(domain.JSONSchemaFieldURL),
					},
					Direction: database.OrderAsc,
				},
			},
		}, JSONSchemaQueryOptions{})
	}
	first, err := list(nil)
	if err != nil {
		return nil, nil, err
	}
	byProject := make(map[string]*projectDesignations, len(projectIDs))
	var attributeKeys []string
	for schema, err := range first.Iterate(list) {
		if err != nil {
			return nil, nil, err
		}
		d := byProject[schema.ProjectID]
		if d == nil {
			d = &projectDesignations{documents: map[string][]byte{}}
			byProject[schema.ProjectID] = d
		}
		d.documents[schema.URL] = schema.Schema
		var designated []domain.AttributeKey
		if identifier := domain.DesignatedIdentifier(schema.Schema); identifier != "" {
			designated = append(designated, domain.AttributeKey(identifier))
		}
		for _, part := range domain.DesignatedDisplay(schema.Schema) {
			if part != "" {
				designated = append(designated, domain.AttributeKey(part))
			}
		}
		slices.Sort(designated)
		designated = slices.Compact(designated)
		d.perUser = max(d.perUser, len(designated))
		for _, key := range designated {
			if !slices.Contains(d.searchKeys, key) {
				d.searchKeys = append(d.searchKeys, key)
			}
		}
		for _, key := range domain.DesignatedAttributeKeys(schema.Schema) {
			if !slices.Contains(attributeKeys, key) {
				attributeKeys = append(attributeKeys, key)
			}
		}
	}
	for _, d := range byProject {
		slices.Sort(d.searchKeys)
	}
	if len(attributeKeys) == 0 {
		// As in designatingSchemas: empty AttributeKeys hydrates everything.
		attributeKeys = []string{""}
	}
	return byProject, attributeKeys, nil
}

// splitUserFilters separates the predicates that compile to a filter on the
// users row from the one that does not. Team membership lives in another
// table and reaches the query as [UserQueryOptions.MembershipTeamID], which
// the dialects compile to an EXISTS clause — the same shape
// [UserQueryOptions.Attributes] already uses for the EAV match.
func splitUserFilters(filters []Filter) ([]Filter, UserQueryOptions, error) {
	var (
		columns []Filter
		opts    UserQueryOptions
	)
	for _, f := range filters {
		if f.Field != userFieldTeamID {
			columns = append(columns, f)
			continue
		}
		// The storage option holds one team and ADR 031 ANDs filters, so a
		// second value would silently win over the first. Refuse instead.
		if opts.MembershipTeamID != nil {
			return nil, UserQueryOptions{}, domain.ErrRequestInvalid().
				WithDetails(fmt.Sprintf("%s may only be given once", userFieldTeamID))
		}
		if f.Operation != filterOpEquals {
			return nil, UserQueryOptions{}, domain.ErrRequestInvalid().
				WithDetails(fmt.Sprintf("operation %q is not valid for %s", f.Operation, userFieldTeamID))
		}
		teamID, err := stringFilterValue(f)
		if err != nil {
			return nil, UserQueryOptions{}, err
		}
		opts.MembershipTeamID = &teamID
	}
	return columns, opts, nil
}

// userFilter maps an API filter predicate to a storage filter. Operations the
// v2 filter layer cannot express return [domain.ErrNotImplemented];
// invalid field/operation/value combinations return [domain.ErrRequestInvalid].
// [splitUserFilters] has already taken team_id out. A `schema` equality or
// inequality names a built-in schema's `$id` under any of its bases: users are
// stored under the base their project holds the row at, whichever one the
// caller used.
func userFilter(f Filter, builtinBases domain.BuiltinSchemaBases) (database.Filter[domain.UserField], error) {
	switch f.Field {
	case userFieldCreatedAt:
		return createdAtFilter(f.Operation, database.Col(domain.UserFieldCreatedAt), f.Value)
	case userFieldID:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return stringFilter(f.Operation, database.Col(domain.UserFieldID), value)
	case userFieldSchema:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		if f.Operation != filterOpEquals && f.Operation != filterOpNotEquals {
			return stringFilter(f.Operation, database.Col(domain.UserFieldSchemaURL), value)
		}
		var sameSchema database.Filter[domain.UserField] = database.StringEqual(database.Col(domain.UserFieldSchemaURL), value)
		if equivalents := builtinBases.Equivalents(value); len(equivalents) > 1 {
			spellings := make([]database.Filter[domain.UserField], 0, len(equivalents))
			for _, url := range equivalents {
				spellings = append(spellings, database.StringEqual(database.Col(domain.UserFieldSchemaURL), url))
			}
			sameSchema = database.Or(spellings...)
		}
		if f.Operation == filterOpNotEquals {
			return database.Not(sameSchema), nil
		}
		return sameSchema, nil
	case userFieldSchemaObjectType:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		if f.Operation == filterOpNotEquals {
			return database.Not[domain.UserField](database.StringEqual(database.Col(domain.UserFieldSchemaObjectType), value)), nil
		}
		return stringFilter(f.Operation, database.Col(domain.UserFieldSchemaObjectType), value)
	case userFieldStatus:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return userStatusFilter(f.Operation, value)
	case userFieldLifecycleOwnerTeamID:
		// The column is null for self-owned users. `= NULL` matches nothing in
		// SQL, so a null value would quietly return an empty page; reject it
		// instead. Selecting self-owned users needs an is-null filter the
		// storage layer does not have yet.
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return stringFilter(f.Operation, database.Col(domain.UserFieldLifecycleOwnerTeamID), value)
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", f.Field))
	}
}

// identifierSearchTerm reads the term of an identifier filter as the search
// index holds text (see [domain.SearchText]), refusing an operation it has no
// comparison for before any schema is read. An empty term is refused too: as a
// prefix it would select every user with an identifier.
func identifierSearchTerm(f Filter) (string, error) {
	if f.Operation != filterOpStartsWith {
		return "", domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for %s", f.Operation, userFieldIdentifier))
	}
	value, err := stringFilterValue(f)
	if err != nil {
		return "", err
	}
	if utf8.RuneCountInString(value) > domain.SearchTextMaxRunes {
		return "", domain.ErrRequestInvalid().
			WithDetails(fmt.Sprintf("%s filter value may be at most %d characters", userFieldIdentifier, domain.SearchTextMaxRunes))
	}
	term, ok := domain.SearchText(value)
	if !ok {
		return "", domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("%s filter value must not be empty", userFieldIdentifier))
	}
	return term, nil
}

// userIdentifierSearch finds users by the start of the identifier their own
// schema designates, from the search index. Each designated property is one
// arm, counted only for the users on a schema that designates it, as an
// identifier lookup is (ADR 058 §5): the same property may carry search text
// under another schema as a display part, and that is not the user's
// identifier. A user is on one schema, so the arms never share a user. With no
// designation there is no arm and the search finds nobody; the read still
// runs, so the page token and the authz list filter are checked as on any
// other list.
func userIdentifierSearch(ctx context.Context, stmts AllStatements, projectID string, f Filter) (*UserSearch, error) {
	term, err := identifierSearchTerm(f)
	if err != nil {
		return nil, err
	}
	designated, err := designatedIdentifierKeys(ctx, stmts, projectID)
	if err != nil {
		return nil, mapListError(err, "failed to list schemas from database")
	}
	search := &UserSearch{ProjectID: projectID, Prefix: term, Arms: make([]UserSearchArm, 0, len(designated))}
	for _, key := range slices.Sorted(maps.Keys(designated)) {
		search.Arms = append(search.Arms, UserSearchArm{
			Key:   domain.AttributeKey(key),
			Users: database.Or(equalIDFilters(domain.UserFieldSchemaURL, designated[key])...),
		})
	}
	return search, nil
}

// userStatusFilter filters on the user's lifecycle status.
func userStatusFilter(op, status string) (database.Filter[domain.UserField], error) {
	switch op {
	case filterOpEquals:
	case filterOpNotEquals:
		// todo: update when the operation is supported
		return nil, domain.ErrNotImplemented().WithDetails(fmt.Sprintf("operation %q is not supported", op))
	case filterOpContains, filterOpNotContains, filterOpLessThan, filterOpGreaterThan, filterOpLessThanOrEqual, filterOpGreaterThanOrEqual:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for this field", op))
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown operation %q", op))
	}

	switch domain.UserStatus(status) {
	case domain.UserStatusActive, domain.UserStatusSuspended, domain.UserStatusDeactivated, domain.UserStatusPendingPurge:
		return database.Equal(database.Col(domain.UserFieldStatus), status), nil
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown status %q", status))
	}
}

// userField maps an API field name to its [domain.UserField] for sorting.
func userField(field string) (domain.UserField, error) {
	switch field {
	case userFieldCreatedAt:
		return domain.UserFieldCreatedAt, nil
	case userFieldID:
		return domain.UserFieldID, nil
	case userFieldSchema:
		return domain.UserFieldSchemaURL, nil
	case userFieldStatus:
		return domain.UserFieldStatus, nil
	case userFieldLifecycleOwnerTeamID:
		return domain.UserFieldLifecycleOwnerTeamID, nil
	case userFieldTeamID, userFieldSchemaObjectType, userFieldIdentifier:
		// Not a column on the user: the keyset cursor is built from the last
		// row's sort values, and there is no such value on that row.
		return domain.UserFieldUnspecified, domain.ErrRequestInvalid().
			WithDetails(fmt.Sprintf("%s can be filtered but not sorted", field))
	default:
		return domain.UserFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}

func (s *userService) ListPasskeys(ctx context.Context, input ListPasskeysInput) (passkeys []*domain.UserPasskey, nextPage string, err error) {
	ctx, end := startSpan(ctx, "UserService.ListPasskeys")
	defer end(&err)

	dbpasskeys, err := s.v2Pool.Statements().ListUserPasskeys(
		ctx, &database.ListOptions[domain.UserPasskeyField]{
			Filter: database.And(
				database.Equal(database.Col(domain.UserPasskeyFieldProjectID), input.ProjectID),
				database.Equal(database.Col(domain.UserPasskeyFieldUserID), input.UserID),
			),
			Pagination: database.Page[domain.UserPasskeyField]{
				Limit:  uint32(normalizeLimit(input.Limit)),
				Cursor: []byte(input.PageToken),
				OrderBy: database.OrderBy[domain.UserPasskeyField]{
					Columns: []database.Column[domain.UserPasskeyField]{
						database.Col(domain.UserPasskeyFieldCreatedAt),
					},
					Direction: database.OrderDesc,
				},
			},
		},
	)
	if err != nil {
		return nil, "", mapListError(err, "failed to list user passkeys from database")
	}

	if len(dbpasskeys.Items) == 0 && !input.UserVerified {
		if err := s.requireUser(ctx, input.ProjectID, input.UserID); err != nil {
			return nil, "", err
		}
	}

	return dbpasskeys.Items, string(dbpasskeys.NextCursor), nil
}

// ListIdentityLinks pages the user's identity links. The id breaks ties
// between links created in the same instant, so a page boundary never skips or
// repeats one.
func (s *userService) ListIdentityLinks(ctx context.Context, input ListIdentityLinksInput) (links []*domain.IDPIdentityLink, nextPage string, err error) {
	ctx, end := startSpan(ctx, "UserService.ListIdentityLinks")
	defer end(&err)

	result, err := s.v2Pool.Statements().ListNamedIDPIdentityLinks(
		ctx, &database.ListOptions[domain.IDPIdentityLinkField]{
			Filter: database.And(
				database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), input.ProjectID),
				database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), input.UserID),
			),
			Pagination: database.Page[domain.IDPIdentityLinkField]{
				Limit:  uint32(normalizeLimit(input.Limit)),
				Cursor: []byte(input.PageToken),
				OrderBy: database.OrderBy[domain.IDPIdentityLinkField]{
					Columns: []database.Column[domain.IDPIdentityLinkField]{
						database.Col(domain.IDPIdentityLinkFieldCreatedAt),
						database.Col(domain.IDPIdentityLinkFieldID),
					},
					Direction: database.OrderAsc,
				},
			},
		},
	)
	if err != nil {
		return nil, "", mapListError(err, "failed to list user identity links from database")
	}
	if len(result.Items) == 0 && !input.UserVerified {
		if err := s.requireUser(ctx, input.ProjectID, input.UserID); err != nil {
			return nil, "", err
		}
	}
	if err := s.nameIdentityLinks(ctx, input.ProjectID, result.Items); err != nil {
		return nil, "", err
	}

	return result.Items, string(result.NextCursor), nil
}

// nameIdentityLinks sets ConnectionName on each link of page from the
// connection revision the request's release pins, in one read for the page.
// A link whose connection the release does not pin keeps the newest revision's
// name, and a request with no release changes nothing.
func (s *userService) nameIdentityLinks(ctx context.Context, projectID string, page []*domain.IDPIdentityLink) (err error) {
	ctx, end := startSpan(ctx, "UserService.nameIdentityLinks")
	defer end(&err)

	if len(page) == 0 {
		return nil
	}
	pins, err := runtimePins(ctx, domain.ReleasePointerKindIDP)
	if errors.Is(err, domain.ErrReleaseNotDeployed(nil)) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(pins) == 0 {
		return nil
	}
	revisionIDs := make([]string, 0, len(pins))
	for _, pin := range pins {
		revisionIDs = append(revisionIDs, pin.RevisionID)
	}
	pinned, err := s.v2Pool.Statements().ListIDPConnectionRevisionsByID(ctx, projectID, revisionIDs)
	if err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		return domain.ErrInternal(err).WithMessage("failed to read the connections the release pins")
	}
	names := make(map[string]string, len(pinned))
	for _, connection := range pinned {
		document, err := domain.ParseIDPConnectionDocument(connection.Document)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to parse the connection the release pins")
		}
		names[connection.ID] = document.DisplayName
	}
	for _, link := range page {
		if name, ok := names[link.ConnectionID]; ok {
			link.ConnectionName = name
		}
	}
	return nil
}

// ListUserTeams serves the user's team roster one page at a time, each entry
// carrying the team's name. Removed memberships are history and stay out.
//
// The roster is not lifecycle ownership (ADR 024): a user can sit on several
// rosters while owning their own lifecycle, which is reported on the user
// itself.
func (s *userService) ListUserTeams(ctx context.Context, input ListUserTeamsInput) (_ *ListUserTeamsOutput, err error) {
	ctx, end := startSpan(ctx, "UserService.ListUserTeams")
	defer end(&err)

	onRoster := make([]database.Filter[domain.UserTeamField], 0, len(domain.RosterMembershipStatuses))
	for _, status := range domain.RosterMembershipStatuses {
		onRoster = append(onRoster, database.Equal(database.Col(domain.UserTeamFieldStatus), status.String()))
	}

	teams, err := s.v2Pool.Statements().ListUserTeams(ctx, &database.ListOptions[domain.UserTeamField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserTeamFieldProjectID), input.ProjectID),
			database.Equal(database.Col(domain.UserTeamFieldUserID), input.UserID),
			database.Or(onRoster...),
		),
		Pagination: database.Page[domain.UserTeamField]{
			Limit:  uint32(normalizeLimit(input.Limit)),
			Cursor: []byte(input.PageToken),
			OrderBy: database.OrderBy[domain.UserTeamField]{
				Columns: []database.Column[domain.UserTeamField]{
					database.Col(domain.UserTeamFieldTeamName),
					database.Col(domain.UserTeamFieldTeamID),
				},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return nil, mapListError(err, "failed to list user teams from database")
	}

	if len(teams.Items) == 0 {
		if !input.UserVerified {
			if err := s.requireUser(ctx, input.ProjectID, input.UserID); err != nil {
				return nil, err
			}
		}
	} else {
		held, err := s.v2Pool.Statements().ListAuthzAssignments(ctx, input.ProjectID, domain.AuthzPrincipalTypeUser, input.UserID, false)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the user's team roles")
		}
		now := time.Now()
		for _, team := range teams.Items {
			team.Role = heldTeamRole(held, team.TeamID, now)
		}
	}

	return &ListUserTeamsOutput{
		Items:         teams.Items,
		NextPageToken: string(teams.NextCursor),
	}, nil
}

// heldTeamRole is the strongest role held among held on the team teamID
// (admin, then editor, then viewer), or "" when none is held there.
func heldTeamRole(held []*domain.AuthzAssignment, teamID string, now time.Time) string {
	for _, role := range []string{domain.ProjectRoleAdmin, domain.ProjectRoleEditor, domain.ProjectRoleViewer} {
		for _, a := range held {
			if a.HoldsTeamRole(teamID, role, now) {
				return role
			}
		}
	}
	return ""
}

// requireUser answers ErrUserNotFound for a user that does not exist. A list
// keyed on the user calls it on an empty page, where no row proved the user
// exists, to tell an unknown user from one with nothing to list.
func (s *userService) requireUser(ctx context.Context, projectID, userID string) error {
	exists, err := s.v2Pool.Statements().UserExists(ctx, projectID, userID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to get user from database")
	}
	if !exists {
		return domain.ErrUserNotFound()
	}
	return nil
}

func (s *userService) GetUserByID(ctx context.Context, input GetUserInput) (_ *domain.User, err error) {
	ctx, end := startSpan(ctx, "UserService.GetUserByID")
	defer end(&err)

	user, err := s.v2Pool.Statements().GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID),
		database.Equal(database.Col(domain.UserFieldID), input.UserID),
	), UserQueryOptions{MembershipTeamID: input.TeamID})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrUserNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get user from database")
	}
	if err := s.attachUserRefs(ctx, input.ProjectID, user); err != nil {
		return nil, err
	}

	return user, nil
}

// PatchUser is last-write-wins for the caller: Prepare merges against a
// fresh read and the patch statement refuses to write over a row whose
// updated_at moved past that read, so a lost race re-merges against the
// interleaved write instead of clobbering it.
func (s *userService) PatchUser(ctx context.Context, input PatchUserInput) (_ *domain.User, err error) {
	ctx, end := startSpan(ctx, "UserService.PatchUser")
	defer end(&err)

	if input.DryRun {
		return s.dryRunPatchUser(ctx, input)
	}

	const maxPatchAttempts = 3
	for attempt := 1; ; attempt++ {
		action := NewPatchUserAction(input, s.v2Pool, s.schemaStore)
		err := s.ApplyActions(ctx, action)
		if err == nil {
			break
		}
		if action.stale && attempt < maxPatchAttempts {
			continue
		}
		unique, ok := errors.AsType[*database.UniqueError](err)
		if !ok {
			return nil, err
		}
		patch := action.patch
		conflictingKeys, lookupErr := listConflictingUniqueAttributes(ctx, s.v2Pool.Statements(),
			patch.ProjectID, patch.UserID, patch.Attributes, patch.UniqueTeamScopes)
		if lookupErr != nil || len(conflictingKeys) == 0 {
			return nil, err
		}
		return nil, domain.ErrUserAlreadyExists().WithParent(unique).WithDetails(domain.UserAttributesDetails{Keys: conflictingKeys})
	}

	// The patch statement does not report the row's new updated_at, so the
	// response is a read-back, same as create.
	return s.GetUserByID(ctx, GetUserInput{ProjectID: input.ProjectID, UserID: input.UserID})
}

// dryRunPatchUser answers what PatchUser would answer now, and stops where the
// transaction would start: nothing is written and nothing is emitted. A unique
// value is checked by reading who holds it, since only the write itself claims
// it, so the answer cannot promise the value stays free until the real patch.
func (s *userService) dryRunPatchUser(ctx context.Context, input PatchUserInput) (*domain.User, error) {
	action := NewPatchUserAction(input, s.v2Pool, s.schemaStore)
	if err := action.Prepare(ctx); err != nil {
		return nil, err
	}
	patch := action.patch
	taken, err := listConflictingUniqueAttributes(ctx, s.v2Pool.Statements(),
		patch.ProjectID, patch.UserID, patch.Attributes, patch.UniqueTeamScopes)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to look up unique attributes in the database")
	}
	if len(taken) > 0 {
		return nil, domain.ErrUserAlreadyExists().WithDetails(domain.UserAttributesDetails{Keys: taken})
	}

	patched := *action.current
	patched.SchemaURL = patch.SchemaURL
	patched.Attributes = patch.Attributes.Attributes()
	if err := s.attachUserRefs(ctx, input.ProjectID, &patched); err != nil {
		return nil, err
	}
	return &patched, nil
}

func (s *userService) PatchMyUser(ctx context.Context, input PatchMyUserInput) (_ *domain.User, err error) {
	ctx, end := startSpan(ctx, "UserService.PatchMyUser")
	defer end(&err)

	return s.PatchUser(ctx, PatchUserInput{
		ProjectID:        input.Self.ProjectID(),
		UserID:           input.Self.UserID(),
		Attributes:       input.Attributes,
		IdentifierChange: input.IdentifierChange,
	})
}

func (s *userService) SetPassword(ctx context.Context, input SetPasswordInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.SetPassword")
	defer end(&err)

	action := NewSetUserPasswordAction(input, s.hashers, s.passwords)
	// A password set for the person by someone else is how they get back an
	// account they lost: every client connected before ends with it.
	return s.ApplyActions(ctx, action, &endUserGrantsAction{ProjectID: input.ProjectID, UserID: input.UserID})
}

// UnlinkMyIdentity removes a provider account from the caller's user. The
// schema the release pins is read before the transaction: it decides whether a
// password and a passkey count as a way to sign in.
func (s *userService) UnlinkMyIdentity(ctx context.Context, input UnlinkMyIdentityInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.UnlinkMyIdentity")
	defer end(&err)

	user, err := s.ownUser(ctx, input.Self)
	if err != nil {
		return err
	}
	methods, err := pinnedSignInMethods(ctx, s.v2Pool.Statements(), input.Self.ProjectID(), user.SchemaURL)
	if err != nil {
		return err
	}
	return s.ApplyActions(ctx,
		NewUnlinkIdentityUserAction(
			input.Self.ProjectID(),
			input.Self.UserID(),
			input.Self.SessionID(),
			input.LinkID,
			methods,
		),
		&endOtherSessionsAction{ProjectID: input.Self.ProjectID(), UserID: input.Self.UserID(), KeepSessionID: input.Self.SessionID(), TokenReason: domain.AuthTokenRevokedReasonIdentityUnlinked},
	)
}

// DeleteMyPasskey implements [UserService]. The removal and the end of the
// caller's other sessions are one transaction.
func (s *userService) DeleteMyPasskey(ctx context.Context, input DeleteMyPasskeyInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.DeleteMyPasskey")
	defer end(&err)

	projectID, userID := input.Self.ProjectID(), input.Self.UserID()
	return s.ApplyActions(ctx,
		NewDeletePasskeyUserAction(projectID, userID, input.Self.SessionID(), input.PasskeyID, input.AuthAttemptID),
		&endOtherSessionsAction{ProjectID: projectID, UserID: userID, KeepSessionID: input.Self.SessionID(), TokenReason: domain.AuthTokenRevokedReasonPasskeyRemoved},
	)
}

// DeletePasskey implements [UserService]. The removal and the end of all the
// user's sessions are one transaction.
func (s *userService) DeletePasskey(ctx context.Context, input DeletePasskeyInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.DeletePasskey")
	defer end(&err)

	return s.ApplyActions(ctx,
		NewAdminDeletePasskeyUserAction(input.ProjectID, input.UserID, input.PasskeyID),
		&endOtherSessionsAction{ProjectID: input.ProjectID, UserID: input.UserID, TokenReason: domain.AuthTokenRevokedReasonPasskeyRemoved},
	)
}

// RenameMyPasskey renames the caller's passkey by its ID, in the caller's project
// and user. A passkey they do not have answers user.passkey_not_found, as one that
// does not exist does.
//
// @param input carries the caller and the passkey ID and the new name.
// @returns the renamed passkey, read back after the write, or an error when the passkey is not the caller's or the write fails.
func (s *userService) RenameMyPasskey(ctx context.Context, input RenameMyPasskeyInput) (_ *domain.UserPasskey, err error) {
	ctx, end := startSpan(ctx, "UserService.RenameMyPasskey")
	defer end(&err)

	err = s.ApplyActions(ctx, NewRenamePasskeyUserAction(input.Self.ProjectID(), input.Self.UserID(), input.Self.SessionID(), input.PasskeyID, input.Name))
	if err != nil {
		return nil, err
	}
	passkey, err := s.v2Pool.Statements().GetUserPasskey(ctx, database.And(
		database.Equal(database.Col(domain.UserPasskeyFieldProjectID), input.Self.ProjectID()),
		database.Equal(database.Col(domain.UserPasskeyFieldUserID), input.Self.UserID()),
		database.Equal(database.Col(domain.UserPasskeyFieldID), input.PasskeyID),
	))
	if _, removed := errors.AsType[*database.NoRowFoundError](err); removed {
		// A removal committed between the rename and this read.
		return nil, domain.ErrUserPasskeyNotFound()
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the renamed passkey")
	}
	return passkey, nil
}

func (s *userService) ChangeMyPassword(ctx context.Context, input ChangeMyPasswordInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.ChangeMyPassword")
	defer end(&err)

	projectID, userID := input.Self.ProjectID(), input.Self.UserID()
	enabled, err := s.PasswordSignInEnabled(ctx, GetPasswordInput{ProjectID: projectID, UserID: userID})
	if err != nil {
		return err
	}
	if !enabled {
		return domain.ErrUserPasswordDisabled()
	}
	current, err := s.v2Pool.Statements().GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	var verifiedPasswordID string
	if err == nil {
		if err := s.verifyCurrentPassword(ctx, projectID, current, input.CurrentPassword); err != nil {
			if errors.Is(err, domain.ErrUserPasswordInvalid()) {
				return s.recordFailedPasswordCheck(ctx, input.Self, current.ID, err)
			}
			return err
		}
		verifiedPasswordID = current.ID
	} else if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return domain.ErrInternal(err).WithMessage("failed to get user password from database")
	}

	set := NewSetUserPasswordAction(SetPasswordInput{
		ProjectID:   projectID,
		UserID:      userID,
		Password:    input.NewPassword,
		SelfService: true,
		SessionID:   input.Self.SessionID(),
	}, s.hashers, s.passwords)
	set.replaces = &verifiedPasswordID
	set.requireRecentSignIn = verifiedPasswordID == ""
	return s.ApplyActions(ctx,
		set,
		&endOtherSessionsAction{ProjectID: projectID, UserID: userID, KeepSessionID: input.Self.SessionID()},
	)
}

// recordFailedPasswordCheck writes auth.factor.password.failed for a wrong current password, in
// its own statement so it stays on the record when the change is refused. The password is not recorded.
//
// @param ctx the request context.
// @param self the caller whose password was checked.
// @param passwordID the ID of the password row the check ran against.
// @param refusal the error the change answers with.
// @returns refusal, or an internal error when the event cannot be written.
func (s *userService) recordFailedPasswordCheck(ctx context.Context, self domain.Self, passwordID string, refusal error) error {
	sessionID := self.SessionID()
	err := audit.Emit(ctx, s.v2Pool.Statements(), audit.EmitSpec{
		Type:       domain.EventTypeAuthFactorPasswordFailed,
		Category:   domain.EventCategoryAuth,
		ProjectID:  self.ProjectID(),
		EntityType: "user_password",
		EntityID:   passwordID,
		UserID:     self.UserID(),
		SessionID:  &sessionID,
		Payload: domain.AuthFactorPayload{
			UserID:   self.UserID(),
			FactorID: passwordID,
		},
	})
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to record the failed password check")
	}
	return refusal
}

// verifyCurrentPassword checks the password the user has now against the one
// given, with the project's hasher, so a wrong one changes nothing.
//
// @param ctx the request context.
// @param projectID the project the user lives in, which picks the hasher.
// @param current the password the user has now.
// @param password the password the caller gave.
// @returns domain.ErrUserPasswordInvalid when it does not match, or the error of
// the hasher or the verification.
func (s *userService) verifyCurrentPassword(ctx context.Context, projectID string, current *domain.UserPassword, password string) error {
	hasher, err := s.hashers.HasherForProject(ctx, projectID)
	if err != nil {
		return err
	}
	verifyCtx, endVerify := startSpan(ctx, "password.Verify")
	_, verifyErr := current.Verify(verifyCtx, password, hasher)
	if errors.Is(verifyErr, crypto.ErrRehashFailed) {
		verifyErr = nil // the password matched; the new one replaces it anyway
	}
	endVerify(&verifyErr)
	return verifyErr
}

// UnlinkMyIdentity removes a provider account from the caller's user. The
// schema the release pins is read before the transaction: it decides whether a
// password and a passkey count as a way to sign in.
func (s *userService) UnlinkMyIdentity(ctx context.Context, input UnlinkMyIdentityInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.UnlinkMyIdentity")
	defer end(&err)

	user, err := s.ownUser(ctx, input.Self)
	if err != nil {
		return err
	}
	methods, err := pinnedSignInMethods(ctx, s.v2Pool.Statements(), input.Self.ProjectID(), user.SchemaURL)
	if err != nil {
		return err
	}
	return s.ApplyActions(ctx, NewUnlinkIdentityUserAction(
		input.Self.ProjectID(),
		input.Self.UserID(),
		input.Self.SessionID(),
		input.LinkID,
		methods,
	))
}

// RequireRecentSignIn implements [UserService].
func (s *userService) RequireRecentSignIn(ctx context.Context, input RecentSignInInput) (err error) {
	ctx, end := startSpan(ctx, "UserService.RequireRecentSignIn")
	defer end(&err)

	return requireRecentSignIn(ctx, s.v2Pool.Statements(), input.Self.ProjectID(), input.Self.UserID(), input.Self.SessionID())
}

// DeleteMyPasskey implements [UserService]. The schema is read before the
// transaction, as UnlinkMyIdentity reads it.

func (s *userService) GetPasswordSetAt(ctx context.Context, input GetPasswordInput) (_ *time.Time, err error) {
	ctx, end := startSpan(ctx, "UserService.GetPasswordSetAt")
	defer end(&err)

	password, err := s.v2Pool.Statements().GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), input.ProjectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), input.UserID),
	))
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		if input.UserVerified {
			return nil, nil
		}
		// No password is an answer only for a user that exists.
		return nil, s.requireUser(ctx, input.ProjectID, input.UserID)
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to get user password from database")
	}
	return &password.CreatedAt, nil
}

// PasswordSignInEnabled implements [UserService]. A request with no release,
// a user with no schema, or a release that pins no revision of the schema
// turns nothing off, so the answer is true.
func (s *userService) PasswordSignInEnabled(ctx context.Context, input GetPasswordInput) (_ bool, err error) {
	ctx, end := startSpan(ctx, "UserService.PasswordSignInEnabled")
	defer end(&err)

	pins, err := runtimePins(ctx, domain.ReleasePointerKindSchema)
	if errors.Is(err, domain.ErrReleaseNotDeployed(nil)) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if len(pins) == 0 {
		return true, nil
	}
	stmts := s.v2Pool.Statements()
	user, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID),
		database.Equal(database.Col(domain.UserFieldID), input.UserID),
	), UserQueryOptions{})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return false, domain.ErrUserNotFound()
		}
		return false, domain.ErrInternal(err).WithMessage("failed to get user from database")
	}
	if user.SchemaURL == "" {
		return true, nil
	}
	document, _, err := pinnedUserSchema(ctx, stmts, pins, input.ProjectID, user.SchemaURL)
	if err != nil {
		return false, err
	}
	// A schema that declares no objectType, and a release that pins none of it,
	// both leave the document nil and turn nothing off.
	if document == nil {
		return true, nil
	}
	authMethods, err := domain.NewSchemaReader(document).AuthMethods()
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to read user schema auth methods")
	}
	return authMethods.IsEnabled("password"), nil
}

func (s *userService) GetMyUser(ctx context.Context, input GetMyUserInput) (_ *domain.User, err error) {
	ctx, end := startSpan(ctx, "UserService.GetMyUser")
	defer end(&err)

	user, err := s.ownUser(ctx, input.Self)
	if err != nil {
		return nil, err
	}
	if err := s.attachUserRefs(ctx, input.Self.ProjectID(), user); err != nil {
		return nil, err
	}
	return user, nil
}

// GetMyUserSchema returns the schema the caller's own record is validated
// against — the one PatchMyUser validates against.
func (s *userService) GetMyUserSchema(ctx context.Context, input GetMyUserInput) (_ *domain.JSONSchema, err error) {
	ctx, end := startSpan(ctx, "UserService.GetMyUserSchema")
	defer end(&err)

	user, err := s.ownUser(ctx, input.Self)
	if err != nil {
		return nil, err
	}
	schema, err := s.v2Pool.Statements().GetJSONSchemaByID(ctx, input.Self.ProjectID(), user.SchemaURL)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to get the user's schema from database")
	}
	return schema, nil
}

// ownUser reads the caller's own record.
func (s *userService) ownUser(ctx context.Context, self domain.Self) (*domain.User, error) {
	user, err := s.v2Pool.Statements().GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), self.ProjectID()),
		database.Equal(database.Col(domain.UserFieldID), self.UserID()),
	), UserQueryOptions{})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrUserNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get user from database")
	}
	return user, nil
}

// ---- Create User ACTION -------------------------------------------------------------

type CreateUserAction struct {
	CreateUserInput

	schemaStore domain.JSONSchemaStore

	CreateUser *domain.CreateUser
	// schemaJSON is the user schema document used at create time for x-audit value filtering.
	schemaJSON []byte
}

func NewCreateUserAction(input CreateUserInput, schemaStore domain.JSONSchemaStore) *CreateUserAction {
	return &CreateUserAction{
		CreateUserInput: input,
		schemaStore:     schemaStore,
	}
}

func (o *CreateUserAction) Prepare(ctx context.Context) error {
	// Ahead of the lookup, which would otherwise report an empty schema as one
	// the project does not have.
	if o.SchemaURL == "" {
		return domain.ErrUserInvalid().
			WithMessage("No schema provided. A user must name the schema its attributes are validated against.")
	}

	schemaEntity, err := o.schemaStore.GetJSONSchemaByID(ctx, o.ProjectID, o.SchemaURL)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrUserInvalid().
				WithMessage("schema is not known to the system. First create a schema, then create users.").
				WithDetails(domain.UserSchemaUnknownDetails{Schema: o.SchemaURL})
		}
		return domain.ErrInternal(err).WithMessage("failed to get schema from database")
	}

	o.schemaJSON = schemaEntity.Schema
	o.CreateUser, err = domain.NewCreateUser(domain.CreateUserParams{
		ProjectID:            o.ProjectID,
		TeamID:               o.TeamID,
		LifecycleOwnerTeamID: o.LifecycleOwnerTeamID,
		ID:                   o.ID,
		// The row that was found, which can sit under another built-in base
		// than the one the caller named (domain.BuiltinSchemaBases).
		SchemaURL:  schemaEntity.URL,
		Schema:     schemaEntity.Schema,
		Attributes: o.Attributes,
	})
	if err != nil {
		return err
	}

	return nil
}

func (o *CreateUserAction) Apply(ctx context.Context, stmts AllStatements) error {
	// A deactivated team has already deactivated the users it owned and
	// removed its members (ADR 024), so it takes on no new one. The lock keeps
	// the team active until this user is committed: a deactivation that
	// overlaps either waits and then reaches this user too, or is waited for
	// and refuses the create. The owning team is always the membership team
	// ([domain.NewCreateUser]), so one lock covers both.
	ownerTeamID := ""
	if owner := o.CreateUser.LifecycleOwnerTeamID; owner != nil {
		ownerTeamID = *owner
	}
	if team := o.CreateUser.InitialMembershipTeamID; team != nil && *team != "" {
		if err := stmts.LockActiveTeam(ctx, o.CreateUser.ProjectID, *team); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
				return err
			}
			if ownerTeamID != "" {
				return domain.ErrUserInvalid().
					WithMessage("lifecycle_owner_team_id names no active team of this project. Use the id of an active team of the project the user is created in.")
			}
			return domain.ErrUserInvalid().
				WithMessage("team_id names no active team of this project. Use the id of an active team of the project the user is created in.")
		}
	}
	if err := applyCreateUser(ctx, stmts, o.CreateUser); err != nil {
		return err
	}
	attrKeys, attrValues := audit.UserAttributeAuditFields(o.Attributes, o.schemaJSON)
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeUserCreated,
		Category:   domain.EventCategoryEntity,
		ProjectID:  o.CreateUser.ProjectID,
		EntityType: "user",
		EntityID:   o.CreateUser.ID,
		UserID:     o.CreateUser.ID,
		Payload: domain.UserCreatedPayload{
			SchemaID:             o.CreateUser.SchemaURL,
			AttributeKeys:        attrKeys,
			Attributes:           attrValues,
			LifecycleOwnerTeamID: ownerTeamID,
		},
	}); err != nil {
		return err
	}
	// The create inserted the user's membership of the team it names, which
	// is recorded as adding them to it would be.
	if team := o.CreateUser.InitialMembershipTeamID; team != nil && *team != "" {
		return emitMembershipUpdated(ctx, stmts, o.CreateUser.ProjectID, *team, o.CreateUser.ID, domain.MembershipStatusActive)
	}
	return nil
}

func applyCreateUser(ctx context.Context, stmts UserStatements, user *domain.CreateUser) error {
	err := stmts.CreateUser(ctx, user)
	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return domain.ErrUserAlreadyExists().WithParent(err)
		}
		return domain.ErrInternal(err).WithMessage("failed to create user in the database")
	}
	return nil
}

// listConflictingUniqueAttributes names the unique attributes of attrs whose
// value a user other than userID holds, claimed under the team scope scopes
// gives each. It runs after the write that lost on a unique value rolled back,
// so it reads outside that transaction. A failed lookup is logged and
// returned.
func listConflictingUniqueAttributes(ctx context.Context, stmts UserStatements, projectID, userID string, attrs domain.CreateAttributes, scopes []string) ([]domain.AttributeKey, error) {
	var claims []UniqueAttributeClaim
	for i, attr := range attrs {
		if attr.UniqueScope == domain.AttributeUniquenessUnspecified {
			continue
		}
		claims = append(claims, UniqueAttributeClaim{TeamID: scopes[i], Key: attr.Key, ValueHash: attr.ValueHash})
	}
	if len(claims) == 0 {
		return nil, nil
	}
	keys, err := stmts.GetTakenUniqueAttributeKeys(ctx, projectID, userID, claims)
	if err != nil {
		getLoggingContext(ctx, "user").WarnContext(ctx, "looking up the taken unique attributes failed",
			slog.String("project_id", projectID),
			slog.Any("error", err),
		)
		return nil, err
	}
	slices.Sort(keys)
	return keys, nil
}

// ---- Patch User ACTION -------------------------------------------------------------

type PatchUserAction struct {
	PatchUserInput

	pool        StatementPool
	schemaStore domain.JSONSchemaStore

	// schemaJSON is the target schema document, kept from Prepare so Apply can
	// filter emitted attribute values to x-audit fields (same rule as create).
	schemaJSON []byte
	// current is the user as Prepare read them, for a dry run's answer.
	current *domain.User

	patch *domain.PatchUser
	// stale reports that Apply found the row moved past the updated_at the
	// merge was computed against (or the user disappeared mid-flight). The
	// service retries the whole action from a fresh read.
	stale bool
}

func NewPatchUserAction(input PatchUserInput, pool StatementPool, schemaStore domain.JSONSchemaStore) *PatchUserAction {
	return &PatchUserAction{
		PatchUserInput: input,
		pool:           pool,
		schemaStore:    schemaStore,
	}
}

func (o *PatchUserAction) Prepare(ctx context.Context) error {
	// The spec already rejects an empty body at decode; this guards callers
	// that reach the service without going through HTTP.
	if o.SchemaURL == nil && len(o.Attributes) == 0 {
		return domain.ErrUserInvalid().
			WithMessage("Empty patch. Provide attributes to merge and/or a schema to move to.")
	}

	// Read outside the write transaction: the merge is computed against this
	// state and the patch statement's updated_at guard is what keeps the
	// write honest, so the transaction itself stays a pure write.
	user, err := o.pool.Statements().GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), o.ProjectID),
		database.Equal(database.Col(domain.UserFieldID), o.UserID),
	), UserQueryOptions{})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrUserNotFound()
		}
		return domain.ErrInternal(err).WithMessage("failed to get user from database")
	}

	// Read outside the transaction like the user itself: unique claim changes
	// always move the user's updated_at, so the patch statement's guard
	// catches interleaved changes and the retry re-reads both.
	storedScopes, err := o.pool.Statements().GetUserUniqueAttributeScopes(ctx, o.ProjectID, o.UserID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to get unique attribute scopes from database")
	}

	targetSchemaURL := gu.Value(o.SchemaURL)
	if targetSchemaURL == "" {
		targetSchemaURL = user.SchemaURL
	}

	targetSchema, err := o.schemaStore.GetJSONSchemaByID(ctx, o.ProjectID, targetSchemaURL)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrUserInvalid().
				WithMessage("schema is not known to the system. First create a schema, then move users to it.").
				WithDetails(domain.UserSchemaUnknownDetails{Schema: targetSchemaURL})
		}
		return domain.ErrInternal(err).WithMessage("failed to get schema from database")
	}

	// Compare rows, not spellings: the store resolves a built-in schema named
	// under another base to the row the user may already be stored under.
	currentSchema := targetSchema
	if targetSchema.URL != user.SchemaURL {
		currentSchema, err = o.schemaStore.GetJSONSchemaByID(ctx, o.ProjectID, user.SchemaURL)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to get the user's current schema from database")
		}
		if err := domain.CheckUserSchemaMigration(currentSchema, targetSchema); err != nil {
			return err
		}
	}

	o.schemaJSON = targetSchema.Schema
	o.current = user
	o.patch, err = domain.NewPatchUser(domain.PatchUserParams{
		Current:                user,
		SchemaURL:              targetSchema.URL,
		Schema:                 targetSchema.Schema,
		AttributesPatch:        o.Attributes,
		StoredUniqueTeamScopes: storedScopes,
	})
	if err != nil {
		return err
	}
	if o.IdentifierChange != nil &&
		domain.IdentifierChanged(currentSchema.Schema, targetSchema.Schema, user.Attributes, o.patch.Attributes.Attributes()) {
		return o.IdentifierChange(ctx)
	}
	return nil
}

func (o *PatchUserAction) Apply(ctx context.Context, stmts AllStatements) error {
	err := stmts.PatchUser(ctx, o.patch)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			// Either a concurrent write moved the row past the guard, or the
			// user vanished mid-flight. Surface a conflict, not a 404: the
			// retry's fresh read is what answers 404 when the user is really
			// gone.
			o.stale = true
			return domain.ErrUserConflict()
		}
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return domain.ErrUserAlreadyExists().WithParent(err)
		}
		return domain.ErrInternal(err).WithMessage("failed to patch user in the database")
	}
	attrKeys, attrValues := audit.UserAttributeAuditFields(o.Attributes, o.schemaJSON)
	var movedTo string
	if o.patch.SchemaURL != o.current.SchemaURL {
		movedTo = o.patch.SchemaURL
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeUserUpdated,
		Category:   domain.EventCategoryEntity,
		ProjectID:  o.ProjectID,
		EntityType: "user",
		EntityID:   o.UserID,
		UserID:     o.UserID,
		Payload: domain.UserUpdatedPayload{
			SchemaID:      movedTo,
			AttributeKeys: attrKeys,
			Attributes:    attrValues,
		},
	})
}

// ---- Set Password ACTION -------------------------------------------------------------

type SetPasswordUserAction struct {
	SetPasswordInput

	hashers ProjectHasherResolver
	gate    PasswordGate

	hash  domain.Hashed
	check PasswordCheck
	// replaces is the ID of the password this write must replace, empty when
	// the user must still have none; nil replaces whatever there is.
	replaces *string
	// requireRecentSignIn is set for a self-service first password: the
	// session that asks must have signed in recently, checked in the write's
	// transaction after the user's sign-in methods are locked.
	requireRecentSignIn bool
	// tokenProjectID is the project whose people hold personal access
	// tokens; [userService.ApplyActions] sets it.
	tokenProjectID string
}

// EndPersonalAccessTokensIn names the project whose people hold personal
// access tokens: a password set for a user of that project, other than their
// creation, ends their tokens in its transaction (ADR 095 §3).
func (o *SetPasswordUserAction) EndPersonalAccessTokensIn(projectID string) {
	o.tokenProjectID = projectID
}

func NewSetUserPasswordAction(input SetPasswordInput, hashers ProjectHasherResolver, gate PasswordGate) *SetPasswordUserAction {
	return &SetPasswordUserAction{
		SetPasswordInput: input,
		hashers:          hashers,
		gate:             gate,
	}
}

// Prepare hashes outside the transaction, which is also where the project's
// hashing method is resolved: the policy is read for the password in front of
// it rather than for a hasher wired in at startup, so an admin's change takes
// effect on the next password rather than the next restart.
//
// The password policy is checked first, before the hash: a rejected password
// costs neither an argon2 hash nor a transaction.
func (o *SetPasswordUserAction) Prepare(ctx context.Context) (err error) {
	if o.gate == nil {
		return domain.ErrInternal(errors.New("set password: no password gate")).WithMessage("failed to set password")
	}
	o.check, err = o.gate.CheckPassword(ctx, o.SetPasswordInput)
	if err != nil {
		return err
	}
	hasher, err := o.hashers.HasherForProject(ctx, o.ProjectID)
	if err != nil {
		return err
	}
	hashCtx, end := startSpan(ctx, "password.Hash")
	o.hash, err = domain.HashPassword(hashCtx, o.Password, hasher)
	end(&err)
	return err
}

func (o *SetPasswordUserAction) Apply(ctx context.Context, stmts AllStatements) error {
	if o.requireRecentSignIn {
		if err := stmts.LockUserSignInMethods(ctx, o.ProjectID, o.UserID); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to set password")
		}
		if err := requireRecentSignIn(ctx, stmts, o.ProjectID, o.UserID, o.SessionID); err != nil {
			return err
		}
	}
	pw := &domain.SetUserPassword{
		ProjectID:   o.ProjectID,
		UserID:      o.UserID,
		EncodedHash: o.hash,
	}
	err := stmts.SetUserPassword(ctx, pw)
	if err != nil {
		if _, ok := errors.AsType[*database.ForeignKeyError](err); ok {
			return domain.ErrUserNotFound()
		}
		return domain.ErrInternal(err).WithMessage("failed to set password")
	}
	if err := o.checkReplacedPassword(ctx, stmts); err != nil {
		return err
	}
	// A new password is what a person, or an administrator for them, sets
	// when they fear someone else got in. A personal access token created in
	// the meantime must not outlive that (ADR 095 §3). A user being created
	// holds none, and neither does anyone outside the project whose people
	// hold them.
	if !o.NewUser && o.tokenProjectID != "" && o.ProjectID == o.tokenProjectID {
		if err := endPersonalAccessTokens(ctx, stmts, o.ProjectID, o.UserID, domain.AuthTokenRevokedReasonPasswordSet, time.Now().UTC()); err != nil {
			return err
		}
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthFactorPasswordSet,
		Category:   domain.EventCategoryAuth,
		ProjectID:  o.ProjectID,
		EntityType: "user_password",
		EntityID:   pw.ID,
		UserID:     o.UserID,
		SessionID:  optionalString(o.SessionID),
		Payload: domain.AuthFactorPayload{
			UserID:   o.UserID,
			FactorID: pw.ID,
		},
	})
}

// checkReplacedPassword rejects the write when the history check or the
// verification of the current password ran against a password that is no
// longer the one this write replaces. Both ran outside this transaction, so a
// change that committed in between could have set the candidate itself, or an
// administrator's reset would be overwritten. Read after the write, the newest kept password is the one it
// replaced, and no other change can slip in before the commit: Postgres holds
// the user's lock SetUserPassword took, SQLite the write lock BEGIN IMMEDIATE
// took, and Spanner aborts and replays the transaction when a change commits
// against what it read.
func (o *SetPasswordUserAction) checkReplacedPassword(ctx context.Context, stmts AllStatements) error {
	if !o.check.HistoryChecked && o.replaces == nil {
		return nil
	}
	kept, err := stmts.GetUserPasswordHistory(ctx, o.ProjectID, o.UserID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to set password")
	}
	var replaced string
	if len(kept) > 0 {
		replaced = kept[0].ID
	}
	if o.check.HistoryChecked && replaced != o.check.CurrentPasswordID {
		return domain.ErrUserConflict()
	}
	if o.replaces != nil && replaced != *o.replaces {
		return domain.ErrUserConflict()
	}
	return nil
}

// UserStatementsLookup adapts [UserStatements] to [UserLookup] for AuthAttemptService.
type UserStatementsLookup struct {
	Pool StatementPool
}

// GetByAttributes resolves a login identifier, so it matches only uniquely
// registered values: an equal value in a non-unique property of another user
// must not make the lookup ambiguous and reject the sign-in. It matches only
// users of the given schema URLs, so a user of another schema can neither
// match nor collide (ADR 058 §5).
func (l UserStatementsLookup) GetByAttributes(ctx context.Context, projectID string, schemaURLs []string, attrs []domain.Attribute) (*domain.User, error) {
	return l.Pool.Statements().GetUser(ctx,
		database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Or(equalIDFilters(domain.UserFieldSchemaURL, schemaURLs)...),
		),
		UserQueryOptions{Attributes: attrs, UniqueAttributesOnly: true},
	)
}
