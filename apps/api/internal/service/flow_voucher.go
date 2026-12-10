package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// FlowVoucher implements [flowengine.VouchService]: it settles an
// application's vouch for its signed-in user on a flow's attempt
// (docs/design/api/on-ramp.md §2).
type FlowVoucher struct {
	db          StatementPool
	users       UserService
	schemaStore domain.JSONSchemaStore
}

// NewFlowVoucher wires the voucher.
func NewFlowVoucher(db StatementPool, users UserService, schemaStore domain.JSONSchemaStore) *FlowVoucher {
	return &FlowVoucher{db: db, users: users, schemaStore: schemaStore}
}

var _ flowengine.VouchService = (*FlowVoucher)(nil)

// Vouch implements [flowengine.VouchService]. The user is the one the
// application's `app:<slug>` link names; with none, a user created from the
// claims and linked in the same transaction, when the application creates.
// An email another user holds never links that user: the create fails on
// its unique claim and the vouch is [domain.ErrVouchEmailTaken].
func (v *FlowVoucher) Vouch(ctx context.Context, in flowengine.VouchInput) (_ flowengine.VouchOutcome, err error) {
	ctx, end := startSpan(ctx, "FlowVoucher.Vouch")
	defer end(&err)

	if in.User.ID == "" || len(in.User.ID) > domain.MaxVouchedUserID {
		return flowengine.VouchOutcome{}, domain.ErrVouchInvalid(fmt.Sprintf("user.id must be 1 to %d bytes", domain.MaxVouchedUserID))
	}
	source := domain.AppIdentityLinkSource(in.ApplicationSlug)
	link, err := appLink(ctx, v.db.Statements(), in.ProjectID, source, in.User.ID)
	if err != nil {
		return flowengine.VouchOutcome{}, err
	}
	if link != nil {
		return v.bindLinked(ctx, in, link)
	}
	if !in.Create {
		return flowengine.VouchOutcome{}, domain.ErrVouchUserUnknown()
	}
	userID, err := v.createLinked(ctx, in, source)
	unique, isUnique := errors.AsType[*database.UniqueError](err)
	if !isUnique {
		if err != nil {
			return flowengine.VouchOutcome{}, err
		}
		return flowengine.VouchOutcome{UserID: userID, Created: true}, nil
	}
	// Either another vouch for the same user linked it first, or another
	// user holds a unique claim, the email most of all. Not every dialect
	// names the table, so the link decides.
	link, err = appLink(ctx, v.db.Statements(), in.ProjectID, source, in.User.ID)
	if err != nil {
		return flowengine.VouchOutcome{}, err
	}
	if link == nil {
		// Audited like a create through the user API.
		emitUserCreateFailedBestEffort(ctx, v.db.Statements(), in.ProjectID, unique)
		return flowengine.VouchOutcome{}, domain.ErrVouchEmailTaken().WithParent(unique)
	}
	return v.bindLinked(ctx, in, link)
}

// bindLinked records the linked user and the vouch on the attempt. A user
// who is not active is not signed in.
func (v *FlowVoucher) bindLinked(ctx context.Context, in flowengine.VouchInput, link *domain.IDPIdentityLink) (flowengine.VouchOutcome, error) {
	err := v.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		user, err := activeUser(ctx, stmts, in.ProjectID, link.UserID)
		if err != nil {
			return fmt.Errorf("vouch: read the linked user: %w", err)
		}
		if user == nil {
			return domain.ErrVouchUserInactive()
		}
		if err := recordVouchedEmail(ctx, stmts, in, user); err != nil {
			return err
		}
		return bindVouch(ctx, stmts, in, link.UserID, link.ID)
	})
	if err != nil {
		return flowengine.VouchOutcome{}, err
	}
	return flowengine.VouchOutcome{UserID: link.UserID}, nil
}

// createLinked creates the user, links the application's id to it and binds
// the attempt, in one transaction.
func (v *FlowVoucher) createLinked(ctx context.Context, in flowengine.VouchInput, source string) (string, error) {
	attributes, err := v.vouchedAttributes(ctx, in)
	if err != nil {
		return "", err
	}
	userID, err := v.db.Statements().NewManagedID(string(domain.PrefixUser))
	if err != nil {
		return "", fmt.Errorf("vouch: mint user id: %w", err)
	}
	createUser := NewCreateUserAction(CreateUserInput{
		ProjectID:  in.ProjectID,
		SchemaURL:  in.UserSchemaURL,
		Attributes: attributes,
		ID:         userID,
		Source:     domain.UserSourceVouch,
	}, v.schemaStore)
	link := &vouchLinkAction{in: in, source: source, userID: userID}
	if err := v.users.ApplyActions(ctx, createUser, link); err != nil {
		return "", err
	}
	return userID, nil
}

// vouchedAttributes maps the claims the application sent onto the schema's
// `email` and `name` attributes, where it has them.
func (v *FlowVoucher) vouchedAttributes(ctx context.Context, in flowengine.VouchInput) (map[string]any, error) {
	schema, err := v.schemaStore.GetJSONSchemaByID(ctx, in.ProjectID, in.UserSchemaURL)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("vouch: failed to read the user schema")
	}
	var shape struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(schema.Schema, &shape); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("vouch: failed to read the user schema")
	}
	attributes := map[string]any{}
	if _, ok := shape.Properties["email"]; ok && in.User.Email != "" {
		attributes["email"] = in.User.Email
	}
	if _, ok := shape.Properties["name"]; ok && in.User.Name != "" {
		attributes["name"] = in.User.Name
	}
	return attributes, nil
}

// vouchLinkAction links the application's id to the user created in the
// same transaction, then binds the attempt with the link the insert minted.
type vouchLinkAction struct {
	in     flowengine.VouchInput
	source string
	userID string
}

func (a *vouchLinkAction) Prepare(context.Context) error { return nil }

func (a *vouchLinkAction) Apply(ctx context.Context, stmts AllStatements) error {
	link := &domain.IDPIdentityLink{
		ProjectID: a.in.ProjectID,
		Source:    a.source,
		Subject:   a.in.User.ID,
		UserID:    a.userID,
	}
	// A unique error here is returned as is: the voucher tells the link's
	// own race from a taken attribute by reading the link again.
	if err := stmts.CreateIDPIdentityLink(ctx, link); err != nil {
		return err
	}
	if a.in.User.EmailVerified && a.in.User.Email != "" {
		// The create mapped the email onto the schema's email attribute, or
		// the schema has none and there is nothing to verify.
		user, err := activeUser(ctx, stmts, a.in.ProjectID, a.userID)
		if err != nil {
			return fmt.Errorf("vouch: read the created user: %w", err)
		}
		if user != nil {
			if err := recordVouchedEmail(ctx, stmts, a.in, user); err != nil {
				return err
			}
		}
	}
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeIDPIdentityLinkCreated,
		Category:   domain.EventCategoryEntity,
		ProjectID:  link.ProjectID,
		EntityType: "idp_identity_link",
		EntityID:   link.ID,
		UserID:     link.UserID,
		Payload:    domain.IDPIdentityLinkCreatedPayload{Source: link.Source, UserID: link.UserID},
	}); err != nil {
		return fmt.Errorf("vouch: emit identity link created: %w", err)
	}
	return bindVouch(ctx, stmts, a.in, a.userID, link.ID)
}

var _ UserAction = (*vouchLinkAction)(nil)

// bindVouch records the user factor and the vouch factor on the attempt,
// inside the caller's transaction. A dead attempt is [domain.ErrFlowNotFound];
// one that already carries another user cannot be vouched for.
func bindVouch(ctx context.Context, stmts AllStatements, in flowengine.VouchInput, userID, linkID string) error {
	attempt, err := stmts.GetAuthAttemptByID(ctx, in.ProjectID, in.AttemptID)
	if err != nil {
		return fmt.Errorf("vouch: read attempt: %w", err)
	}
	if attempt.IsExpired() || attempt.IsHandedOff() {
		return domain.ErrFlowNotFound()
	}
	bound, alreadyBound := domain.CheckAs[*domain.AuthFactorUser](attempt, domain.AuthCheckTypeUser)
	if alreadyBound && bound.UserID != userID {
		return domain.ErrFlowRestartRequired()
	}
	if !alreadyBound {
		userFactor := &domain.AuthFactorUser{UserID: userID}
		checkID, err := stmts.AddAuthAttemptFactor(ctx, in.ProjectID, in.AttemptID, userFactor)
		if _, taken := errors.AsType[*database.UniqueError](err); taken {
			// A concurrent identifier submission bound a user first.
			return domain.ErrFlowRestartRequired().WithParent(err)
		} else if err != nil {
			return fmt.Errorf("vouch: %w", err)
		} else if err := emitDirectAuthFactor(ctx, stmts, attempt, userFactor, checkID); err != nil {
			return fmt.Errorf("vouch: %w", err)
		}
		// The vouch's own check event names the user the attempt now
		// resolves to, so read the attempt with the user just bound.
		if attempt, err = stmts.GetAuthAttemptByID(ctx, in.ProjectID, in.AttemptID); err != nil {
			return fmt.Errorf("vouch: read attempt: %w", err)
		}
	}
	vouch := &domain.AuthFactorVouch{ClientID: in.ClientID, LinkID: linkID}
	if _, err := recordDirectAuthFactor(ctx, stmts, attempt, vouch); err != nil {
		return fmt.Errorf("vouch: %w", err)
	}
	return nil
}

// recordVouchedEmail records the email the application says the user proved
// as the user's verified email, when it is the user's email attribute: the
// application vouches for its own claim, never for an address the user
// does not hold here. An address already recorded is not written again.
func recordVouchedEmail(ctx context.Context, stmts AllStatements, in flowengine.VouchInput, user *domain.User) error {
	if !in.User.EmailVerified {
		return nil
	}
	claimed := strings.TrimSpace(in.User.Email)
	if claimed == "" {
		return nil
	}
	held, ok := user.Attributes.Get("email")
	if email, isString := held.(string); !ok || !isString || !strings.EqualFold(strings.TrimSpace(email), claimed) {
		return nil
	}
	recorded, err := stmts.GetUserVerifiedEmail(ctx, in.ProjectID, user.ID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("vouch: failed to read the verified email")
	}
	if strings.EqualFold(recorded, claimed) {
		return nil
	}
	return SetUserVerifiedEmail(ctx, stmts, in.ProjectID, user.ID, held.(string))
}

// appLink is the link of source with subject, nil when there is none.
func appLink(ctx context.Context, stmts AllStatements, projectID, source, subject string) (*domain.IDPIdentityLink, error) {
	link, err := stmts.GetIDPIdentityLink(ctx, database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSource), source),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSubject), subject),
	))
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("vouch: read the identity link: %w", err)
	}
	return link, nil
}
