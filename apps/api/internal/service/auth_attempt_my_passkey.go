package service

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// BeginMyPasskeyEnrollmentInput is a user starting to add a passkey to their
// own account.
type BeginMyPasskeyEnrollmentInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self domain.Self
	// AuthAttemptID is the attempt on the caller's session that proves the
	// enrollment ([domain.CheckPasskeyEnrollment]).
	AuthAttemptID string
	Username      string
	DisplayName   string
	RPID          string
	RPOrigins     []url.URL
}

// FinishMyPasskeyEnrollmentInput is a user finishing to add a passkey to their
// own account.
type FinishMyPasskeyEnrollmentInput struct {
	// Self is the caller, from their verified session (domain.SelfFromSession).
	Self           domain.Self
	AuthAttemptID  string
	RegistrationID string
	Attestation    []byte
	// Name optionally labels the credential; empty derives a name.
	Name string
}

// BeginMyPasskeyEnrollment implements [AuthAttemptService]. The proof is
// checked before the ceremony is created, because the creation options list
// the user's credential IDs, and it must still hold for as long as the
// ceremony lasts, so the proof does not run out while the user answers the
// browser. The ceremony is an internal attempt on the caller's session, so
// only that session can finish it.
func (s *authAttemptService) BeginMyPasskeyEnrollment(ctx context.Context, input BeginMyPasskeyEnrollmentInput) (_ *BeginPasskeyEnrollmentOutput, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.BeginMyPasskeyEnrollment")
	defer end(&err)

	if _, err := requirePasskeyEnrollmentProof(ctx, s.stmts.Statements(), input.Self, input.AuthAttemptID, domain.PasskeyRegistrationChallengeTTL); err != nil {
		return nil, err
	}
	sessionID := input.Self.SessionID()
	return s.beginPasskeyEnrollment(ctx, BeginPasskeyEnrollmentInput{
		ProjectID:   input.Self.ProjectID(),
		UserID:      input.Self.UserID(),
		Username:    input.Username,
		DisplayName: input.DisplayName,
		RPID:        input.RPID,
		RPOrigins:   input.RPOrigins,
	}, &sessionID)
}

// FinishMyPasskeyEnrollment implements [AuthAttemptService]. The proof is
// checked again in the transaction that stores the passkey, under the user's
// lock, and the attempt that proved it is deleted there, so one proof adds one
// passkey.
func (s *authAttemptService) FinishMyPasskeyEnrollment(ctx context.Context, input FinishMyPasskeyEnrollmentInput) (_ *FinishPasskeyEnrollmentOutput, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.FinishMyPasskeyEnrollment")
	defer end(&err)

	projectID := input.Self.ProjectID()
	registration, err := s.stmts.Statements().GetAuthAttemptByID(ctx, projectID, input.RegistrationID)
	if err != nil {
		if errors.Is(err, domain.ErrAuthAttemptNotFound()) {
			return nil, err
		}
		return nil, signInReadFault(err, "failed to read the passkey registration")
	}
	if !registration.Internal || registration.SessionID == nil || *registration.SessionID != input.Self.SessionID() || registration.ResolvedUserID() != input.Self.UserID() {
		return nil, domain.ErrAuthAttemptNotFound()
	}
	return s.FinishPasskeyEnrollment(ctx, FinishPasskeyEnrollmentInput{
		ProjectID:      projectID,
		RegistrationID: input.RegistrationID,
		UserID:         input.Self.UserID(),
		Attestation:    input.Attestation,
		Name:           input.Name,
		Guard: func(ctx context.Context, stmts AllStatements) error {
			if err := stmts.LockUserSignInMethods(ctx, projectID, input.Self.UserID()); err != nil {
				return domain.ErrInternal(err).WithMessage("failed to lock the user's sign-in methods")
			}
			attempt, err := requirePasskeyEnrollmentProof(ctx, stmts, input.Self, input.AuthAttemptID, 0)
			if err != nil {
				return err
			}
			if err := stmts.DeleteAuthAttemptByID(ctx, projectID, attempt.ID); err != nil {
				return domain.ErrInternal(err).WithMessage("failed to delete the auth attempt of the passkey enrollment")
			}
			return nil
		},
	})
}

// requirePasskeyEnrollmentProof reads what [domain.CheckPasskeyEnrollment]
// decides on and returns the attempt that proves the enrollment. A session
// that is gone proves nothing. reserve is how long the proof must still hold.
func requirePasskeyEnrollmentProof(ctx context.Context, stmts AllStatements, self domain.Self, attemptID string, reserve time.Duration) (*domain.AuthAttempt, error) {
	projectID, userID, sessionID := self.ProjectID(), self.UserID(), self.SessionID()
	session, err := stmts.GetSessionByID(ctx, projectID, sessionID)
	if errors.Is(err, domain.ErrSessionNotFound()) {
		return nil, domain.ErrAuthAttemptUnmetAuthenticationRequirements()
	}
	if err != nil {
		return nil, signInReadFault(err, "failed to read the session of the request")
	}
	if session.UserID == nil || *session.UserID != userID {
		return nil, domain.ErrAuthAttemptUnmetAuthenticationRequirements()
	}

	in := domain.PasskeyEnrollmentInput{
		Now:       time.Now(),
		ProjectID: projectID,
		UserID:    userID,
		SessionID: sessionID,
		Reserve:   reserve,
	}
	passkeys, err := stmts.ListUserPasskeys(ctx, &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
	})
	if err != nil {
		return nil, signInReadFault(err, "failed to read the user's passkeys")
	}
	in.Passkeys = passkeys.Items
	password, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	switch {
	case isNoRowFound(err):
	case err != nil:
		return nil, signInReadFault(err, "failed to read when the user's password was set")
	default:
		in.PasswordSetAt = &password.CreatedAt
	}
	// Not loadAuthAttempt: that joins the attempt's correlation chain on
	// reading it, and the ID is the caller's to choose.
	attempt, err := stmts.GetAuthAttemptByID(ctx, projectID, attemptID)
	if err != nil && !errors.Is(err, domain.ErrAuthAttemptNotFound()) {
		return nil, signInReadFault(err, "failed to read the auth attempt of the passkey enrollment")
	}
	var passkeyEnabled bool
	if err == nil {
		in.Attempt = attempt
		if passkeyEnabled, in.PasswordEnabled, err = userSignInMethods(ctx, stmts, attempt, userID); err != nil {
			return nil, err
		}
	}
	if err := domain.CheckPasskeyEnrollment(in); err != nil {
		return nil, err
	}
	if !passkeyEnabled {
		return nil, domain.ErrUserPasskeysNotEnabled()
	}
	audit.JoinCorrelation(ctx, attempt.CorrelationID)
	return attempt, nil
}

// userSignInMethods reports whether the user's schema lets them sign in with a
// passkey and with a password. The schema is read in the revision that the
// attempt's release pins, so a deployment that turns a method on or off applies
// to users created before it. Without a release, or when the release does not
// pin the schema, the revision the user was created under decides.
func userSignInMethods(ctx context.Context, stmts AllStatements, attempt *domain.AuthAttempt, userID string) (passkey, password bool, err error) {
	projectID := attempt.ProjectID
	user, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), UserQueryOptions{})
	if isNoRowFound(err) {
		return false, false, domain.ErrAuthAttemptUnmetAuthenticationRequirements()
	}
	if err != nil {
		return false, false, signInReadFault(err, "failed to read the user of the passkey enrollment")
	}
	schema, err := stmts.GetJSONSchemaRevision(ctx, projectID, user.SchemaURL)
	if err != nil {
		return false, false, signInReadFault(err, "failed to read the schema of the user")
	}
	if attempt.ReleaseID != "" && schema.ObjectType != nil {
		release, err := stmts.GetReleaseByID(ctx, projectID, attempt.ReleaseID)
		if err != nil {
			return false, false, signInReadFault(err, "failed to read the release of the auth attempt")
		}
		if pin, ok := release.Pins(domain.ReleasePointerKindSchema)[*schema.ObjectType]; ok {
			if schema, err = stmts.GetJSONSchemaRevision(ctx, projectID, pin.RevisionID); err != nil {
				return false, false, signInReadFault(err, "failed to read the user schema the release pins")
			}
		}
	}
	document, err := schema.Document()
	if err != nil {
		return false, false, domain.ErrInternal(err).WithMessage("failed to parse the schema of the user")
	}
	methods, err := domain.NewSchemaReader(document).AuthMethods()
	if err != nil {
		return false, false, domain.ErrInternal(err).WithMessage("failed to read the schema's sign-in methods")
	}
	return methods.IsEnabled("passkey"), methods.IsEnabled("password"), nil
}
