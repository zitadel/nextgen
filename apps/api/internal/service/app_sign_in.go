package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/crypto/pow"
	"github.com/zitadel/nextgen/internal/domain"
)

// SignInProof is what the person in front of the application's login
// submitted. All fields are optional; a password needs its identifier unless the
// sign-in knows the person already.
type SignInProof struct {
	Identifier string
	Password   string
	// Passkey is the browser's PublicKeyCredential JSON, the answer to the
	// ceremony the sign-in last asked for, whichever that was.
	Passkey []byte
}

// SignInPage is where a call comes from: the login page and the device the
// person holds.
type SignInPage struct {
	// Origin is the application's origin the login page runs on, already
	// matched against the project's origins. Passkeys are bound to it.
	Origin string
	// UserAgent is what the new session says about the device. May be nil.
	UserAgent *domain.UserAgent
	// InBrowser is set for a call the page makes itself, in the visitor's
	// browser. It ends in a handoff token, because no script may hold the token
	// of a session.
	InBrowser bool
}

// SignInInput is one call of the login page or of the server behind it.
type SignInInput struct {
	SignInPage
	ProjectID string
	// Can are the actions the login page has a screen for, remembered by Start.
	// Nil stands for [defaultSignInActions].
	Can []domain.SignInActionType
	// AuthRequest is what sent the person here, nil for the application's own
	// sign-in. Start only.
	AuthRequest *SignInAuthRequest
	// Session is the one the person holds already. With an AuthRequest it
	// answers that one at once when it may; otherwise the sign-in continues it
	// and asks only for what is missing. Start only.
	Session *BrowserSession
	// MaxAge is how long ago the person of Session may last have proven who they
	// are, nil for no limit. Start only.
	MaxAge *time.Duration
	Proof  SignInProof
	// Redirect starts a sign-in with an identity provider. Verify only.
	Redirect *SignInRedirect
	// Attributes answer [domain.SignInActionCollect]. Verify only.
	Attributes map[string]any
	// Consent answers [domain.SignInActionConsent]. Verify only.
	Consent *SignInConsent
	// Skip answers [domain.SignInActionSkip]. Verify only.
	Skip bool
}

// AsksOnly reports a call that brings nothing, as a page makes it that was just
// loaded: it wants to know what to show.
func (in SignInInput) AsksOnly() bool {
	return in.Proof.Password == "" && len(in.Proof.Passkey) == 0 &&
		in.Redirect == nil && in.Attributes == nil && in.Consent == nil && !in.Skip
}

// SignInRedirect sends the person to an identity provider and back.
type SignInRedirect struct {
	// Connection is the provider's slug.
	Connection string
	// RedirectURI is where the provider answers, on the login page's origin.
	RedirectURI string
	// ReturnTo is the page the person comes back to, already checked to be on
	// that origin.
	ReturnTo string
}

// defaultSignInActions are the ones of a login page that did not say what it
// can show.
var defaultSignInActions = []domain.SignInActionType{domain.SignInActionPassword, domain.SignInActionPasskey, domain.SignInActionPasskeyRegister}

// SignUpInput creates an account for a stranger. It differs from creating a
// user through the management API: the project's sign_up policy applies.
type SignUpInput struct {
	SignInPage
	ProjectID string
	// Can and AuthRequest are as in [SignInInput]. An attempt named by AttemptID
	// remembers its own.
	Can         []domain.SignInActionType
	AuthRequest *SignInAuthRequest
	// Schema is the user schema's name; empty when the project has one.
	Schema string
	// AttemptID names the answer that said what to show. The built-in captcha
	// is bound to it; with the application's own, it may be empty.
	AttemptID string
	// Attributes are the new user's. Without them nothing is created: the
	// answer says what the sign-up page has to show.
	Attributes map[string]any
	// Password is empty for an account that has a passkey only.
	Password string
	// Captcha is the token of the widget the application showed, or the proof
	// for the built-in one.
	Captcha string
}

// SignInAction is one thing the person can do next.
type SignInAction struct {
	Type domain.SignInActionType
	// Options is the WebAuthn ceremony the browser runs for a passkey. A
	// sign-up that only asked what to show has none for a new passkey yet,
	// because the ceremony names the account.
	Options json.RawMessage
	// Identifier is the login name a password belongs to, read only when the
	// person is known. It is nil when only the password is missing.
	Identifier *domain.SignInField
	// PasswordLength bounds a new password; nil for one that exists.
	PasswordLength *PasswordLength
	// Connection is the provider of a redirect.
	Connection *domain.SignInProvider
	// URL is the provider's sign-in page and BindingNonce the value of the
	// cookie that ties its answer to this browser. Both are set once the
	// redirect started.
	URL          string
	BindingNonce string
	// Consent is what [domain.SignInActionConsent] asks the person to allow.
	Consent *ConsentPrompt
}

// PasswordLength is how long the project's password policy wants a password.
type PasswordLength struct{ Min, Max int }

// SignUpCaptcha is what a sign-up has to solve before it creates an account.
type SignUpCaptcha struct {
	Provider string
	// Challenge is what the browser solves for the built-in provider.
	Challenge *pow.PublicChallenge
}

// SignInResult is where a sign-in stands.
type SignInResult struct {
	ID        string
	ExpiresAt time.Time
	// Actions are what the person can do next, and any one of them takes the
	// sign-in further. Until a first check of the person succeeded they are
	// what the project's user schemas enable, the same for everyone.
	Actions []SignInAction
	// Reason is why a person who is known is asked for more, empty before that
	// and for an offer they can skip.
	Reason domain.SignInReason
	// SignUpOpen says whether a stranger can create an account, for a page that
	// has nothing on the screen yet. It is nil when somebody is known.
	SignUpOpen *bool
	// Fields are what a sign-up page or [domain.SignInActionCollect] asks for.
	Fields []domain.SignInField
	// Captcha is set for a sign-up that asked what to show.
	Captcha *SignUpCaptcha
	// Session is set when the person is signed in, and Handoff instead when the
	// page made the call itself.
	Session *domain.Session
	Handoff *SignInHandoff
	// RedirectTo is set when an authorization request is answered: where the
	// browser goes with the code or the refusal.
	RedirectTo string
	// RequestedBy is the application the person signs in to, when it is not the
	// login page's own, and StartWith what it asked the page to start with.
	RequestedBy *RequestingClient
	StartWith   SignInStart
}

// SignInHandoff is what the application's server exchanges for the session, once.
type SignInHandoff struct {
	Token     string
	ExpiresAt time.Time
}

// Done reports that nothing is left to ask. The person may have refused.
func (r *SignInResult) Done() bool {
	return r.Session != nil || r.Handoff != nil || r.RedirectTo != ""
}

// SignInService is the sign-in behind a login page. The page, or the server
// that draws it, sends what the person typed. It adds no rule of its own over
// [AuthAttemptService]; it runs that service's steps in one call and answers
// what the person can do next. The runtime resolution on ctx names the release
// whose rules a new sign-in keeps to its end.
type SignInService interface {
	// Start begins a sign-in and applies the proof when there is one, so a
	// password sign-in without a second factor is this one call.
	Start(ctx context.Context, in SignInInput) (*SignInResult, error)
	// Verify takes the next step of the sign-in in progress with this id: a
	// proof, a redirect to a provider, what the provider did not say, or that
	// the person skips an offer.
	// Without any of them it settles what a provider answered meanwhile. It
	// runs on the release the sign-in started with, whichever ctx names.
	Verify(ctx context.Context, id string, in SignInInput) (*SignInResult, error)
	// SignUp creates the account and signs its owner in. The cheap checks
	// come before the captcha is spent, and the captcha before the password
	// is hashed and before the answer tells whether an account exists.
	// Without a password, the account is created with its passkey, by the
	// Verify that brings it.
	SignUp(ctx context.Context, in SignUpInput) (*SignInResult, error)
}

type signInService struct {
	db        StatementPool
	attempts  AuthAttemptService
	sessions  SessionService
	users     UserService
	schemas   domain.JSONSchemaStore
	hashers   ProjectHasherResolver
	passwords SignInPasswords
	signUps   *UserCreatePolicy
	pow       SignupProtection
	variables VariableService
	keys      KeyService
	turnstile *TurnstileVerifier
	// connections and redirects are for the sign-in with a provider.
	connections IDPConnectionService
	redirects   *SSORedirectIssuer
	// authRequests and requirements are for a sign-in that another application
	// asked for.
	authRequests *SignInAuthRequests
	requirements *AuthenticationPolicy
	root         domain.RootAccount
}

var _ SignInService = (*signInService)(nil)

// SignInPasswords is the project's password policy.
type SignInPasswords interface {
	PasswordGate
	PasswordLengthBounds(ctx context.Context, projectID string) (minLength, maxLength int, err error)
}

// SignInDeps are the services a [SignInService] runs on.
type SignInDeps struct {
	DB        StatementPool
	Attempts  AuthAttemptService
	Sessions  SessionService
	Users     UserService
	Schemas   domain.JSONSchemaStore
	Hashers   ProjectHasherResolver
	Passwords SignInPasswords
	SignUps   *UserCreatePolicy
	// ProofOfWork issues and checks the built-in captcha.
	ProofOfWork SignupProtection
	Variables   VariableService
	Keys        KeyService
	Turnstile   *TurnstileVerifier
	// IDPConnections are the providers a person can sign in with, and
	// HTTPClient the hardened egress client that asks them where to go.
	IDPConnections IDPConnectionService
	HTTPClient     *http.Client
	// AuthRequests answers the applications that send people here to sign in,
	// and Requirements says whether a session may do that without asking anybody.
	AuthRequests *SignInAuthRequests
	Requirements *AuthenticationPolicy
	// Root is the account no sign-in sets up a passkey for (ADR 098 §2).
	Root domain.RootAccount
}

func NewSignInService(deps SignInDeps) SignInService {
	return &signInService{
		db:        deps.DB,
		attempts:  deps.Attempts,
		sessions:  deps.Sessions,
		users:     deps.Users,
		schemas:   deps.Schemas,
		hashers:   deps.Hashers,
		passwords: deps.Passwords,
		signUps:   deps.SignUps,
		pow:       deps.ProofOfWork,
		variables: deps.Variables,
		keys:      deps.Keys,
		turnstile: deps.Turnstile,

		connections: deps.IDPConnections,
		redirects:   NewSSORedirectIssuer(deps.IDPConnections, deps.Attempts, deps.Keys, deps.Variables, deps.HTTPClient),

		authRequests: deps.AuthRequests,
		requirements: deps.Requirements,
		root:         deps.Root,
	}
}

func (s *signInService) Start(ctx context.Context, in SignInInput) (_ *SignInResult, err error) {
	ctx, end := startSpan(ctx, "SignInService.Start")
	defer end(&err)
	ctx = withRequestAttemptCache(ctx)

	request, err := s.admit(ctx, in.ProjectID, in.Origin, in.AuthRequest)
	if err != nil {
		return nil, err
	}
	schemas, err := s.userSchemas(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	if request != nil {
		if answered, err := s.answerWithoutSignIn(ctx, request, in.Session, schemas); answered != nil || err != nil {
			return answered, err
		}
	}
	create := CreateAuthAttemptInput{ProjectID: in.ProjectID, SignIn: rememberedBy(in.Can, "", request)}
	if request == nil && in.Session != nil {
		create.SessionID, create.SignIn.MaxAge = &in.Session.ID, in.MaxAge
	}
	attempt, err := s.attempts.Create(ctx, create)
	if err != nil {
		return nil, err
	}
	result, err := s.prove(ctx, in, attempt, schemas)
	if err != nil {
		return nil, err
	}
	if err := s.saySignUp(ctx, in.ProjectID, result); err != nil {
		return nil, err
	}
	return result.asRequested(request), nil
}

// saySignUp tells a page that opens whether to show a way to the sign-up.
func (s *signInService) saySignUp(ctx context.Context, projectID string, result *SignInResult) error {
	if result.Done() || result.Reason != "" {
		return nil
	}
	open, err := s.signUps.Open(ctx, projectID)
	if err != nil {
		return err
	}
	result.SignUpOpen = &open
	return nil
}

func (s *signInService) Verify(ctx context.Context, id string, in SignInInput) (_ *SignInResult, err error) {
	ctx, end := startSpan(ctx, "SignInService.Verify")
	defer end(&err)
	ctx = withRequestAttemptCache(ctx)

	attempt, err := s.ownAttempt(ctx, in.ProjectID, id)
	if err != nil {
		return nil, err
	}
	if ctx, err = s.sealedRuntime(ctx, attempt); err != nil {
		return nil, err
	}
	schemas, err := s.userSchemas(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	var result *SignInResult
	switch {
	case in.Redirect != nil:
		result, err = s.redirect(ctx, *in.Redirect, attempt, schemas)
	case in.Consent != nil:
		result, err = s.answerConsent(ctx, in, attempt, schemas)
	case in.Skip:
		result, err = s.skip(ctx, in, attempt, schemas)
	case len(in.Proof.Passkey) > 0 || in.Proof.Password != "":
		result, err = s.prove(ctx, in, attempt, schemas)
	default:
		result, err = s.settleProvider(ctx, in, attempt, schemas)
	}
	if err != nil {
		return nil, err
	}
	if in.AsksOnly() {
		if err := s.saySignUp(ctx, in.ProjectID, result); err != nil {
			return nil, err
		}
	}
	return s.nameRequester(ctx, attempt, result)
}

// rememberedBy is what a new sign-in keeps between its calls.
func rememberedBy(can []domain.SignInActionType, schema string, request *AdmittedAuthRequest) *domain.AttemptSignIn {
	if can == nil {
		can = defaultSignInActions
	}
	signIn := &domain.AttemptSignIn{Can: can, Schema: schema}
	if request != nil {
		signIn.AuthRequestID = request.ID
	}
	return signIn
}

// ownAttempt is the sign-in in progress with this id. An attempt of another
// surface, such as the carrier of a server-side ceremony, is none.
func (s *signInService) ownAttempt(ctx context.Context, projectID, id string) (*domain.AuthAttempt, error) {
	attempt, err := s.attempts.GetByID(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	if attempt.Internal || attempt.SignIn == nil {
		return nil, domain.ErrAuthAttemptNotFound()
	}
	if attempt.IsExpired() {
		return nil, domain.ErrAuthAttemptInvalidState()
	}
	return attempt, nil
}

// sealedRuntime puts the release the attempt started on back on ctx, so a
// deployment made meanwhile changes nothing for a sign-in that is running. A
// revoked release ends its sign-ins.
func (s *signInService) sealedRuntime(ctx context.Context, attempt *domain.AuthAttempt) (context.Context, error) {
	deployment, release, err := s.db.Statements().GetDeploymentWithRelease(ctx, attempt.ProjectID, attempt.DeploymentID)
	if isNoRowFound(err) {
		return ctx, domain.ErrReleaseNotDeployed(err)
	}
	if err != nil {
		return ctx, domain.ErrInternal(err).WithMessage("failed to get the deployment the sign-in started on")
	}
	if release.Revoked() {
		return ctx, domain.ErrReleaseRevoked()
	}
	resolution := RuntimeResolution{Deployment: deployment, Release: release}
	if served := RuntimeResolutionFromContext(ctx); served != nil {
		resolution.Project = served.Project
	}
	return WithRuntimeResolution(ctx, &resolution), nil
}

func (s *signInService) SignUp(ctx context.Context, in SignUpInput) (_ *SignInResult, err error) {
	ctx, end := startSpan(ctx, "SignInService.SignUp")
	defer end(&err)
	ctx = withRequestAttemptCache(ctx)

	if in.AttemptID == "" {
		request, err := s.admit(ctx, in.ProjectID, in.Origin, in.AuthRequest)
		if err != nil {
			return nil, err
		}
		if request != nil {
			// Nobody signs up without a page, and no session is a new account.
			if refused, err := s.answerWithoutSignIn(ctx, request, nil, nil); refused != nil || err != nil {
				return refused, err
			}
		}
		result, err := s.signUp(ctx, in, nil, request)
		if err != nil {
			return nil, err
		}
		return result.asRequested(request), nil
	}
	attempt, err := s.signUpAttempt(ctx, in)
	if err != nil {
		return nil, err
	}
	if ctx, err = s.sealedRuntime(ctx, attempt); err != nil {
		return nil, err
	}
	result, err := s.signUp(ctx, in, attempt, nil)
	if err != nil {
		return nil, err
	}
	return s.nameRequester(ctx, attempt, result)
}

// signUp continues attempt, or starts one for request, which may be nil.
func (s *signInService) signUp(ctx context.Context, in SignUpInput, attempt *domain.AuthAttempt, request *AdmittedAuthRequest) (*SignInResult, error) {
	captcha, err := s.signUps.OpenChallenge(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	schemas, err := s.userSchemas(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	schema, err := chooseUserSchema(schemas, in.Schema)
	if err != nil {
		return nil, err
	}
	origin, err := url.Parse(in.Origin)
	if err != nil {
		return nil, domain.ErrOriginInvalid().WithParent(err)
	}
	if in.Attributes == nil {
		return s.describeSignUp(ctx, in, *origin, schema, captcha, request)
	}

	withPasskey := in.Password == "" && schema.passkey
	if withPasskey && !passkeysRunOn(origin) {
		return nil, domain.ErrOriginInvalid().WithMessage(passkeyOriginMessage)
	}
	if !withPasskey {
		if !schema.password {
			return nil, domain.ErrSignInMethodNotAllowed()
		}
		if _, err := s.passwords.CheckPassword(ctx, SetPasswordInput{ProjectID: in.ProjectID, Password: in.Password, EarlyCheck: true}); err != nil {
			return nil, err
		}
	}
	userID, err := s.db.Statements().NewManagedID(string(domain.PrefixUser))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to mint a user id")
	}
	newUser := NewCreateUserAction(CreateUserInput{
		ProjectID:  in.ProjectID,
		SchemaURL:  schema.id,
		Attributes: in.Attributes,
		ID:         userID,
	}, s.schemas)
	if err := newUser.Prepare(ctx); err != nil {
		return nil, err
	}
	if err := s.solveCaptcha(ctx, in, attempt, captcha); err != nil {
		return nil, err
	}
	if attempt == nil {
		// Created only now: a visitor who did not solve the captcha leaves none
		// behind.
		if attempt, err = s.attempts.Create(ctx, CreateAuthAttemptInput{ProjectID: in.ProjectID, SignIn: rememberedBy(in.Can, schema.name, request)}); err != nil {
			return nil, err
		}
	}
	if withPasskey {
		return s.signUpWithPasskey(ctx, in, attempt, schema, newUser)
	}

	if err := s.checkSignUpFinishes(ctx, *origin, attempt); err != nil {
		return nil, err
	}
	// One transaction: an account never exists without its password, and the
	// sign-in holds the password its owner just chose.
	err = s.users.ApplyActions(ctx,
		newUser,
		NewSetUserPasswordAction(SetPasswordInput{
			ProjectID: in.ProjectID,
			UserID:    userID,
			Password:  in.Password,
			NewUser:   true,
		}, s.hashers, s.passwords),
		&recordAttemptFactorsAction{
			projectID: in.ProjectID,
			attemptID: attempt.ID,
			userID:    userID,
			factors: []domain.AuthFactor{
				&domain.AuthFactorUser{UserID: userID},
				&domain.AuthFactorPassword{},
			},
		},
	)
	if err != nil {
		return nil, explainUserConflict(ctx, s.db.Statements(), newUser.CreateUser, err)
	}
	attempt, err = s.attempts.GetByID(ctx, in.ProjectID, attempt.ID)
	if err != nil {
		return nil, err
	}
	return s.advance(ctx, in.SignInPage, attempt, []signInSchema{schema})
}

// checkSignUpFinishes refuses a sign-up before its account exists when the
// project's rules ask everybody for a passkey and the login page cannot set one
// up: it has no screen for it, or browsers run none there. The person could not
// finish there, and trying again would only tell them that their address is
// taken.
func (s *signInService) checkSignUpFinishes(ctx context.Context, origin url.URL, attempt *domain.AuthAttempt) error {
	actions := newActionList(attempt).on(origin)
	if actions.wants(domain.SignInActionPasskeyRegister) {
		return nil
	}
	// The most a sign-up proves without a passkey.
	signedUp := *attempt
	signedUp.Checks = slices.Clone(attempt.Checks)
	signedUp.SetCheck(&domain.AuthFactorUser{})
	signedUp.SetCheck(&domain.AuthFactorPassword{})
	if err := s.attempts.CheckRequirements(ctx, &signedUp, false); err != nil {
		return err
	}
	if !signedUp.RequirementsUnmet {
		return nil
	}
	_, err := actions.result(attempt)
	return err
}

// describeSignUp answers what a sign-up page has to show, before anybody
// entered anything.
func (s *signInService) describeSignUp(ctx context.Context, in SignUpInput, origin url.URL, schema signInSchema, captcha string, request *AdmittedAuthRequest) (*SignInResult, error) {
	fields, err := domain.SignUpFields(schema.document)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the sign-up fields of the user schema")
	}
	attempt, err := s.attempts.Create(ctx, CreateAuthAttemptInput{ProjectID: in.ProjectID, SignIn: rememberedBy(in.Can, schema.name, request)})
	if err != nil {
		return nil, err
	}
	if err := s.checkSignUpFinishes(ctx, origin, attempt); err != nil {
		return nil, err
	}
	actions := newActionList(attempt).on(origin)
	if schema.password && actions.wants(domain.SignInActionPassword) {
		action := SignInAction{Type: domain.SignInActionPassword, PasswordLength: &PasswordLength{}}
		action.PasswordLength.Min, action.PasswordLength.Max, err = s.passwords.PasswordLengthBounds(ctx, in.ProjectID)
		if err != nil {
			return nil, err
		}
		actions.add(action)
	}
	if schema.passkey && actions.wants(domain.SignInActionPasskeyRegister) {
		actions.add(SignInAction{Type: domain.SignInActionPasskeyRegister})
	}
	if err := s.addProviders(ctx, actions, in.ProjectID, schema.providers, nil); err != nil {
		return nil, err
	}
	result, err := actions.result(attempt)
	if err != nil {
		return nil, err
	}
	if request != nil && request.LoginHint != "" {
		identifier, _, err := domain.IdentifierField(schema.document)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the identifier of a user schema")
		}
		for i := range fields {
			if fields[i].Name == identifier.Name {
				fields[i].Value = &request.LoginHint
			}
		}
	}
	result.Fields = fields
	result.Captcha = &SignUpCaptcha{Provider: captcha}
	if captcha == domain.SignupChallengeProofOfWork {
		// The attempt is new, so its budget of challenges is not used up.
		result.Captcha.Challenge, err = s.pow.Challenge(ctx, attempt.ProjectID, attempt.ID)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to issue the captcha")
		}
	}
	return result, nil
}

// signUpAttempt is the attempt a sign-up continues.
func (s *signInService) signUpAttempt(ctx context.Context, in SignUpInput) (*domain.AuthAttempt, error) {
	attempt, err := s.ownAttempt(ctx, in.ProjectID, in.AttemptID)
	if err != nil {
		return nil, err
	}
	if in.AuthRequest != nil && in.AuthRequest.ID != attempt.SignIn.AuthRequestID {
		// Dropped silently, the application that asked would wait forever.
		return nil, domain.ErrRequestInvalid().WithMessage("this sign-up was not started for that auth_request_id")
	}
	if attempt.IsHandedOff() || attempt.ResolvedUserID() != "" {
		return nil, domain.ErrAuthAttemptInvalidState()
	}
	return attempt, nil
}

// signUpWithPasskey asks for the passkey the new account signs in with. The
// account waits on the attempt until then, so nobody has one without a way to
// sign in.
func (s *signInService) signUpWithPasskey(ctx context.Context, in SignUpInput, attempt *domain.AuthAttempt, schema signInSchema, newUser *CreateUserAction) (*SignInResult, error) {
	user := newUser.CreateUser
	// Asked before the browser stores a passkey that no account would match.
	taken, err := listConflictingUniqueAttributes(ctx, s.db.Statements(), user.ProjectID, user.ID, user.Attributes,
		user.Attributes.UniqueTeamScopes(nil, user.AttributeTeamScope()))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to look up unique attributes in the database")
	}
	if len(taken) > 0 {
		return nil, domain.ErrUserAlreadyExists().WithDetails(domain.UserAttributesDetails{Keys: taken})
	}
	ref := domain.ResolveUserRef(&domain.User{Attributes: user.Attributes.Attributes()}, newUser.schemaJSON)
	return s.askNewPasskey(ctx, in.Origin, attempt, waitingUser{
		SchemaURL:   user.SchemaURL,
		Attributes:  in.Attributes,
		Username:    ref.Identifier,
		DisplayName: ref.Display,
	})
}

// waitingUser is the account a sign-up creates once its passkey exists.
type waitingUser struct {
	SchemaURL   string
	Attributes  map[string]any
	Username    string
	DisplayName string
}

// askNewPasskey asks the browser to set up the waiting account's passkey.
func (s *signInService) askNewPasskey(ctx context.Context, rawOrigin string, attempt *domain.AuthAttempt, user waitingUser) (*SignInResult, error) {
	origin, err := url.Parse(rawOrigin)
	if err != nil {
		return nil, domain.ErrOriginInvalid().WithParent(err)
	}
	actions := newActionList(attempt).on(*origin)
	if !actions.wants(domain.SignInActionPasskeyRegister) {
		return actions.result(attempt)
	}
	plain, err := json.Marshal(user)
	if err != nil {
		return nil, domain.ErrInternal(err)
	}
	crypter, err := s.keys.GetProjectCrypter(ctx, attempt.ProjectID, domain.EncryptionKeyPurposeSecret)
	if err != nil {
		return nil, err
	}
	sealed, err := crypter.Encrypt(string(plain))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encrypt the waiting account")
	}
	action, err := s.passkeyCeremony(ctx, attempt, PasskeyRegistrationChallenge{
		Username:      user.Username,
		DisplayName:   user.DisplayName,
		UserSchemaURL: user.SchemaURL,
		RPID:          origin.Hostname(),
		RPOrigins:     []url.URL{*origin},
		WaitingUser:   sealed,
	})
	if err != nil {
		return nil, err
	}
	actions.add(action)
	return actions.result(attempt)
}

func (s *signInService) openWaitingUser(ctx context.Context, sealed string) (user waitingUser, err error) {
	plain, err := decrypterOfWritingKey(ctx, s.keys).Decrypt(sealed)
	if err != nil {
		return user, domain.ErrInternal(err).WithMessage("failed to decrypt the waiting account")
	}
	if err := json.Unmarshal([]byte(plain), &user); err != nil {
		return user, domain.ErrInternal(err).WithMessage("failed to read the waiting account")
	}
	return user, nil
}

// prove checks the proof against the attempt and answers where that leaves
// the sign-in.
func (s *signInService) prove(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, schemas []signInSchema) (*SignInResult, error) {
	var err error
	switch methods, proof := enabledMethods(schemas), in.Proof; {
	case len(proof.Passkey) > 0:
		if !methods.passkey {
			return nil, domain.ErrSignInMethodNotAllowed()
		}
		attempt, err = s.provePasskey(ctx, attempt, proof.Passkey)
	case proof.Password != "":
		if !methods.password {
			return nil, domain.ErrSignInMethodNotAllowed()
		}
		attempt, err = s.provePassword(ctx, attempt, proof, schemas)
	}
	if errors.Is(err, domain.ErrAuthAttemptProofRejected(nil)) {
		return nil, domain.ErrSignInRefused(err)
	}
	if err != nil {
		return nil, err
	}
	return s.advance(ctx, in.SignInPage, attempt, schemas)
}

// provePassword checks the password of the person the identifier names, or of
// the one the sign-in already knows: an earlier check, the session or a provider
// said who signs in, and the page may send the name it showed back with the
// password.
func (s *signInService) provePassword(ctx context.Context, attempt *domain.AuthAttempt, proof SignInProof, schemas []signInSchema) (*domain.AuthAttempt, error) {
	known := personKnown(attempt) || (attempt.SessionID != nil && attempt.ResolvedUserID() != "")
	owner := &passwordOwner{userID: attempt.ResolvedUserID()}
	var err error
	switch {
	case proof.Identifier != "":
		owner, err = s.ownerOf(ctx, attempt.ProjectID, proof.Identifier, schemas)
	case known:
		var own signInWays
		own, err = s.ownMethods(ctx, attempt)
		owner.refused = !own.password
	default:
		return nil, domain.ErrRequestInvalid().WithMessage("a password needs the identifier it belongs to")
	}
	if err != nil {
		return nil, err
	}
	if !known {
		return s.answer(ctx, attempt, PasswordChallenge{withOwner: true}, PasswordProof{Password: proof.Password, owner: owner})
	}
	if owner.refused || owner.userID != attempt.ResolvedUserID() {
		if busy := spendPasswordCheck(ctx, s.hashers, attempt.ProjectID, proof.Password); busy != nil {
			return nil, busy
		}
		return nil, domain.ErrAuthAttemptProofRejected(nil)
	}
	return s.answer(ctx, attempt, PasswordChallenge{}, PasswordProof{Password: proof.Password})
}

// ownerOf is who the identifier names, and whether they may sign in with a
// password. It reads the same for every identifier, so the time a refusal takes
// does not tell whether somebody has it.
func (s *signInService) ownerOf(ctx context.Context, projectID, identifier string, schemas []signInSchema) (*passwordOwner, error) {
	stmts := s.db.Statements()
	var revisions []string
	for _, schema := range schemas {
		if !schema.password {
			continue
		}
		urls, err := userSchemaRevisionURLs(ctx, stmts, projectID, schema.id)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the revisions of a user schema")
		}
		revisions = append(revisions, urls...)
	}
	user, err := resolveDesignatedUser(ctx, stmts, projectID, identifier, false, "sign_in")
	if errors.Is(err, errIdentifierUnresolved) {
		return &passwordOwner{}, nil
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to look up the user")
	}
	return &passwordOwner{
		userID:  user.ID,
		refused: user.Metadata.Status != domain.UserStatusActive || !slices.Contains(revisions, user.SchemaURL),
	}, nil
}

// provePasskey answers the ceremony the sign-in last asked for: a passkey the
// person has, or the one they were asked to set up. The credential says which,
// because a person who was first offered to sign in with a passkey may set up
// their first one in the same sign-in.
func (s *signInService) provePasskey(ctx context.Context, attempt *domain.AuthAttempt, credential []byte) (*domain.AuthAttempt, error) {
	var browser struct {
		Response struct {
			AttestationObject string `json:"attestationObject"`
		} `json:"response"`
	}
	if err := json.Unmarshal(credential, &browser); err != nil {
		return nil, domain.ErrRequestInvalid().WithParent(err)
	}
	var proof Proof = PasskeyProof{AssertionResponse: credential}
	check := domain.AuthCheckTypePasskey
	if browser.Response.AttestationObject != "" {
		proof = PasskeyRegistrationProof{AttestationResponse: credential, CreateUser: s.waitingUserFactory(attempt)}
		check = domain.AuthCheckTypePasskeyRegistration
	}
	challenge, ok := attempt.ChallengeByType(check)
	if !ok {
		return nil, domain.ErrAuthAttemptStaleChallenge()
	}
	return s.attempts.VerifyProof(ctx, VerifyProofInput{
		ProjectID:   attempt.ProjectID,
		AttemptID:   attempt.ID,
		ChallengeID: challenge.GetID(),
		Proof:       proof,
	})
}

// waitingUserFactory creates the account that waits on the attempt, together
// with its passkey. It is nil when none waits.
func (s *signInService) waitingUserFactory(attempt *domain.AuthAttempt) func(context.Context, string) ([]UserAction, error) {
	sealed := attempt.WaitingUser()
	if sealed == "" {
		return nil
	}
	return func(ctx context.Context, userID string) ([]UserAction, error) {
		// Sign-up may have closed since the captcha was solved.
		if _, err := s.signUps.OpenChallenge(ctx, attempt.ProjectID); err != nil {
			return nil, err
		}
		user, err := s.openWaitingUser(ctx, sealed)
		if err != nil {
			return nil, err
		}
		return []UserAction{NewCreateUserAction(CreateUserInput{
			ProjectID:  attempt.ProjectID,
			SchemaURL:  user.SchemaURL,
			Attributes: user.Attributes,
			ID:         userID,
		}, s.schemas)}, nil
	}
}

// answer issues a challenge and answers it at once: the application's server
// collected the proof before it asked. The returned attempt is the given one
// on a failure.
func (s *signInService) answer(ctx context.Context, attempt *domain.AuthAttempt, challenge Challenge, proof Proof) (*domain.AuthAttempt, error) {
	issued, err := s.attempts.IssueChallenge(ctx, IssueChallengeInput{ProjectID: attempt.ProjectID, AttemptID: attempt.ID, Challenge: challenge})
	if err != nil {
		return attempt, err
	}
	check, ok := issued.ChallengeByType(challenge.ChallengeCheckType())
	if !ok {
		return attempt, domain.ErrInternal(errors.New("challenge missing after issue"))
	}
	verified, err := s.attempts.VerifyProof(ctx, VerifyProofInput{
		ProjectID:   attempt.ProjectID,
		AttemptID:   attempt.ID,
		ChallengeID: check.GetID(),
		Proof:       proof,
	})
	if err != nil {
		return attempt, err
	}
	return verified, nil
}

// advance finishes the sign-in when the project's rules are met, and
// otherwise answers what the person can do next.
func (s *signInService) advance(ctx context.Context, page SignInPage, attempt *domain.AuthAttempt, schemas []signInSchema) (*SignInResult, error) {
	methods, err := s.judge(ctx, attempt, schemas)
	if err != nil {
		return nil, err
	}
	origin, err := url.Parse(page.Origin)
	if err != nil {
		return nil, domain.ErrOriginInvalid().WithParent(err)
	}
	if attempt.IsCompleted() && provenLately(attempt) {
		if offer, err := s.offerPasskey(ctx, *origin, attempt, methods); offer != nil || err != nil {
			return offer, err
		}
		return s.finish(ctx, page, attempt, nil)
	}

	if sealed := attempt.WaitingUser(); sealed != "" {
		user, err := s.openWaitingUser(ctx, sealed)
		if err != nil {
			return nil, err
		}
		return s.askNewPasskey(ctx, page.Origin, attempt, user)
	}

	switch {
	case attempt.RequirementsUnmet:
		return s.askSecondFactor(ctx, *origin, attempt, methods, schemas)
	case personKnown(attempt):
		return s.askOwner(ctx, *origin, attempt, methods, schemas)
	default:
		return s.askAnyone(ctx, *origin, attempt, schemas)
	}
}

// judge applies the project's rules to what the attempt holds, and answers the
// ways in that are left to this person.
func (s *signInService) judge(ctx context.Context, attempt *domain.AuthAttempt, schemas []signInSchema) (signInWays, error) {
	if err := s.attempts.CheckRequirements(ctx, attempt, false); err != nil {
		return signInWays{}, err
	}
	methods := enabledMethods(schemas)
	// Before that, the answer is the same for everyone.
	if personKnown(attempt) {
		var err error
		if methods, err = s.ownMethods(ctx, attempt); err != nil {
			return signInWays{}, err
		}
	}
	// Only a verified passkey or provider account says whose it is, so what the
	// person's own schema turned off is refused here, and again on every later
	// call.
	if !methods.allow(attempt) {
		return signInWays{}, domain.ErrSignInRefused(nil)
	}
	return methods, nil
}

// offerPasskey asks a person who signed in with their password whether they want
// a passkey for the next time. It is nil when the page has no way to skip it, or
// there is nothing to offer.
func (s *signInService) offerPasskey(ctx context.Context, origin url.URL, attempt *domain.AuthAttempt, methods signInWays) (*SignInResult, error) {
	actions := newActionList(attempt).on(origin)
	_, withPassword := attempt.FactorByType(domain.AuthCheckTypePassword)
	if !actions.wants(domain.SignInActionSkip) || !actions.wants(domain.SignInActionPasskeyRegister) ||
		!withPassword || !methods.passkey || attempt.PasskeyEnrollmentRefusal(false) != "" ||
		// The person was here before: they are asked about the application now.
		attempt.SignIn.ShownClient != "" || s.root.Is(attempt.ProjectID, attempt.ResolvedUserID()) {
		return nil, nil
	}
	has, err := userHasPasskey(ctx, s.db.Statements(), attempt.ProjectID, attempt.ResolvedUserID())
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list the passkeys of the user")
	}
	if has {
		return nil, nil
	}
	action, err := s.passkeyCeremony(ctx, attempt, PasskeyRegistrationChallenge{RPID: origin.Hostname(), RPOrigins: []url.URL{origin}})
	if err != nil {
		return nil, err
	}
	actions.add(action)
	actions.add(SignInAction{Type: domain.SignInActionSkip})
	return actions.result(attempt)
}

// skip finishes a sign-in that only had an offer left.
func (s *signInService) skip(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, schemas []signInSchema) (*SignInResult, error) {
	if attempt.IsHandedOff() {
		return nil, domain.ErrAuthAttemptInvalidState()
	}
	if _, err := s.judge(ctx, attempt, schemas); err != nil {
		return nil, err
	}
	if !attempt.IsCompleted() || !provenLately(attempt) {
		return nil, domain.ErrAuthAttemptInvalidState()
	}
	return s.finish(ctx, in.SignInPage, attempt, nil)
}

// finish signs the person in, once they agreed to what another application
// asks for. The request is answered before the browser gets its session, and its
// code buys nothing until then.
func (s *signInService) finish(ctx context.Context, page SignInPage, attempt *domain.AuthAttempt, consent *SignInConsent) (*SignInResult, error) {
	session := &domain.AttemptSession{UserAgent: page.UserAgent}
	var answer *AuthRequestInput
	var err error
	if attempt.SignIn.AuthRequestID != "" {
		if session.ID, err = s.db.Statements().NewManagedID(string(domain.PrefixSession)); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to mint a session id")
		}
		var asks *SignInResult
		if answer, asks, err = s.agree(ctx, attempt, session.ID, consent); asks != nil || err != nil {
			return asks, err
		}
	}
	handedOff, err := s.attempts.Handoff(ctx, HandoffInput{ProjectID: attempt.ProjectID, AttemptID: attempt.ID, Session: session})
	if err != nil {
		return nil, err
	}
	result := &SignInResult{ID: attempt.ID, ExpiresAt: attempt.ExpiresAt()}
	if answer != nil {
		if result.RedirectTo, err = s.authRequests.Answer(ctx, *answer); err != nil {
			return nil, err
		}
	}
	token := handedOff.HandoffToken
	if page.InBrowser {
		result.Handoff = &SignInHandoff{Token: token.Plain(), ExpiresAt: token.ExpiresAt(handedOff.HandedOffAt)}
		return result, nil
	}
	result.Session, err = s.sessions.Exchange(ctx, ExchangeInput{ProjectID: attempt.ProjectID, HandoffToken: token.Plain()})
	return result, err
}

// askAnyone lists what the project offers before a first check: the person has
// proven nothing, so the answer is the same for everyone.
func (s *signInService) askAnyone(ctx context.Context, origin url.URL, attempt *domain.AuthAttempt, schemas []signInSchema) (*SignInResult, error) {
	methods, actions := enabledMethods(schemas), newActionList(attempt).on(origin)
	if methods.password && actions.wants(domain.SignInActionPassword) {
		identifier, err := loginName(schemas)
		if err != nil {
			return nil, err
		}
		actions.add(SignInAction{Type: domain.SignInActionPassword, Identifier: &identifier})
	}
	if methods.passkey && actions.wants(domain.SignInActionPasskey) {
		action, err := s.passkeyCeremony(ctx, attempt, PasskeyChallenge{RPID: origin.Hostname(), RPOrigins: []url.URL{origin}, NoPasswords: !methods.password})
		if err != nil {
			return nil, err
		}
		actions.add(action)
	}
	if err := s.addProviders(ctx, actions, attempt.ProjectID, methods.providers, nil); err != nil {
		return nil, err
	}
	return actions.result(attempt)
}

// askSecondFactor lists what the person has set up that would meet the
// project's rules. When nothing they have is enough, they set up a passkey
// now, which counts for this sign-in.
func (s *signInService) askSecondFactor(ctx context.Context, origin url.URL, attempt *domain.AuthAttempt, methods signInWays, schemas []signInSchema) (*SignInResult, error) {
	completing, err := s.attempts.ListCompletingMethods(ctx, attempt)
	if err != nil {
		return nil, err
	}
	actions := newActionList(attempt).on(origin)
	enough := false
	for _, check := range completing {
		switch {
		case check == domain.AuthCheckTypePassword && methods.password:
			enough = true
			if actions.wants(domain.SignInActionPassword) {
				actions.add(SignInAction{Type: domain.SignInActionPassword})
			}
		case check == domain.AuthCheckTypePasskey && methods.passkey:
			enough = true
			if !actions.wants(domain.SignInActionPasskey) {
				continue
			}
			action, err := s.passkeyCeremony(ctx, attempt, PasskeyChallenge{RPID: origin.Hostname(), RPOrigins: []url.URL{origin}})
			if err != nil {
				return nil, err
			}
			actions.add(action)
		}
	}
	if !enough && attempt.PasskeyEnrollmentRefusal(false) != "" {
		// The person is known only from the session this sign-in continues, or
		// from a provider that did not say they signed in there just now.
		// Whoever holds a signed-in browser must not add a passkey with it.
		return s.askOwner(ctx, origin, attempt, methods, schemas)
	}
	if !enough && s.root.Is(attempt.ProjectID, attempt.ResolvedUserID()) {
		// Only the deployment's configuration gives this account a way to sign
		// in. Whoever has its password must not add one.
		return nil, domain.ErrUserRootProtected()
	}
	if !enough && actions.wants(domain.SignInActionPasskeyRegister) {
		action, err := s.passkeyCeremony(ctx, attempt, PasskeyRegistrationChallenge{RPID: origin.Hostname(), RPOrigins: []url.URL{origin}})
		if err != nil {
			return nil, err
		}
		actions.add(action)
	}
	return actions.because(domain.SignInReasonSecondFactor, attempt)
}

// passkeyCeremony issues the challenge and answers the action that runs it.
func (s *signInService) passkeyCeremony(ctx context.Context, attempt *domain.AuthAttempt, challenge Challenge) (SignInAction, error) {
	issued, err := s.attempts.IssueChallenge(ctx, IssueChallengeInput{ProjectID: attempt.ProjectID, AttemptID: attempt.ID, Challenge: challenge})
	if err != nil {
		return SignInAction{}, err
	}
	check, _ := issued.ChallengeByType(challenge.ChallengeCheckType())
	var options []byte
	action := domain.SignInActionPasskey
	switch check := check.(type) {
	case *domain.AuthChallengePasskey:
		options, err = domain.BuildPasskeyRequestOptions(check)
	case *domain.AuthChallengePasskeyRegistration:
		action = domain.SignInActionPasskeyRegister
		options, err = domain.BuildPasskeyCreationOptions(check)
	default:
		err = errors.New("passkey challenge missing after issue")
	}
	if err != nil {
		return SignInAction{}, domain.ErrInternal(err).WithMessage("failed to build the passkey options")
	}
	return SignInAction{Type: action, Options: options}, nil
}

// solveCaptcha has the provider the project's sign_up policy names check the
// captcha, and lets the policy decide on the solved one. The attempt is nil
// for a sign-up that did not ask what to show first.
func (s *signInService) solveCaptcha(ctx context.Context, in SignUpInput, attempt *domain.AuthAttempt, captcha string) error {
	switch captcha {
	case domain.SignupChallengeProofOfWork:
		if attempt == nil {
			return domain.ErrSignUpCaptchaRefused(errors.New("no attempt_id")).
				WithMessage("The captcha was not solved. Call createSignUp without attributes first, and send its attempt_id with the solved challenge.")
		}
		return signUpProofError(s.pow.Consume(ctx, attempt.ProjectID, attempt.ID, in.Captcha))
	case ChallengeTurnstile:
		return s.solveTurnstile(ctx, in)
	default:
		return domain.ErrInternal(fmt.Errorf("no verifier for the sign-up challenge %q", captcha))
	}
}

// signUpProofError answers the guard's refusals in the words of a sign-up. A
// used-up budget is the attempt's own, so a new captcha helps there too.
func signUpProofError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrSignUpProofInvalid()), errors.Is(err, domain.ErrSignUpRateLimited()):
		return domain.ErrSignUpCaptchaRefused(err)
	case errors.Is(err, domain.ErrSignUpClosed()):
		return domain.ErrSignUpClosed()
	default:
		return domain.ErrInternal(err).WithMessage("failed to check the captcha")
	}
}

func (s *signInService) solveTurnstile(ctx context.Context, in SignUpInput) error {
	secret, err := secretVariable(ctx, s.variables, decrypterOfWritingKey(ctx, s.keys), in.ProjectID, sealedDeploymentID(ctx), TurnstileSecretVariable)
	if err != nil {
		return err
	}
	if secret.IsZero() {
		return domain.ErrSignUpCaptchaNotConfigured().WithMessage("The project has no secret variable " + TurnstileSecretVariable + ".")
	}
	visitor := ""
	if in.UserAgent != nil {
		visitor = in.UserAgent.IP
	}
	if err := s.turnstile.Verify(ctx, secret, in.Captcha, visitor); err != nil {
		return err
	}
	return signUpProofError(s.signUps.CheckSolved(ctx, in.ProjectID, ChallengeTurnstile))
}
