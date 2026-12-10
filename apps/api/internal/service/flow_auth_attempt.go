package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	slogctx "github.com/veqryn/slog-context"

	"github.com/zitadel/nextgen/internal/email"
	"github.com/zitadel/nextgen/internal/storage/database"

	"github.com/zitadel/nextgen/internal/domain"

	"github.com/zitadel/nextgen/internal/flowengine"
)

// FlowAuthAttempts implements [flowengine.AuthAttemptService] over the
// broader [AuthAttemptService]. Each Submit* collapses the underlying
// issue-then-verify cycle so the state machine never deals with challenge IDs.
type FlowAuthAttempts struct {
	attempts AuthAttemptService
	// db backs the reads that only inspect the attempt.
	db StatementPool
	// schemaStore backs the create-user action a provisional passkey
	// registration applies inside its verify transaction.
	schemaStore domain.JSONSchemaStore
	// protection spends the sign-up proof a provisional passkey registration
	// needs before it creates its user, as a password sign-up does.
	protection SignupProtection
	// keys decrypts the users' authenticator secrets.
	keys KeyService
	// mailer sends email codes; nil sends none, and an email code challenge
	// is then blind.
	mailer *Mailer
}

func NewFlowAuthAttempts(attempts AuthAttemptService, db StatementPool, schemaStore domain.JSONSchemaStore, protection SignupProtection, keys KeyService, mailer *Mailer) *FlowAuthAttempts {
	return &FlowAuthAttempts{attempts: attempts, db: db, schemaStore: schemaStore, protection: protection, keys: keys, mailer: mailer}
}

var _ flowengine.AuthAttemptService = (*FlowAuthAttempts)(nil)

func (a *FlowAuthAttempts) Start(ctx context.Context, in flowengine.CreateAttemptInput) (string, error) {
	attempt, err := a.attempts.Create(ctx, CreateAuthAttemptInput{
		ProjectID:      in.ProjectID,
		SessionID:      in.SessionID,
		RequiredChecks: in.RequiredChecks,
		FlowID:         in.FlowID,
	})
	if err != nil {
		return "", err
	}
	return attempt.ID, nil
}

func (a *FlowAuthAttempts) Usable(ctx context.Context, projectID, attemptID string) (bool, error) {
	attempt, err := a.db.Statements().GetAuthAttemptByID(ctx, projectID, attemptID)
	if err != nil {
		return false, fmt.Errorf("flow auth attempts: read auth attempt: %w", err)
	}
	return !attempt.IsExpired() && !attempt.IsHandedOff(), nil
}

func (a *FlowAuthAttempts) Completed(ctx context.Context, projectID, attemptID string) (bool, error) {
	attempt, err := a.db.Statements().GetAuthAttemptByID(ctx, projectID, attemptID)
	if err != nil {
		return false, fmt.Errorf("flow auth attempts: read auth attempt: %w", err)
	}
	return !attempt.IsExpired() && !attempt.IsHandedOff() && attempt.IsCompleted(), nil
}

func (a *FlowAuthAttempts) SubmitIdentifier(ctx context.Context, in flowengine.SubmitIdentifierInput) (string, error) {
	challengeID, err := a.issueChallengeID(ctx, in.ProjectID, in.AttemptID, UserChallenge{}, domain.AuthCheckTypeUser)
	if err != nil {
		return "", err
	}
	attempt, err := a.attempts.VerifyProof(ctx, VerifyProofInput{
		ProjectID:   in.ProjectID,
		AttemptID:   in.AttemptID,
		ChallengeID: challengeID,
		Proof: UserProof{
			AttributeName: in.AttributeName,
			LoginName:     in.Value,
			UserSchemaURL: in.UserSchemaURL,
			Register:      in.Register,
		},
	})
	if err != nil {
		return "", err
	}
	factor, ok := domain.CheckAs[*domain.AuthFactorUser](attempt, domain.AuthCheckTypeUser)
	if !ok {
		return "", fmt.Errorf("flow auth attempts: user factor missing after verify")
	}
	return factor.UserID, nil
}

func (a *FlowAuthAttempts) Handoff(ctx context.Context, in flowengine.HandoffInput) (flowengine.HandoffOutput, error) {
	attempt, err := a.attempts.Handoff(ctx, HandoffInput{
		ProjectID: in.ProjectID,
		AttemptID: in.AttemptID,
	})
	if err != nil {
		return flowengine.HandoffOutput{}, err
	}
	if attempt.HandoffToken == nil {
		return flowengine.HandoffOutput{}, fmt.Errorf("flow auth attempts: handoff token missing after handoff")
	}
	return flowengine.HandoffOutput{
		Token:     attempt.HandoffToken.Plain(),
		ExpiresAt: attempt.HandoffToken.ExpiresAt(attempt.HandedOffAt),
	}, nil
}

func (a *FlowAuthAttempts) SubmitPassword(ctx context.Context, in flowengine.SubmitPasswordInput) error {
	challengeID, err := a.issueChallengeID(ctx, in.ProjectID, in.AttemptID, PasswordChallenge{}, domain.AuthCheckTypePassword)
	if err != nil {
		return err
	}
	_, err = a.attempts.VerifyProof(ctx, VerifyProofInput{
		ProjectID:   in.ProjectID,
		AttemptID:   in.AttemptID,
		ChallengeID: challengeID,
		Proof:       PasswordProof{Password: in.Plain},
	})
	return err
}

func (a *FlowAuthAttempts) issueChallengeID(ctx context.Context, projectID, attemptID string, challenge Challenge, typ domain.AuthCheckType) (string, error) {
	attempt, err := a.attempts.IssueChallenge(ctx, IssueChallengeInput{
		ProjectID: projectID,
		AttemptID: attemptID,
		Challenge: challenge,
	})
	if err != nil {
		return "", err
	}
	ch, ok := attempt.ChallengeByType(typ)
	if !ok {
		return "", fmt.Errorf("flow auth attempts: challenge %d missing after issue", typ)
	}
	return ch.GetID(), nil
}

// IssueChallenge issues the challenge its params describe and returns its id
// plus the options the client runs the ceremony with. Unlike the Submit*
// methods it does not verify — the proof arrives on a later submit (see
// [FlowAuthAttempts.VerifyChallenge]).
func (a *FlowAuthAttempts) IssueChallenge(ctx context.Context, in flowengine.IssueChallengeInput) (flowengine.IssuedChallenge, error) {
	switch params := in.Params.(type) {
	case flowengine.PasskeyChallengeParams:
		return a.issuePasskeyChallenge(ctx, in, params)
	case flowengine.PasskeyRegistrationChallengeParams:
		return a.issuePasskeyRegistrationChallenge(ctx, in, params)
	case flowengine.EmailCodeChallengeParams:
		return a.issueEmailCode(ctx, in, params)
	case flowengine.TOTPChallengeParams:
		return a.issueTOTP(ctx, in)
	default:
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: unsupported challenge params %T", in.Params)
	}
}

// VerifyChallenge verifies the proof against the challenge identified by
// ChallengeID, by the check it was issued as.
func (a *FlowAuthAttempts) VerifyChallenge(ctx context.Context, in flowengine.VerifyChallengeInput) (string, error) {
	switch in.Check {
	case domain.AuthCheckTypePasskey:
		return a.verifyPasskey(ctx, in)
	case domain.AuthCheckTypePasskeyRegistration:
		return "", a.verifyPasskeyRegistration(ctx, in)
	case domain.AuthCheckTypeEmailCode:
		return a.verifyEmailCode(ctx, in)
	case domain.AuthCheckTypeTOTP:
		return a.verifyTOTP(ctx, in)
	default:
		return "", fmt.Errorf("flow auth attempts: unsupported challenge check %s", in.Check)
	}
}

// issuePasskeyChallenge issues a WebAuthn assertion challenge; its options are
// the PublicKeyCredentialRequestOptions the browser hands to
// navigator.credentials.get().
func (a *FlowAuthAttempts) issuePasskeyChallenge(ctx context.Context, in flowengine.IssueChallengeInput, params flowengine.PasskeyChallengeParams) (flowengine.IssuedChallenge, error) {
	origins, err := parseOrigins(params.RPOrigins)
	if err != nil {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: %w", err)
	}

	attempt, err := a.attempts.IssueChallenge(ctx, IssueChallengeInput{
		ProjectID: in.ProjectID,
		AttemptID: in.AttemptID,
		Challenge: PasskeyChallenge{
			UserVerification: params.UserVerification,
			RPID:             params.RPID,
			RPOrigins:        origins,
		},
	})
	if err != nil {
		return flowengine.IssuedChallenge{}, err
	}

	ch, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskey)
	if !ok {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: passkey challenge missing after issue")
	}
	passkeyCh, ok := ch.(*domain.AuthChallengePasskey)
	if !ok {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: unexpected passkey challenge type %T", ch)
	}
	options, err := domain.BuildPasskeyRequestOptions(passkeyCh)
	if err != nil {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: build passkey options: %w", err)
	}
	return flowengine.IssuedChallenge{ChallengeID: ch.GetID(), Options: options}, nil
}

// verifyPasskey verifies the assertion and returns the authenticated user id
// (resolved from the assertion for a discoverable login, or the
// already-pinned user otherwise).
func (a *FlowAuthAttempts) verifyPasskey(ctx context.Context, in flowengine.VerifyChallengeInput) (string, error) {
	attempt, err := a.attempts.VerifyProof(ctx, VerifyProofInput{
		ProjectID:   in.ProjectID,
		AttemptID:   in.AttemptID,
		ChallengeID: in.ChallengeID,
		Proof:       PasskeyProof{AssertionResponse: in.Proof},
	})
	if err != nil {
		return "", err
	}
	factor, ok := domain.CheckAs[*domain.AuthFactorUser](attempt, domain.AuthCheckTypeUser)
	if !ok {
		return "", fmt.Errorf("flow auth attempts: user factor missing after passkey verify")
	}
	return factor.UserID, nil
}

// issuePasskeyRegistrationChallenge issues a WebAuthn registration challenge;
// it returns the (possibly minted) user handle, and its options are the
// PublicKeyCredentialCreationOptions the browser hands to
// navigator.credentials.create().
func (a *FlowAuthAttempts) issuePasskeyRegistrationChallenge(ctx context.Context, in flowengine.IssueChallengeInput, params flowengine.PasskeyRegistrationChallengeParams) (flowengine.IssuedChallenge, error) {
	origins, err := parseOrigins(params.RPOrigins)
	if err != nil {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: %w", err)
	}

	attempt, err := a.attempts.IssueChallenge(ctx, IssueChallengeInput{
		ProjectID: in.ProjectID,
		AttemptID: in.AttemptID,
		Challenge: PasskeyRegistrationChallenge{
			UserID:      params.UserID,
			Username:    params.Username,
			DisplayName: params.DisplayName,
			RPID:        params.RPID,
			RPOrigins:   origins,
		},
	})
	if err != nil {
		return flowengine.IssuedChallenge{}, err
	}

	ch, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
	if !ok {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: registration challenge missing after issue")
	}
	registrationCh, ok := ch.(*domain.AuthChallengePasskeyRegistration)
	if !ok {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: unexpected registration challenge type %T", ch)
	}
	options, err := domain.BuildPasskeyCreationOptions(registrationCh)
	if err != nil {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: build creation options: %w", err)
	}
	return flowengine.IssuedChallenge{
		ChallengeID: ch.GetID(),
		UserID:      registrationCh.UserID,
		Options:     options,
		Provisional: registrationCh.Provisional,
	}, nil
}

// verifyPasskeyRegistration verifies the attestation. The create-user factory
// rides along; the attempt service invokes it with the persisted challenge's
// authoritative user handle, and only when that challenge is provisional.
// That makes it a sign-up, so the factory spends the flow's sign-up proof
// before it builds the user.
func (a *FlowAuthAttempts) verifyPasskeyRegistration(ctx context.Context, in flowengine.VerifyChallengeInput) error {
	_, err := a.attempts.VerifyProof(ctx, VerifyProofInput{
		ProjectID:   in.ProjectID,
		AttemptID:   in.AttemptID,
		ChallengeID: in.ChallengeID,
		Proof: PasskeyRegistrationProof{
			AttestationResponse: in.Proof,
			CreateUser: func(ctx context.Context, userID string) ([]UserAction, error) {
				// Spent once, before the user exists: a registration that
				// fails after this still costs the proof, as a password
				// sign-up's does.
				signUp := in.SignUp
				if a.protection == nil || signUp == nil || signUp.State == nil || signUp.State.ProjectID != in.ProjectID {
					return nil, domain.ErrFlowIntegrity()
				}
				if err := a.protection.Consume(ctx, signUp.State, signUp.GateProofs[domain.SignupGate]); err != nil {
					return nil, err
				}
				return []UserAction{NewCreateUserAction(
					CreateUserInput{
						ProjectID:  in.ProjectID,
						SchemaURL:  signUp.UserSchemaURL,
						Attributes: signUp.UserAttributes,
						ID:         userID,
					},
					a.schemaStore,
				)}, nil
			},
		},
	})
	return err
}

// codeOptions is what the client shows beside a code field: how many digits
// to ask for, how long the code lasts, and when another can be asked for.
// An authenticator code has no expiry or resend.
type codeOptions struct {
	Digits             int `json:"digits"`
	ExpiresInSeconds   int `json:"expires_in,omitempty"`
	ResendAfterSeconds int `json:"resend_after,omitempty"`
}

// issueEmailCode issues an email code and mails it. Verification goes to the
// user's email attribute; recovery only to the address the user verified,
// and only while it is still their email (ADR 097 §4.4). A user without such
// an address gets a blind challenge, as an unknown one does, so the step
// says nothing about the account.
func (a *FlowAuthAttempts) issueEmailCode(ctx context.Context, in flowengine.IssueChallengeInput, params flowengine.EmailCodeChallengeParams) (flowengine.IssuedChallenge, error) {
	started := time.Now()
	var address, code string
	if params.UserID != "" && a.mailer != nil {
		var err error
		address, err = a.emailCodeAddress(ctx, in.ProjectID, params)
		if err != nil {
			return flowengine.IssuedChallenge{}, err
		}
		if address != "" {
			if code, err = domain.NewEmailCode(); err != nil {
				return flowengine.IssuedChallenge{}, domain.ErrInternal(err)
			}
		}
	}
	attempt, err := a.attempts.IssueChallenge(ctx, IssueChallengeInput{
		ProjectID: in.ProjectID,
		AttemptID: in.AttemptID,
		Challenge: EmailCodeChallenge{UserID: params.UserID, Purpose: params.Purpose, Code: code, Address: address},
	})
	if err != nil {
		return flowengine.IssuedChallenge{}, err
	}
	ch, ok := attempt.ChallengeByType(domain.AuthCheckTypeEmailCode)
	if !ok {
		return flowengine.IssuedChallenge{}, fmt.Errorf("flow auth attempts: email code challenge missing after issue")
	}
	var mail *Mail
	if code != "" {
		template := email.TemplateEmailVerification
		if params.Purpose == domain.EmailCodePurposeRecovery {
			template = email.TemplatePasswordReset
		}
		mail = &Mail{
			ProjectID: in.ProjectID,
			UserID:    params.UserID,
			To:        address,
			Template:  template,
			Content:   email.Content{Code: code, Minutes: int(domain.EmailCodeTTL.Minutes())},
		}
	}
	if params.Purpose == domain.EmailCodePurposeRecovery {
		a.answerRecovery(ctx, started, mail)
	} else if mail != nil {
		if _, err := a.mailer.Send(ctx, *mail); err != nil {
			return flowengine.IssuedChallenge{}, err
		}
	}
	options, err := json.Marshal(codeOptions{
		Digits:             domain.EmailCodeDigits,
		ExpiresInSeconds:   int(domain.EmailCodeTTL.Seconds()),
		ResendAfterSeconds: int(domain.EmailCodeResendAfter.Seconds()),
	})
	if err != nil {
		return flowengine.IssuedChallenge{}, domain.ErrInternal(err)
	}
	return flowengine.IssuedChallenge{ChallengeID: ch.GetID(), Options: options}, nil
}

// RecoveryAnswerAfter is how long a recovery code step takes to answer,
// counted from when its code is issued, whether a mail goes out or not: an
// address with an account answers no sooner than one without, so the time
// of the answer does not tell them apart. It covers a provider's usual
// answer time, so the mail is normally out before the response.
const RecoveryAnswerAfter = 1500 * time.Millisecond

// recoveryMailTimeout bounds a recovery mail that outlasts the answer.
const recoveryMailTimeout = 30 * time.Second

// answerRecovery sends mail, when there is one, apart from the request, and
// returns once [RecoveryAnswerAfter] has passed since started. A mail that
// fails is logged and never answered: an error only an address with an
// account could cause would tell the addresses apart, and the person can ask
// for a new code. A mail still sending at the answer finishes after it,
// unless the host pauses the instance first (Vercel does once no request is
// in flight), which then delays it to the instance's next request.
func (a *FlowAuthAttempts) answerRecovery(ctx context.Context, started time.Time, mail *Mail) {
	if mail != nil {
		sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recoveryMailTimeout)
		go func() {
			defer cancel()
			if _, err := a.mailer.Send(sendCtx, *mail); err != nil {
				slog.WarnContext(sendCtx, "recovery mail not sent", slogctx.Err(err))
			}
		}()
	}
	wait := time.NewTimer(time.Until(started.Add(RecoveryAnswerAfter)))
	defer wait.Stop()
	select {
	case <-wait.C:
	case <-ctx.Done():
	}
}

// emailCodeAddress is where a code for params goes, empty when nowhere.
func (a *FlowAuthAttempts) emailCodeAddress(ctx context.Context, projectID string, params flowengine.EmailCodeChallengeParams) (string, error) {
	stmts := a.db.Statements()
	current, err := userEmailAddress(ctx, stmts, projectID, params.UserID)
	if err != nil || params.Purpose != domain.EmailCodePurposeRecovery {
		return current, err
	}
	verified, err := stmts.GetUserVerifiedEmail(ctx, projectID, params.UserID)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to read the verified email")
	}
	if verified == "" || !strings.EqualFold(strings.TrimSpace(verified), strings.TrimSpace(current)) {
		return "", nil
	}
	return current, nil
}

func (a *FlowAuthAttempts) issueTOTP(ctx context.Context, in flowengine.IssueChallengeInput) (flowengine.IssuedChallenge, error) {
	challengeID, err := a.issueChallengeID(ctx, in.ProjectID, in.AttemptID, TOTPChallenge{}, domain.AuthCheckTypeTOTP)
	if err != nil {
		return flowengine.IssuedChallenge{}, err
	}
	options, err := json.Marshal(codeOptions{Digits: domain.TOTPDigits})
	if err != nil {
		return flowengine.IssuedChallenge{}, domain.ErrInternal(err)
	}
	return flowengine.IssuedChallenge{ChallengeID: challengeID, Options: options}, nil
}

// codeProof is the proof of an email or authenticator code.
type codeProof struct {
	Code string `json:"code"`
}

func decodeCodeProof(raw []byte) (string, error) {
	var proof codeProof
	if err := json.Unmarshal(raw, &proof); err != nil {
		return "", domain.ErrAuthAttemptProofRejected(err)
	}
	return proof.Code, nil
}

func (a *FlowAuthAttempts) verifyEmailCode(ctx context.Context, in flowengine.VerifyChallengeInput) (string, error) {
	code, err := decodeCodeProof(in.Proof)
	if err != nil {
		return "", err
	}
	attempt, err := a.attempts.VerifyProof(ctx, VerifyProofInput{
		ProjectID:   in.ProjectID,
		AttemptID:   in.AttemptID,
		ChallengeID: in.ChallengeID,
		Proof:       EmailCodeProof{Code: code},
	})
	if err != nil {
		return "", err
	}
	factor, ok := domain.CheckAs[*domain.AuthFactorEmailCode](attempt, domain.AuthCheckTypeEmailCode)
	if !ok {
		return "", fmt.Errorf("flow auth attempts: email code factor missing after verify")
	}
	return factor.UserID, nil
}

func (a *FlowAuthAttempts) verifyTOTP(ctx context.Context, in flowengine.VerifyChallengeInput) (string, error) {
	code, err := decodeCodeProof(in.Proof)
	if err != nil {
		return "", err
	}
	if a.keys == nil {
		return "", domain.ErrInternal(fmt.Errorf("flow auth attempts: no key service for totp"))
	}
	secrets, err := a.keys.GetProjectCrypter(ctx, in.ProjectID, domain.EncryptionKeyPurposeSecret)
	if err != nil {
		return "", err
	}
	attempt, err := a.attempts.VerifyProof(ctx, VerifyProofInput{
		ProjectID:   in.ProjectID,
		AttemptID:   in.AttemptID,
		ChallengeID: in.ChallengeID,
		Proof:       TOTPProof{Code: code, Secrets: secrets},
	})
	if err != nil {
		return "", err
	}
	factor, ok := domain.CheckAs[*domain.AuthFactorTOTP](attempt, domain.AuthCheckTypeTOTP)
	if !ok {
		return "", fmt.Errorf("flow auth attempts: totp factor missing after verify")
	}
	return factor.UserID, nil
}

// HasTOTP implements [flowengine.AuthAttemptService]: the user has a
// verified authenticator app.
func (a *FlowAuthAttempts) HasTOTP(ctx context.Context, projectID, userID string) (bool, error) {
	return userHasTOTP(ctx, a.db.Statements(), projectID, userID)
}

// userHasTOTP reports whether the user has a verified authenticator app.
func userHasTOTP(ctx context.Context, stmts UserTOTPStatements, projectID, userID string) (bool, error) {
	enrolled, err := stmts.GetUserTOTP(ctx, database.And(
		database.Equal(database.Col(domain.UserTOTPFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserTOTPFieldUserID), userID),
	))
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return false, nil
	}
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to read the authenticator app")
	}
	return !enrolled.VerifiedAt.IsZero(), nil
}
