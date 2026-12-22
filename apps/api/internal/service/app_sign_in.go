package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The methods a sign-in names to the application.
const (
	SignInMethodPassword = "password"
	SignInMethodPasskey  = "passkey"
)

// What the browser does with [SignInPasskey.Options].
const (
	SignInPasskeyGet    = "get"
	SignInPasskeyCreate = "create"
)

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
	Schema     string
	Attributes map[string]any
	Password   string
	// Captcha is the token of the widget the application showed.
	Captcha string
	// ClientIP is the visitor's address, passed on to the captcha provider.
	ClientIP string
}

// SignInPasskey is a WebAuthn ceremony that can take the sign-in further.
type SignInPasskey struct {
	Action  string
	Options json.RawMessage
}

// SignInResult is where a sign-in stands. The application shows what is
// Missing, or, before the first proof, any of the Allowed methods.
type SignInResult struct {
	ID        string
	ExpiresAt time.Time
	// Allowed are the methods the project's user schema enables. It is the
	// same for everyone: nothing here depends on who is signing in.
	Allowed []string
	// Missing are the methods that finish the sign-in, set only once a first
	// check of the person succeeded.
	Missing []string
	Passkey *SignInPasskey
	// Session is set when the sign-in is done.
	Session *domain.Session
}

// SignInService is the sign-in an application's own server makes: it draws
// the login itself and sends what the person typed. It adds no rule of its
// own over [AuthAttemptService]; it runs that service's steps in one call and
// answers what is still missing. The runtime resolution on ctx names the
// release whose rules apply.
type SignInService interface {
	// Start begins a sign-in and applies the proof when there is one, so a
	// password sign-in without a second factor is this one call.
	Start(ctx context.Context, in SignInInput) (*SignInResult, error)
	// Verify applies a further proof to the sign-in in progress with this id.
	Verify(ctx context.Context, id string, in SignInInput) (*SignInResult, error)
	// SignUp creates the account and signs its owner in. The cheap checks
	// come before the captcha token is spent, and the token before the
	// password is hashed.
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
	variables VariableService
	keys      KeyService
	turnstile *TurnstileVerifier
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
	Variables VariableService
	Keys      KeyService
	Turnstile *TurnstileVerifier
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
		variables: deps.Variables,
		keys:      deps.Keys,
		turnstile: deps.Turnstile,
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
	return s.prove(ctx, in, attempt, allowedMethods(schemas))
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
	return s.prove(ctx, in, attempt, allowedMethods(schemas))
}

func (s *signInService) SignUp(ctx context.Context, in SignUpInput) (_ *SignInResult, err error) {
	ctx, end := startSpan(ctx, "SignInService.SignUp")
	defer end(&err)

	challenge, err := s.signUps.OpenChallenge(ctx, in.ProjectID)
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
	if !slices.Contains(schema.methods, SignInMethodPassword) {
		return nil, domain.ErrSignInMethodNotAllowed()
	}
	if _, err := s.passwords.CheckPassword(ctx, SetPasswordInput{ProjectID: in.ProjectID, Password: in.Password, EarlyCheck: true}); err != nil {
		return nil, err
	}
	if err := s.solveCaptcha(ctx, in, challenge); err != nil {
		return nil, err
	}

	attempt, err := s.attempts.Create(ctx, CreateAuthAttemptInput{ProjectID: in.ProjectID})
	if err != nil {
		return nil, err
	}
	userID, err := s.db.Statements().NewManagedID(string(domain.PrefixUser))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to mint a user id")
	}
	// One transaction: an account never exists without its password, and the
	// sign-in holds the password its owner just chose.
	err = s.users.ApplyActions(ctx,
		NewCreateUserAction(CreateUserInput{
			ProjectID:  in.ProjectID,
			SchemaURL:  schema.id,
			Attributes: in.Attributes,
			ID:         userID,
		}, s.schemas),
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
		if unique, ok := errors.AsType[*database.UniqueError](err); ok {
			emitUserCreateFailedBestEffort(ctx, s.db.Statements(), in.ProjectID, unique)
		}
		return nil, err
	}
	attempt, err = s.attempts.GetByID(ctx, in.ProjectID, attempt.ID)
	if err != nil {
		return nil, err
	}
	return s.advance(ctx, SignInInput{ProjectID: in.ProjectID, Origin: in.Origin}, attempt, allowedMethods(schemas))
}

// prove checks the proof against the attempt and answers where that leaves
// the sign-in.
func (s *signInService) prove(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, allowed []string) (*SignInResult, error) {
	var err error
	switch proof := in.Proof; {
	case len(proof.Passkey) > 0:
		if !slices.Contains(allowed, SignInMethodPasskey) {
			return nil, domain.ErrSignInMethodNotAllowed()
		}
		attempt, err = s.provePasskey(ctx, attempt, proof.Passkey)
	case proof.Password != "":
		if !slices.Contains(allowed, SignInMethodPassword) {
			return nil, domain.ErrSignInMethodNotAllowed()
		}
		attempt, err = s.provePassword(ctx, attempt, proof)
	}
	if errors.Is(err, domain.ErrAuthAttemptProofRejected(nil)) {
		return nil, domain.ErrSignInRefused(err)
	}
	if err != nil {
		return nil, err
	}
	return s.advance(ctx, in, attempt, allowed)
}

func (s *signInService) provePassword(ctx context.Context, attempt *domain.AuthAttempt, proof SignInProof) (*domain.AuthAttempt, error) {
	if proof.Identifier == "" {
		return nil, domain.ErrRequestInvalid().WithMessage("a password needs the identifier it belongs to")
	}
	attempt, err := s.answer(ctx, attempt, UserChallenge{}, UserProof{LoginName: proof.Identifier})
	if errors.Is(err, domain.ErrAuthAttemptProofRejected(nil)) {
		// Spend what checking a password costs, so the time to answer does
		// not tell an unknown identifier from a wrong password.
		if hasher, hashErr := s.hashers.HasherForProject(ctx, attempt.ProjectID); hashErr == nil {
			_, _ = hasher.Hash(ctx, proof.Password)
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, attempt, PasswordChallenge{}, PasswordProof{Password: proof.Password})
}

// provePasskey answers the ceremony the sign-in last asked for: a passkey the
// person has, or the one they were asked to set up.
func (s *signInService) provePasskey(ctx context.Context, attempt *domain.AuthAttempt, credential []byte) (*domain.AuthAttempt, error) {
	var proof Proof = PasskeyProof{AssertionResponse: credential}
	challenge, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskey)
	if !ok {
		proof = PasskeyRegistrationProof{AttestationResponse: credential}
		challenge, ok = attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
	}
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
// otherwise answers what is missing with the ceremony that provides it.
func (s *signInService) advance(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, allowed []string) (*SignInResult, error) {
	if err := s.attempts.CheckRequirements(ctx, attempt, false); err != nil {
		return nil, err
	}
	result := &SignInResult{ID: attempt.ID, ExpiresAt: attempt.ExpiresAt(), Allowed: allowed}
	if attempt.IsCompleted() {
		handedOff, err := s.attempts.Handoff(ctx, HandoffInput{ProjectID: attempt.ProjectID, AttemptID: attempt.ID})
		if err != nil {
			return nil, err
		}
		result.Session, err = s.sessions.Exchange(ctx, ExchangeInput{ProjectID: attempt.ProjectID, HandoffToken: handedOff.HandoffToken.Plain()})
		return result, err
	}

	origin, err := url.Parse(in.Origin)
	if err != nil {
		return nil, domain.ErrOriginInvalid().WithParent(err)
	}
	// Before a first check the person has proven nothing, so the answer is
	// the same for everyone.
	action := SignInPasskeyGet
	if attempt.RequirementsUnmet {
		methods, err := s.attempts.ListCompletingMethods(ctx, attempt)
		if err != nil {
			return nil, err
		}
		for _, method := range methods {
			result.Missing = append(result.Missing, signInMethod(method))
		}
		if len(result.Missing) == 0 {
			// Nothing the person has set up is enough: they set up a passkey
			// now, which counts for this sign-in.
			result.Missing = []string{SignInMethodPasskey}
			action = SignInPasskeyCreate
		}
		if !slices.Contains(result.Missing, SignInMethodPasskey) {
			return result, nil
		}
	}
	if !slices.Contains(allowed, SignInMethodPasskey) {
		return result, nil
	}
	result.Passkey, err = s.passkeyCeremony(ctx, attempt, action, *origin)
	return result, err
}

func (s *signInService) passkeyCeremony(ctx context.Context, attempt *domain.AuthAttempt, action string, origin url.URL) (*SignInPasskey, error) {
	var challenge Challenge = PasskeyChallenge{RPID: origin.Hostname(), RPOrigins: []url.URL{origin}}
	if action == SignInPasskeyCreate {
		challenge = PasskeyRegistrationChallenge{RPID: origin.Hostname(), RPOrigins: []url.URL{origin}}
	}
	issued, err := s.attempts.IssueChallenge(ctx, IssueChallengeInput{ProjectID: attempt.ProjectID, AttemptID: attempt.ID, Challenge: challenge})
	if err != nil {
		return nil, err
	}
	check, _ := issued.ChallengeByType(challenge.ChallengeCheckType())
	var options []byte
	switch check := check.(type) {
	case *domain.AuthChallengePasskey:
		options, err = domain.BuildPasskeyRequestOptions(check)
	case *domain.AuthChallengePasskeyRegistration:
		options, err = domain.BuildPasskeyCreationOptions(check)
	default:
		err = errors.New("passkey challenge missing after issue")
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to build the passkey options")
	}
	return &SignInPasskey{Action: action, Options: options}, nil
}

// solveCaptcha has the provider of the project's sign_up policy check the
// token, then lets the policy decide on the solved challenge.
func (s *signInService) solveCaptcha(ctx context.Context, in SignUpInput, challenge string) error {
	if challenge != ChallengeTurnstile {
		return domain.ErrSignUpCaptchaNotConfigured().WithMessage("The project's sign_up policy asks for the challenge " + challenge + ", which this call cannot check. Set it to " + ChallengeTurnstile + ".")
	}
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
	return s.signUps.CheckSolved(ctx, in.ProjectID, challenge)
}

// signInSchema is a user schema the live release pins.
type signInSchema struct {
	// name is the schema's objectType, the handle a release pins it by.
	name    string
	id      string
	methods []string
}

// userSchemas are the live release's schemas that let a person sign in.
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
	if check == domain.AuthCheckTypePasskey {
		return SignInMethodPasskey
	}
	return SignInMethodPassword
}
