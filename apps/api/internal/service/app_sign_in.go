package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/crypto/pow"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
)

// The methods a sign-in names to the application.
const (
	SignInMethodPassword = "password"
	SignInMethodPasskey  = "passkey"
)

// SignInActionPasskeyRegister is the [SignInAction] that sets up a new
// passkey. The other actions are named after the method they use.
const SignInActionPasskeyRegister = "passkey_register"

// SignInProof is what the person in front of the application's login
// submitted. All fields are optional; a password needs its identifier.
type SignInProof struct {
	Identifier string
	Password   string
	// Passkey is the browser's PublicKeyCredential JSON, the answer to the
	// ceremony the sign-in last asked for, whichever that was.
	Passkey []byte
}

// SignInInput is one call of the application's server.
type SignInInput struct {
	ProjectID string
	// Origin is the application's origin the login page runs on, already
	// matched against the project's origins. Passkeys are bound to it.
	Origin string
	Proof  SignInProof
}

// SignUpInput creates an account for a stranger. It differs from creating a
// user through the management API: the project's sign_up policy applies.
type SignUpInput struct {
	ProjectID string
	Origin    string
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
	// ClientIP is the visitor's address, passed on to the captcha provider.
	ClientIP string
}

// SignInAction is one thing the person can do next.
type SignInAction struct {
	// Type is [SignInMethodPassword], [SignInMethodPasskey] or
	// [SignInActionPasskeyRegister].
	Type string
	// Options is the WebAuthn ceremony the browser runs for a passkey. A
	// sign-up that only asked what to show has none for a new passkey yet,
	// because the ceremony names the account.
	Options json.RawMessage
}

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
	// Captcha is set for a sign-up that asked what to show.
	Captcha *SignUpCaptcha
	// Session is set when the sign-in is done.
	Session *domain.Session
}

// SignInService is the sign-in an application's own server makes: it draws
// the login itself and sends what the person typed. It adds no rule of its
// own over [AuthAttemptService]; it runs that service's steps in one call and
// answers what the person can do next. The runtime resolution on ctx names the
// release whose rules apply.
type SignInService interface {
	// Start begins a sign-in and applies the proof when there is one, so a
	// password sign-in without a second factor is this one call.
	Start(ctx context.Context, in SignInInput) (*SignInResult, error)
	// Verify applies a further proof to the sign-in in progress with this id.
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
	passwords PasswordGate
	signUps   *UserCreatePolicy
	pow       SignupProtection
	variables VariableService
	keys      KeyService
	turnstile *TurnstileVerifier
	root      domain.RootAccount
}

var _ SignInService = (*signInService)(nil)

// SignInDeps are the services a [SignInService] runs on.
type SignInDeps struct {
	DB        StatementPool
	Attempts  AuthAttemptService
	Sessions  SessionService
	Users     UserService
	Schemas   domain.JSONSchemaStore
	Hashers   ProjectHasherResolver
	Passwords PasswordGate
	SignUps   *UserCreatePolicy
	// ProofOfWork issues and checks the built-in captcha.
	ProofOfWork SignupProtection
	Variables   VariableService
	Keys        KeyService
	Turnstile   *TurnstileVerifier
	// Root is the deployment's root account, which no sign-in enrolls a
	// passkey for (ADR 098 §2).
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
		root:      deps.Root,
	}
}

func (s *signInService) Start(ctx context.Context, in SignInInput) (_ *SignInResult, err error) {
	ctx, end := startSpan(ctx, "SignInService.Start")
	defer end(&err)

	schemas, err := s.userSchemas(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	attempt, err := s.attempts.Create(ctx, CreateAuthAttemptInput{ProjectID: in.ProjectID})
	if err != nil {
		return nil, err
	}
	return s.prove(ctx, in, attempt, schemas)
}

func (s *signInService) Verify(ctx context.Context, id string, in SignInInput) (_ *SignInResult, err error) {
	ctx, end := startSpan(ctx, "SignInService.Verify")
	defer end(&err)

	schemas, err := s.userSchemas(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	attempt, err := s.attempts.GetByID(ctx, in.ProjectID, id)
	if err != nil {
		return nil, err
	}
	if attempt.Internal {
		// The carrier of a server-side ceremony, never a sign-in.
		return nil, domain.ErrAuthAttemptNotFound()
	}
	if attempt.IsExpired() {
		return nil, domain.ErrAuthAttemptInvalidState()
	}
	return s.prove(ctx, in, attempt, schemas)
}

func (s *signInService) SignUp(ctx context.Context, in SignUpInput) (_ *SignInResult, err error) {
	ctx, end := startSpan(ctx, "SignInService.SignUp")
	defer end(&err)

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
		return s.describeSignUp(ctx, in.ProjectID, origin, schema, captcha)
	}

	withPasskey := in.Password == "" && slices.Contains(schema.methods, SignInMethodPasskey)
	if withPasskey && !passkeysRunOn(origin) {
		return nil, domain.ErrOriginInvalid().WithMessage(passkeyOriginMessage)
	}
	if !withPasskey {
		if !slices.Contains(schema.methods, SignInMethodPassword) {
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
	attempt, err := s.solvedSignUp(ctx, in, captcha)
	if err != nil {
		return nil, err
	}
	if withPasskey {
		return s.signUpWithPasskey(ctx, in, attempt, schema, newUser)
	}

	factors := passwordSignUpFactors(userID)
	if err := s.checkSignUpFinishes(ctx, origin, attempt, factors); err != nil {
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
			factors:   factors,
		},
	)
	if err != nil {
		return nil, explainUserConflict(ctx, s.db.Statements(), newUser.CreateUser, err)
	}
	attempt, err = s.attempts.GetByID(ctx, in.ProjectID, attempt.ID)
	if err != nil {
		return nil, err
	}
	return s.advance(ctx, SignInInput{ProjectID: in.ProjectID, Origin: in.Origin}, attempt, schema.methods)
}

// passwordSignUpFactors are what a person holds who just signed up with a
// password.
func passwordSignUpFactors(userID string) []domain.AuthFactor {
	return []domain.AuthFactor{
		&domain.AuthFactorUser{UserID: userID},
		&domain.AuthFactorPassword{},
	}
}

// checkSignUpFinishes refuses a sign-up before its account exists when the
// project's rules ask for a passkey on top of these factors and the page cannot
// run one. The person could not finish there, and trying again would only tell
// them that their address is taken.
func (s *signInService) checkSignUpFinishes(ctx context.Context, origin *url.URL, attempt *domain.AuthAttempt, factors []domain.AuthFactor) error {
	if passkeysRunOn(origin) {
		return nil
	}
	signedUp := *attempt
	signedUp.Checks = slices.Clone(attempt.Checks)
	for _, factor := range factors {
		signedUp.SetCheck(factor)
	}
	if err := s.attempts.CheckRequirements(ctx, &signedUp, false); err != nil {
		return err
	}
	if signedUp.RequirementsUnmet {
		return domain.ErrOriginInvalid().WithMessage(passkeyOriginMessage)
	}
	return nil
}

// describeSignUp answers what a sign-up page has to show, before anybody
// entered anything. It refuses a page on which no sign-up can finish, so nobody
// fills in a form or solves a captcha there.
func (s *signInService) describeSignUp(ctx context.Context, projectID string, origin *url.URL, schema signInSchema, captcha string) (*SignInResult, error) {
	var actions []SignInAction
	for _, method := range schema.methods {
		if method == SignInMethodPasskey {
			if !passkeysRunOn(origin) {
				continue
			}
			method = SignInActionPasskeyRegister
		}
		actions = append(actions, SignInAction{Type: method})
	}
	if len(actions) == 0 {
		return nil, domain.ErrOriginInvalid().WithMessage(passkeyOriginMessage)
	}
	attempt, err := s.attempts.Create(ctx, CreateAuthAttemptInput{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	// Where no passkey runs, a password is the only action left.
	if err := s.checkSignUpFinishes(ctx, origin, attempt, passwordSignUpFactors("")); err != nil {
		return nil, err
	}
	result := &SignInResult{
		ID:        attempt.ID,
		ExpiresAt: attempt.ExpiresAt(),
		Actions:   actions,
		Captcha:   &SignUpCaptcha{Provider: captcha},
	}
	if captcha == domain.SignupGateProvider {
		// The attempt is new, so its budget of challenges is not used up.
		result.Captcha.Challenge, err = s.pow.Challenge(ctx, signUpChallengeState(attempt))
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to issue the captcha")
		}
	}
	return result, nil
}

// signUpAttempt is the attempt a sign-up continues, or a new one.
func (s *signInService) signUpAttempt(ctx context.Context, in SignUpInput) (*domain.AuthAttempt, error) {
	if in.AttemptID == "" {
		return s.attempts.Create(ctx, CreateAuthAttemptInput{ProjectID: in.ProjectID})
	}
	attempt, err := s.attempts.GetByID(ctx, in.ProjectID, in.AttemptID)
	if err != nil {
		return nil, err
	}
	if attempt.Internal {
		return nil, domain.ErrAuthAttemptNotFound()
	}
	if attempt.IsExpired() || attempt.IsHandedOff() || attempt.ResolvedUserID() != "" {
		return nil, domain.ErrAuthAttemptInvalidState()
	}
	return attempt, nil
}

// solvedSignUp is the attempt of a sign-up whose captcha is solved. A visitor
// who did not solve it leaves no new attempt behind.
func (s *signInService) solvedSignUp(ctx context.Context, in SignUpInput, captcha string) (*domain.AuthAttempt, error) {
	if in.AttemptID == "" {
		if err := s.solveCaptcha(ctx, in, nil, captcha); err != nil {
			return nil, err
		}
		return s.signUpAttempt(ctx, in)
	}
	attempt, err := s.signUpAttempt(ctx, in)
	if err != nil {
		return nil, err
	}
	return attempt, s.solveCaptcha(ctx, in, attempt, captcha)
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
	if !passkeysRunOn(origin) {
		return nil, domain.ErrOriginInvalid().WithMessage(passkeyOriginMessage)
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
		RPID:          passkeyRPID(ctx, origin),
		RPOrigins:     []url.URL{*origin},
		WaitingUser:   sealed,
	})
	if err != nil {
		return nil, err
	}
	return &SignInResult{ID: attempt.ID, ExpiresAt: attempt.ExpiresAt(), Actions: []SignInAction{action}}, nil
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
	allowed := allowedMethods(schemas)
	var err error
	switch proof := in.Proof; {
	case len(proof.Passkey) > 0:
		if !slices.Contains(allowed, SignInMethodPasskey) {
			return nil, domain.ErrSignInMethodNotAllowed()
		}
		// A new passkey is stored, and may create its account, before the
		// answer is worked out. The error stays out of err: the error analysis
		// unions every assignment to a variable.
		own, ownErr := s.provenMethods(ctx, attempt, allowed)
		if ownErr != nil {
			return nil, ownErr
		}
		if !slices.Contains(own, SignInMethodPasskey) {
			return nil, domain.ErrSignInRefused(nil)
		}
		attempt, err = s.provePasskey(ctx, attempt, proof.Passkey)
	case proof.Password != "":
		if !slices.Contains(allowed, SignInMethodPassword) {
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
	return s.advance(ctx, in, attempt, allowed)
}

// provePassword checks the password of the person the identifier names, or of
// the one an earlier check, a passkey, proved.
func (s *signInService) provePassword(ctx context.Context, attempt *domain.AuthAttempt, proof SignInProof, schemas []signInSchema) (*domain.AuthAttempt, error) {
	proven := attempt.IsCompleted() || attempt.RequirementsUnmet
	owner := &passwordOwner{userID: attempt.ResolvedUserID()}
	var err error
	switch {
	case proof.Identifier != "":
		owner, err = s.ownerOf(ctx, attempt.ProjectID, proof.Identifier, schemas)
	case proven:
		var own []string
		own, err = s.ownMethods(ctx, attempt, allowedMethods(schemas))
		owner.refused = !slices.Contains(own, SignInMethodPassword)
	default:
		return nil, domain.ErrRequestInvalid().WithMessage("a password needs the identifier it belongs to")
	}
	if err != nil {
		return nil, err
	}
	if !proven {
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
		if !slices.Contains(schema.methods, SignInMethodPassword) {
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
func (s *signInService) advance(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, allowed []string) (*SignInResult, error) {
	if err := s.attempts.CheckRequirements(ctx, attempt, false); err != nil {
		return nil, err
	}
	allowed, err := s.provenMethods(ctx, attempt, allowed)
	if err != nil {
		return nil, err
	}
	// Only a verified passkey says whose it is, so what the person's own
	// schema turned off is refused here, and again on every later call.
	for _, check := range []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey, domain.AuthCheckTypePasskeyRegistration} {
		if _, held := attempt.FactorByType(check); held && !slices.Contains(allowed, signInMethod(check)) {
			return nil, domain.ErrSignInRefused(nil)
		}
	}
	result := &SignInResult{ID: attempt.ID, ExpiresAt: attempt.ExpiresAt()}
	if attempt.IsCompleted() {
		handedOff, err := s.attempts.Handoff(ctx, HandoffInput{ProjectID: attempt.ProjectID, AttemptID: attempt.ID})
		if err != nil {
			return nil, err
		}
		result.Session, err = s.sessions.Exchange(ctx, ExchangeInput{ProjectID: attempt.ProjectID, HandoffToken: handedOff.HandoffToken.Plain()})
		return result, err
	}

	if sealed := attempt.WaitingUser(); sealed != "" {
		if !slices.Contains(allowed, SignInMethodPasskey) {
			return nil, domain.ErrSignInRefused(nil)
		}
		user, err := s.openWaitingUser(ctx, sealed)
		if err != nil {
			return nil, err
		}
		return s.askNewPasskey(ctx, in.Origin, attempt, user)
	}

	origin, err := url.Parse(in.Origin)
	if err != nil {
		return nil, domain.ErrOriginInvalid().WithParent(err)
	}
	// Before a first check the person has proven nothing, so the answer is
	// the same for everyone.
	methods := allowed
	var ceremony Challenge = PasskeyChallenge{RPID: passkeyRPID(ctx, origin), RPOrigins: []url.URL{*origin}}
	if attempt.RequirementsUnmet {
		completing, err := s.attempts.ListCompletingMethods(ctx, attempt)
		if err != nil {
			return nil, err
		}
		methods = nil
		for _, check := range completing {
			if method := signInMethod(check); slices.Contains(allowed, method) {
				methods = append(methods, method)
			}
		}
		if len(methods) == 0 {
			if s.root.Is(attempt.ProjectID, attempt.ResolvedUserID()) {
				// Only the deployment's configuration gives this account a way
				// to sign in. Whoever has its password must not add one.
				return nil, domain.ErrUserRootProtected()
			}
			// Nothing the person has set up is enough: they set up a passkey
			// now, which counts for this sign-in.
			methods = []string{SignInMethodPasskey}
			ceremony = PasskeyRegistrationChallenge{RPID: passkeyRPID(ctx, origin), RPOrigins: []url.URL{*origin}}
		}
	}
	for _, method := range methods {
		action := SignInAction{Type: method}
		if method == SignInMethodPasskey {
			if !passkeysRunOn(origin) {
				continue
			}
			if action, err = s.passkeyCeremony(ctx, attempt, ceremony); err != nil {
				return nil, err
			}
		}
		result.Actions = append(result.Actions, action)
	}
	if len(result.Actions) == 0 {
		return nil, domain.ErrOriginInvalid().WithMessage(passkeyOriginMessage)
	}
	return result, nil
}

const passkeyOriginMessage = "origin: browsers run passkeys on localhost or on a domain name with HTTPS, not on an IP address and not over plain HTTP"

// passkeyRPID is the domain a passkey made or used on the origin belongs to: the
// project's passkey domain where it covers the origin, else the origin's host.
func passkeyRPID(ctx context.Context, origin *url.URL) string {
	var project *domain.Project
	if resolution := RuntimeResolutionFromContext(ctx); resolution != nil {
		project = resolution.Project
	}
	return project.PasskeyRPID(origin.Hostname())
}

// passkeysRunOn reports whether browsers run passkeys on the origin. They bind
// one to a domain name, never to an IP address, and offer them only to a page
// they consider secure: one with HTTPS, or one on the local machine.
func passkeysRunOn(origin *url.URL) bool {
	if net.ParseIP(origin.Hostname()) != nil {
		return false
	}
	return origin.Scheme == "https" || domain.IsLoopbackOrigin(origin.String())
}

// passkeyCeremony issues the challenge and answers the action that runs it.
func (s *signInService) passkeyCeremony(ctx context.Context, attempt *domain.AuthAttempt, challenge Challenge) (SignInAction, error) {
	issued, err := s.attempts.IssueChallenge(ctx, IssueChallengeInput{ProjectID: attempt.ProjectID, AttemptID: attempt.ID, Challenge: challenge})
	if err != nil {
		return SignInAction{}, err
	}
	check, _ := issued.ChallengeByType(challenge.ChallengeCheckType())
	var options []byte
	action := SignInMethodPasskey
	switch check := check.(type) {
	case *domain.AuthChallengePasskey:
		options, err = domain.BuildPasskeyRequestOptions(check)
	case *domain.AuthChallengePasskeyRegistration:
		action = SignInActionPasskeyRegister
		options, err = domain.BuildPasskeyCreationOptions(check)
	default:
		err = errors.New("passkey challenge missing after issue")
	}
	if err != nil {
		return SignInAction{}, domain.ErrInternal(err).WithMessage("failed to build the passkey options")
	}
	return SignInAction{Type: action, Options: options}, nil
}

// signUpChallengeState names the attempt as the one the built-in captcha
// belongs to, where a flow names itself.
func signUpChallengeState(attempt *domain.AuthAttempt) *flowengine.State {
	return &flowengine.State{ProjectID: attempt.ProjectID, ID: attempt.ID}
}

// solveCaptcha has the provider the project's sign_up policy names check the
// captcha, and lets the policy decide on the solved one. The attempt is nil
// for a sign-up that did not ask what to show first.
func (s *signInService) solveCaptcha(ctx context.Context, in SignUpInput, attempt *domain.AuthAttempt, captcha string) error {
	switch captcha {
	case domain.SignupGateProvider:
		if attempt == nil {
			return domain.ErrSignUpCaptchaRefused(errors.New("no attempt_id")).
				WithMessage("The captcha was not solved. Call createSignUp without attributes first, and send its attempt_id with the solved challenge.")
		}
		return signUpProofError(s.pow.Consume(ctx, signUpChallengeState(attempt), in.Captcha))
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
	case errors.Is(err, domain.ErrFlowProofInvalid()), errors.Is(err, domain.ErrFlowRateLimited()):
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
	if err := s.turnstile.Verify(ctx, secret, in.Captcha, in.ClientIP); err != nil {
		return err
	}
	return signUpProofError(s.signUps.CheckSolved(ctx, in.ProjectID, ChallengeTurnstile))
}

// signInSchema is a user schema the live release pins.
type signInSchema struct {
	// name is the schema's objectType, the handle a release pins it by.
	name    string
	id      string
	methods []string
}

// userSchemas are the live release's schemas that let a person sign in. A
// release without one lets nobody in, whatever page asks.
func (s *signInService) userSchemas(ctx context.Context, projectID string) ([]signInSchema, error) {
	resolution := RuntimeResolutionFromContext(ctx)
	if resolution == nil || resolution.Release == nil {
		return nil, domain.ErrReleaseNotDeployed(nil)
	}
	var schemas []signInSchema
	for name, pin := range resolution.Release.Pins(domain.ReleasePointerKindSchema) {
		schema, err := s.schemas.GetJSONSchemaByID(ctx, projectID, pin.RevisionID)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read a user schema the release pins")
		}
		document, err := schema.Document()
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to parse a user schema the release pins")
		}
		enabled, err := domain.NewSchemaReader(document).AuthMethods()
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the sign-in methods of a user schema")
		}
		found := signInSchema{name: name, id: pin.RevisionID}
		for _, method := range []string{SignInMethodPassword, SignInMethodPasskey} {
			if enabled.IsEnabled(method) {
				found.methods = append(found.methods, method)
			}
		}
		if len(found.methods) > 0 {
			schemas = append(schemas, found)
		}
	}
	if len(schemas) == 0 {
		return nil, domain.ErrSignInMethodNotAllowed().WithMessage("No user schema of the project enables password or passkey in x-auth-methods.")
	}
	return schemas, nil
}

// allowedMethods are the methods any user schema enables, in a fixed order.
func allowedMethods(schemas []signInSchema) []string {
	var allowed []string
	for _, method := range []string{SignInMethodPassword, SignInMethodPasskey} {
		if slices.ContainsFunc(schemas, func(schema signInSchema) bool { return slices.Contains(schema.methods, method) }) {
			allowed = append(allowed, method)
		}
	}
	return allowed
}

// provenMethods narrows allowed to what the user schema behind the attempt
// enables: the one of the account that waits for its passkey, or of the person a
// check proved. A login name alone proves nothing, and narrowing on it would
// tell a stranger that somebody has it.
func (s *signInService) provenMethods(ctx context.Context, attempt *domain.AuthAttempt, allowed []string) ([]string, error) {
	if sealed := attempt.WaitingUser(); sealed != "" {
		user, err := s.openWaitingUser(ctx, sealed)
		if err != nil {
			return nil, err
		}
		return s.schemaMethods(ctx, attempt.ProjectID, user.SchemaURL, allowed)
	}
	if !attempt.IsCompleted() && !attempt.RequirementsUnmet {
		return allowed, nil
	}
	return s.ownMethods(ctx, attempt, allowed)
}

// ownMethods narrows allowed to what the person's own user schema enables, once
// the attempt knows who they are: another schema of the project may enable a
// method theirs turned off.
func (s *signInService) ownMethods(ctx context.Context, attempt *domain.AuthAttempt, allowed []string) ([]string, error) {
	userID := attempt.ResolvedUserID()
	if userID == "" {
		return allowed, nil
	}
	user, err := activeUser(ctx, s.db.Statements(), attempt.ProjectID, userID)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to get the user who signs in")
	}
	if user == nil {
		return nil, domain.ErrSignInRefused(nil)
	}
	return s.schemaMethods(ctx, attempt.ProjectID, user.SchemaURL, allowed)
}

// schemaMethods narrows allowed to what one user schema enables, as the release
// that serves the request has it.
func (s *signInService) schemaMethods(ctx context.Context, projectID, schemaURL string, allowed []string) ([]string, error) {
	enabled, err := pinnedSignInMethods(ctx, s.db.Statements(), projectID, schemaURL)
	if err != nil {
		return nil, err
	}
	if enabled.Unpinned {
		// What another schema enables says nothing about the users of one that
		// was taken out of the configuration.
		return nil, nil
	}
	var own []string
	for _, method := range allowed {
		if (method == SignInMethodPassword && enabled.Password) || (method == SignInMethodPasskey && enabled.Passkey) {
			own = append(own, method)
		}
	}
	return own, nil
}

func chooseUserSchema(schemas []signInSchema, name string) (signInSchema, error) {
	if name == "" && len(schemas) == 1 {
		return schemas[0], nil
	}
	for _, schema := range schemas {
		if schema.name == name {
			return schema, nil
		}
	}
	return signInSchema{}, domain.ErrUserInvalid().WithMessage("schema must name one of the project's user schemas")
}

func signInMethod(check domain.AuthCheckType) string {
	if check == domain.AuthCheckTypePasskey || check == domain.AuthCheckTypePasskeyRegistration {
		return SignInMethodPasskey
	}
	return SignInMethodPassword
}
