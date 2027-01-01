package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
	"github.com/zitadel/nextgen/internal/maputil"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The sign-in with an identity provider. The person leaves with redirect. The
// provider's callback ([SSOCallback]) parks what it said on the attempt,
// and the first call after they are back settles it: they are signed in, get an
// account, are asked for what the provider did not say, or are sent to an
// account that exists.

// addProviders offers the providers keep accepts, all of them without one. One
// the release does not pin, or that is gone, is left out.
func (s *signInService) addProviders(ctx context.Context, actions *actionList, projectID string, slugs []string, keep func(domain.SignInProvider) bool) error {
	if len(slugs) == 0 {
		return nil
	}
	pins, err := runtimePins(ctx, domain.ReleasePointerKindIDP)
	if err != nil {
		return err
	}
	for _, slug := range slugs {
		pin, ok := pins[slug]
		if !ok {
			continue
		}
		connection, err := s.connections.GetRevision(ctx, projectID, pin.RevisionID)
		if errors.Is(err, domain.ErrIDPConnectionNotFound()) {
			continue
		}
		if err != nil {
			return err
		}
		provider, err := signInProvider(connection)
		if err != nil {
			return err
		}
		if (keep == nil || keep(provider)) && actions.wants(domain.SignInActionRedirect) {
			actions.add(SignInAction{Type: domain.SignInActionRedirect, Connection: &provider})
		}
	}
	return nil
}

// redirect sends the person to a provider the project offers.
func (s *signInService) redirect(ctx context.Context, in SignInRedirect, attempt *domain.AuthAttempt, schemas []signInSchema) (*SignInResult, error) {
	offered := &actionList{can: []domain.SignInActionType{domain.SignInActionRedirect}}
	if slices.Contains(enabledMethods(schemas).providers, in.Connection) {
		if err := s.addProviders(ctx, offered, attempt.ProjectID, []string{in.Connection}, nil); err != nil {
			return nil, err
		}
	}
	if len(offered.actions) == 0 {
		return nil, domain.ErrSignInMethodNotAllowed()
	}
	started, err := s.redirects.Issue(ctx, IssueSSORedirectInput{
		ProjectID:    attempt.ProjectID,
		AttemptID:    attempt.ID,
		ProviderSlug: in.Connection,
		RedirectURI:  in.RedirectURI,
		ReturnTarget: in.ReturnTo,
		// Somebody who is asked for a proof again gives it there. Without
		// this, a provider may send them back from an older session.
		Reauthenticate: personProven(attempt),
	})
	if err != nil {
		return nil, err
	}
	offered.actions[0].URL, offered.actions[0].BindingNonce = started.RedirectURL, started.BindingNonce
	return offered.result(attempt)
}

// providerAnswer is what a provider said, parked on the attempt.
type providerAnswer struct {
	domain.SSOCallbackResult
	checkID    string
	connection *domain.IDPConnection
	// creates is false for a connection that only signs in people who have an
	// account.
	creates bool
}

// collision is the parked marker of an account a provider named, while the
// attempt is still about that account.
func collision(attempt *domain.AuthAttempt) *domain.SSOCallbackResult {
	check, ok := attempt.SSOCallback()
	if !ok || check.Result == nil || check.Result.CollisionUserID == "" || check.Result.CollisionUserID != attempt.ResolvedUserID() {
		return nil
	}
	return check.Result
}

// settleProvider takes the sign-in further with what a provider answered since
// the last call, or with what the person entered for it, and answers where the
// sign-in stands. An answer that leads nowhere is an error once: it is gone
// before the error is returned, so the next call lists the actions again.
func (s *signInService) settleProvider(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, schemas []signInSchema) (*SignInResult, error) {
	if err := attempt.PrepareChallenge(domain.AuthCheckTypeSSOCallback); err != nil {
		return nil, err
	}
	check, ok := attempt.SSOCallback()
	if !ok || check.Result == nil || check.Result.CollisionUserID != "" {
		if in.Attributes != nil {
			return nil, domain.ErrAuthAttemptInvalidState()
		}
		return s.advance(ctx, in.SignInPage, attempt, schemas)
	}
	result, err := s.settleAnswer(ctx, in, attempt, schemas, check)
	if leadsNowhere(err) {
		invalidateRequestAttemptCache(ctx)
		dropErr := s.db.Statements().DeleteSSOCallback(ctx, attempt.ProjectID, attempt.ID, check.ID)
		if dropErr != nil && !errors.Is(dropErr, domain.ErrSSOStateInvalid()) {
			return nil, domain.ErrInternal(dropErr).WithMessage("failed to drop the answer of the provider")
		}
	}
	return result, err
}

// leadsNowhere tells a provider's answer that nobody can sign in with from a
// call that went wrong and can be repeated.
func leadsNowhere(err error) bool {
	return errors.Is(err, domain.ErrSignInProviderCancelled()) ||
		errors.Is(err, domain.ErrSignInProviderFailed(nil)) ||
		errors.Is(err, domain.ErrSignInProviderDataRejected()) ||
		errors.Is(err, domain.ErrSignInProviderAccountMismatch()) ||
		errors.Is(err, domain.ErrSignInNoAccount(nil)) ||
		errors.Is(err, domain.ErrSignInRefused(nil))
}

func (s *signInService) settleAnswer(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, schemas []signInSchema, check *domain.SSOCallbackCheck) (*SignInResult, error) {
	switch check.Result.Failure {
	case "":
	case domain.SSOCallbackCancelled:
		return nil, domain.ErrSignInProviderCancelled()
	default:
		// The callback logged the cause.
		return nil, domain.ErrSignInProviderFailed(nil)
	}

	answer := providerAnswer{SSOCallbackResult: *check.Result, checkID: check.ID}
	var err error
	answer.connection, err = s.connections.GetRevision(ctx, attempt.ProjectID, answer.ConnectionRevisionID)
	if errors.Is(err, domain.ErrIDPConnectionNotFound()) {
		return nil, domain.ErrSignInProviderFailed(err)
	}
	if err != nil {
		return nil, err
	}
	parsed, err := idp.ParseConnection(answer.connection.RevisionID, answer.connection.Document)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the connection of the provider")
	}
	answer.creates = !parsed.CreationDisabled

	link, err := s.linkOf(ctx, attempt.ProjectID, answer)
	if err != nil {
		return nil, err
	}
	if personProven(attempt) && (link == nil || link.UserID != attempt.ResolvedUserID()) {
		return nil, domain.ErrSignInProviderAccountMismatch()
	}
	if link == nil {
		return s.settleStranger(ctx, in, attempt, schemas, answer)
	}
	return s.settleLinked(ctx, in, attempt, schemas, answer, link)
}

// linkOf returns whose provider account this is, nil when it is nobody's.
func (s *signInService) linkOf(ctx context.Context, projectID string, answer providerAnswer) (*domain.IDPIdentityLink, error) {
	link, err := s.db.Statements().GetIDPIdentityLink(ctx, database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldConnectionID), answer.connection.ID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSubject), answer.Subject),
	))
	if isNoRowFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to look up whose provider account this is")
	}
	return link, nil
}

// settleLinked signs in the person the provider account belongs to.
func (s *signInService) settleLinked(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, schemas []signInSchema, answer providerAnswer, link *domain.IDPIdentityLink) (*SignInResult, error) {
	err := s.bind(ctx, &bindProviderAction{attempt: attempt, checkID: answer.checkID, userID: link.UserID, link: link, authTime: answer.AuthTime})
	return s.advanceBound(ctx, in.SignInPage, attempt, schemas, err)
}

// settleStranger settles a provider account that is linked to nobody here: the
// person proves an account that has their data already, or gets a new one.
func (s *signInService) settleStranger(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, schemas []signInSchema, answer providerAnswer) (*SignInResult, error) {
	candidates := slices.DeleteFunc(slices.Clone(schemas), func(schema signInSchema) bool {
		return !slices.Contains(schema.providers, answer.connection.Slug) || (attempt.SignIn.Schema != "" && schema.name != attempt.SignIn.Schema)
	})
	origin, err := url.Parse(in.Origin)
	if err != nil {
		return nil, domain.ErrOriginInvalid().WithParent(err)
	}
	var fields []domain.SignInField
	attributes := map[string]any{}
	if in.Attributes != nil {
		if len(candidates) != 1 {
			return nil, domain.ErrAuthAttemptInvalidState()
		}
		claims := domain.NewProviderClaims(candidates[0].document, answer.SSOCallbackResult)
		if fields, err = domain.SignUpFields(candidates[0].document); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the sign-up fields of the user schema")
		}
		var changed string
		if attributes, changed, err = claims.Merge(in.Attributes, fields); err != nil {
			return nil, domain.ErrSignInProviderDataRejected().WithParent(err)
		}
		if changed != "" {
			return nil, domain.ErrRequestInvalid().
				WithMessage(fmt.Sprintf("the provider verified %q, so it cannot be changed", changed)).
				WithDetails(domain.RequestInvalidFieldDetails{Field: changed})
		}
	}
	// The values are looked up before the account is created, and once more when
	// one of them was taken in between: by somebody else, or by the same person
	// in another tab.
	for retried := false; ; retried = true {
		result, found, err := s.settleOwner(ctx, in, attempt, schemas, candidates, answer, attributes)
		if found || err != nil {
			return result, err
		}
		if !answer.creates || len(candidates) != 1 {
			return nil, domain.ErrSignInNoAccount(nil)
		}
		if _, err := s.signUps.OpenChallenge(ctx, attempt.ProjectID); errors.Is(err, domain.ErrSignUpClosed()) {
			return nil, domain.ErrSignInNoAccount(err)
		} else if err != nil {
			return nil, err
		}
		if err := s.checkSignUpFinishes(ctx, *origin, attempt); err != nil {
			return nil, err
		}
		schema := candidates[0]
		claims := domain.NewProviderClaims(schema.document, answer.SSOCallbackResult)
		if in.Attributes == nil {
			if claims.Rejected() {
				return nil, domain.ErrSignInProviderDataRejected()
			}
			if !claims.Complete() {
				return collect(attempt, schema, claims)
			}
			attributes = claims.Attributes()
		}
		err = s.createFromProvider(ctx, attempt, schema, answer, attributes)
		switch {
		case errors.Is(err, domain.ErrUserAlreadyExists()) && !retried:
			if link, err := s.linkOf(ctx, attempt.ProjectID, answer); err != nil {
				return nil, err
			} else if link != nil {
				return s.settleLinked(ctx, in, attempt, schemas, answer, link)
			}
			continue
		case domain.IsUserInvalid(err) && in.Attributes == nil:
			return collect(attempt, schema, claims)
		}
		return s.advanceBound(ctx, in.SignInPage, attempt, schemas, err)
	}
}

// collect asks for what an account needs beyond what the provider said.
func collect(attempt *domain.AuthAttempt, schema signInSchema, claims domain.ProviderClaims) (*SignInResult, error) {
	fields, err := domain.SignUpFields(schema.document)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the sign-up fields of the user schema")
	}
	actions := newActionList(attempt)
	if actions.wants(domain.SignInActionCollect) {
		actions.add(SignInAction{Type: domain.SignInActionCollect})
	}
	result, err := actions.result(attempt)
	if err != nil {
		return nil, err
	}
	result.Fields = claims.Prefill(fields)
	return result, nil
}

// settleOwner looks for an account that has one of the values nobody else may
// have. The provider's word does not open it: the sign-in is tied to that
// account, and its owner proves it with a way in of their own.
func (s *signInService) settleOwner(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, schemas, candidates []signInSchema, answer providerAnswer, entered map[string]any) (_ *SignInResult, found bool, err error) {
	stmts := s.db.Statements()
	for _, schema := range candidates {
		claims := domain.NewProviderClaims(schema.document, answer.SSOCallbackResult)
		values := claims.Attributes()
		if in.Attributes != nil {
			values = entered
		}
		for _, path := range domain.UniquePaths(schema.document, values) {
			value, _ := maputil.GetNested[any](values, domain.AttributeKey(path).Nodes())
			owner, err := uniqueValueOwner(ctx, stmts, attempt.ProjectID, path, value)
			if err != nil {
				return nil, false, domain.ErrInternal(err).WithMessage("failed to look up unique attributes in the database")
			}
			if owner == nil {
				continue
			}
			// The same person may have made this account in another tab since
			// the caller looked for the link.
			if link, err := s.linkOf(ctx, attempt.ProjectID, answer); err != nil {
				return nil, false, err
			} else if link != nil {
				result, err := s.settleLinked(ctx, in, attempt, schemas, answer, link)
				return result, true, err
			}
			ref, err := s.ownerRef(ctx, owner)
			if err != nil {
				return nil, false, err
			}
			// What they typed or the provider verified tells them nothing new.
			typed, _ := maputil.GetNested[any](in.Attributes, domain.AttributeKey(path).Nodes())
			known := ref.Identifier != "" && value == any(ref.Identifier) && (claims.Verified(path, value) || typed == value)
			err = s.bind(ctx, &bindProviderAction{attempt: attempt, checkID: answer.checkID, userID: owner.ID, collision: &domain.SSOCallbackResult{
				ConnectionRevisionID: answer.ConnectionRevisionID,
				CollisionUserID:      owner.ID,
				IdentifierKnown:      known,
			}})
			result, err := s.advanceBound(ctx, in.SignInPage, attempt, schemas, err)
			return result, true, err
		}
	}
	return nil, false, nil
}

// ownerRef reads the login name of an account by its own user schema.
func (s *signInService) ownerRef(ctx context.Context, user *domain.User) (domain.UserRef, error) {
	schema, err := s.schemas.GetJSONSchemaByID(ctx, user.ProjectID, user.SchemaURL)
	if err != nil {
		return domain.UserRef{}, domain.ErrInternal(err).WithMessage("failed to read the user schema of an account")
	}
	return domain.ResolveUserRef(user, schema.Schema), nil
}

// askOwner lists the ways a known person can prove who they are: the owner of
// the account a provider named, where that provider is none of them, or of the
// session this sign-in continues.
func (s *signInService) askOwner(ctx context.Context, origin url.URL, attempt *domain.AuthAttempt, methods signInWays, schemas []signInSchema) (*SignInResult, error) {
	marker, userID, stmts, actions := collision(attempt), attempt.ResolvedUserID(), s.db.Statements(), newActionList(attempt).on(origin)
	if marker == nil && methods.password {
		// Said only to the person themselves. The owner of a named account is
		// asked for a password whether they have one or not.
		var err error
		if methods.password, err = userHasPassword(ctx, stmts, attempt.ProjectID, userID); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to get the password of the user")
		}
	}
	if methods.password && actions.wants(domain.SignInActionPassword) {
		action := SignInAction{Type: domain.SignInActionPassword}
		if marker == nil || marker.IdentifierKnown {
			user, err := activeUser(ctx, stmts, attempt.ProjectID, userID)
			if err != nil || user == nil {
				return nil, domain.ErrInternal(err).WithMessage("failed to get the user who signs in")
			}
			ref, err := s.ownerRef(ctx, user)
			if err != nil {
				return nil, err
			}
			identifier, err := loginName(schemas)
			if err != nil {
				return nil, err
			}
			identifier.Value, identifier.ReadOnly = &ref.Identifier, true
			action.Identifier = &identifier
		}
		actions.add(action)
	}
	if methods.passkey {
		// Shows that this account has a passkey, to somebody whose provider
		// account carries its data. Offering one that does not exist would
		// leave its owner stuck.
		has, err := userHasPasskey(ctx, stmts, attempt.ProjectID, userID)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the passkeys of the user")
		}
		if has && actions.wants(domain.SignInActionPasskey) {
			action, err := s.passkeyCeremony(ctx, attempt, PasskeyChallenge{RPID: origin.Hostname(), RPOrigins: []url.URL{origin}})
			if err != nil {
				return nil, err
			}
			actions.add(action)
		}
	}
	proves, err := s.provingConnections(ctx, attempt.ProjectID, userID, marker)
	if err != nil {
		return nil, err
	}
	if err := s.addProviders(ctx, actions, attempt.ProjectID, enabledMethods(schemas).providers, func(provider domain.SignInProvider) bool {
		return proves(provider.ConnectionID) && methods.allowConnection(provider.ConnectionID)
	}); err != nil {
		return nil, err
	}
	if marker != nil {
		return actions.because(domain.SignInReasonAccountExists, attempt)
	}
	return actions.because(domain.SignInReasonProofAgain, attempt)
}

// provingConnections tells the providers that can prove a known person: every
// one but the one that named the account, or the ones linked to the person who
// is signed in already.
func (s *signInService) provingConnections(ctx context.Context, projectID, userID string, marker *domain.SSOCallbackResult) (func(connectionID string) bool, error) {
	if marker != nil {
		named, err := s.connections.GetRevision(ctx, projectID, marker.ConnectionRevisionID)
		if err != nil && !errors.Is(err, domain.ErrIDPConnectionNotFound()) {
			return nil, err
		}
		return func(id string) bool { return named == nil || named.ID != id }, nil
	}
	links, err := s.db.Statements().ListIDPIdentityLinks(ctx, &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.And(
			database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), userID),
		),
	})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list the provider accounts of the user")
	}
	return func(id string) bool {
		return slices.ContainsFunc(links.Items, func(link *domain.IDPIdentityLink) bool { return link.ConnectionID == id })
	}, nil
}

// createFromProvider creates the account, links it to the provider account and
// ties the attempt to it, all or nothing.
func (s *signInService) createFromProvider(ctx context.Context, attempt *domain.AuthAttempt, schema signInSchema, answer providerAnswer, attributes map[string]any) error {
	userID, err := s.db.Statements().NewManagedID(string(domain.PrefixUser))
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to mint a user id")
	}
	newUser := NewCreateUserAction(CreateUserInput{ProjectID: attempt.ProjectID, SchemaURL: schema.id, Attributes: attributes, ID: userID}, s.schemas)
	bind := &bindProviderAction{attempt: attempt, checkID: answer.checkID, userID: userID, userCreated: true, authTime: answer.AuthTime, link: &domain.IDPIdentityLink{
		ProjectID:    attempt.ProjectID,
		ConnectionID: answer.connection.ID,
		Subject:      answer.Subject,
		UserID:       userID,
	}}
	// The parked answer is claimed before the user is created, so a concurrent
	// call on the same attempt loses on it, and not on a unique value.
	err = s.users.ApplyActions(ctx, &claimProviderAnswer{bind}, newUser, bind)
	if unique, ok := errors.AsType[*database.UniqueError](err); ok {
		emitUserCreateFailedBestEffort(ctx, s.db.Statements(), attempt.ProjectID, unique)
	}
	return err
}

func (s *signInService) bind(ctx context.Context, action *bindProviderAction) error {
	return s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := (&claimProviderAnswer{action}).Apply(ctx, tx.Statements()); err != nil {
			return err
		}
		return action.Apply(ctx, tx.Statements())
	})
}

// advanceBound goes on with the person a provider named, unless tying them to
// the attempt failed. A person who was sent there to prove themselves again,
// and of whom the provider still does not say that they signed in just now, is
// refused once: the same question again would send them in circles.
func (s *signInService) advanceBound(ctx context.Context, page SignInPage, attempt *domain.AuthAttempt, schemas []signInSchema, err error) (*SignInResult, error) {
	switch {
	case errors.Is(err, domain.ErrSSOStateInvalid()), errors.Is(err, &database.GuardError{Guard: database.GuardAuthAttemptUser}):
		// A concurrent call settled the answer, or proved another person.
		return nil, domain.ErrAuthAttemptInvalidState().WithParent(err)
	case err != nil:
		return nil, err
	}
	askedAgain := personProven(attempt)
	attempt, err = s.attempts.GetByID(ctx, attempt.ProjectID, attempt.ID)
	if err != nil {
		return nil, err
	}
	result, err := s.advance(ctx, page, attempt, schemas)
	if err != nil || !askedAgain || result.Reason != domain.SignInReasonProofAgain {
		return result, err
	}
	origin, err := url.Parse(page.Origin)
	if err != nil {
		return nil, domain.ErrOriginInvalid().WithParent(err)
	}
	// Asking for the passkey is what refuses it, and what records the refusal.
	if _, err := s.passkeyCeremony(ctx, attempt, PasskeyRegistrationChallenge{RPID: origin.Hostname(), RPOrigins: []url.URL{*origin}}); err != nil {
		return nil, err
	}
	return result, nil
}

// claimProviderAnswer takes the parked answer off the attempt, or leaves only
// the marker of a collision. Exactly one of two concurrent calls succeeds.
type claimProviderAnswer struct{ bind *bindProviderAction }

func (a *claimProviderAnswer) Prepare(context.Context) error { return nil }

func (a *claimProviderAnswer) Apply(ctx context.Context, stmts AllStatements) error {
	invalidateRequestAttemptCache(ctx)
	attempt := a.bind.attempt
	if a.bind.collision != nil {
		return stmts.MarkSSOCallbackCollision(ctx, attempt.ProjectID, attempt.ID, a.bind.checkID, *a.bind.collision)
	}
	return stmts.DeleteSSOCallback(ctx, attempt.ProjectID, attempt.ID, a.bind.checkID)
}

// bindProviderAction ties the person a provider named to the attempt. It takes
// the place of one whom nothing proved; storage refuses to replace a person who
// proved who they are.
type bindProviderAction struct {
	attempt *domain.AuthAttempt
	checkID string
	userID  string
	// link proves the person. One without an id is created here.
	link *domain.IDPIdentityLink
	// authTime is when the provider says the person signed in there, and
	// userCreated that the account is made with this bind.
	authTime    time.Time
	userCreated bool
	// collision marks an account that only has the same data. It proves
	// nothing.
	collision *domain.SSOCallbackResult
}

func (a *bindProviderAction) Prepare(context.Context) error { return nil }

func (a *bindProviderAction) Apply(ctx context.Context, stmts AllStatements) error {
	link := a.link
	if link != nil && link.ID == "" {
		var err error
		if link, err = linkProviderAccount(ctx, stmts, link); err != nil {
			return err
		}
	}
	if a.attempt.ResolvedUserID() != a.userID {
		if _, err := recordDirectAuthFactor(ctx, stmts, a.attempt, &domain.AuthFactorUser{UserID: a.userID}, a.userID); err != nil {
			return err
		}
	}
	if link == nil {
		return nil
	}
	factor := &domain.AuthFactorSSO{ConnectionID: link.ConnectionID, LinkID: link.ID, AttemptID: a.attempt.ID, AuthTime: a.authTime, UserCreated: a.userCreated}
	// It replaces the one of an earlier trip in the same sign-in.
	if earlier, ok := domain.CheckAs[*domain.AuthFactorSSO](a.attempt, domain.AuthCheckTypeSSO); ok && earlier.AttemptID == a.attempt.ID && earlier.UserCreated {
		factor.UserCreated = true
	}
	_, err := recordDirectAuthFactor(ctx, stmts, a.attempt, factor, a.userID)
	return err
}

var (
	_ UserAction = (*claimProviderAnswer)(nil)
	_ UserAction = (*bindProviderAction)(nil)
)

// linkProviderAccount stores whose provider account this is. An account
// somebody linked first is [domain.ErrUserAlreadyExists].
func linkProviderAccount(ctx context.Context, stmts AllStatements, link *domain.IDPIdentityLink) (*domain.IDPIdentityLink, error) {
	stored := *link
	if err := stmts.CreateIDPIdentityLink(ctx, &stored); err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil, domain.ErrUserAlreadyExists().WithParent(err)
		}
		return nil, fmt.Errorf("link provider account: %w", err)
	}
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeIDPIdentityLinkCreated,
		Category:   domain.EventCategoryEntity,
		ProjectID:  stored.ProjectID,
		EntityType: "identity_link",
		EntityID:   stored.ID,
		UserID:     stored.UserID,
		Payload:    domain.IDPIdentityLinkCreatedPayload{ConnectionID: stored.ConnectionID, UserID: stored.UserID},
	}); err != nil {
		return nil, fmt.Errorf("link provider account: emit identity link created: %w", err)
	}
	return &stored, nil
}

// uniqueValueOwner is the user a new user with this value would collide with,
// nil when there is none. Such a user has no team yet, so a value that is
// unique per team counts only among the users without one.
func uniqueValueOwner(ctx context.Context, stmts AllStatements, projectID, attribute string, value any) (*domain.User, error) {
	user, err := stmts.GetUser(ctx,
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		UserQueryOptions{
			Attributes:           []domain.Attribute{{Key: domain.AttributeKey(attribute), Value: value}},
			UniqueAttributesOnly: true,
			UniqueTeamID:         new(""),
		},
	)
	if isNoRowFound(err) {
		return nil, nil
	}
	return user, err
}

func userHasPassword(ctx context.Context, stmts AllStatements, projectID, userID string) (bool, error) {
	_, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	if isNoRowFound(err) {
		return false, nil
	}
	return err == nil, err
}

func userHasPasskey(ctx context.Context, stmts AllStatements, projectID, userID string) (bool, error) {
	opts := &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
	}
	result, err := stmts.ListUserPasskeys(ctx, opts.WithLimit(1))
	if err != nil {
		return false, fmt.Errorf("read user passkeys: %w", err)
	}
	return len(result.Items) > 0, nil
}
