package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/invitation"
)

// MaxPendingInvitations caps a project's pending, unexpired invitations.
const MaxPendingInvitations = 100

const invitationMetadataMaxLen = 200

// InvitationService manages a project's invitations (ADR 086).
type InvitationService struct {
	db     *DB
	keys   KeyService
	grants *GrantService
	refs   UserRefResolver
	// projectRole is the authz check redeeming asks of the creator and the
	// redeemer.
	projectRole ProjectRoleCheck
	// consoleBaseURL never ends in a slash.
	consoleBaseURL    string
	platformProjectID string
}

func NewInvitationService(db *DB, keys KeyService, grants *GrantService, refs UserRefResolver, projectRole ProjectRoleCheck, consoleBaseURL, platformProjectID string) *InvitationService {
	return &InvitationService{
		db:                db,
		keys:              keys,
		grants:            grants,
		refs:              refs,
		projectRole:       projectRole,
		consoleBaseURL:    consoleBaseURL,
		platformProjectID: platformProjectID,
	}
}

// Invitation is a stored invitation with its metadata decrypted.
type Invitation struct {
	*domain.Invitation
	Metadata *domain.InvitationMetadata
	// Inviter names CreatedBy when the list expands it; nil otherwise and
	// when a project secret created the invitation.
	Inviter *domain.UserRef
}

// CreatedInvitation carries the link, which no later read returns.
type CreatedInvitation struct {
	Invitation
	Link string
}

type CreateInvitationInput struct {
	ProjectID      string
	Type           domain.InvitationType
	ProjectMember  *domain.InvitationProjectMember
	UserActivation *domain.InvitationUserActivation
	Metadata       *domain.InvitationMetadata
	// ReplacesInvitationID makes this create a replace.
	ReplacesInvitationID string
}

type ListInvitationsRequest struct {
	ProjectID string
	// Statuses matches any of them; empty matches all.
	Statuses      []domain.InvitationStatus
	Type          *domain.InvitationType
	ExpandInviter bool
	Limit         int
	PageToken     string
}

type ListInvitationsResponse struct {
	Invitations   []*Invitation
	NextPageToken string
}

func (s *InvitationService) Create(ctx context.Context, input CreateInvitationInput) (_ *CreatedInvitation, err error) {
	ctx, end := startSpan(ctx, "InvitationService.Create")
	defer end(&err)

	if err := validateCreateInvitation(&input); err != nil {
		return nil, err
	}
	// project_member redeem needs a console sign-in on the platform project.
	if input.Type == domain.InvitationTypeProjectMember && s.platformProjectID == "" {
		return nil, domain.ErrInvitationPlatformRequired()
	}
	claimed, err := projectIsClaimedOrExempt(ctx, s.db.Statements(), s.platformProjectID, input.ProjectID)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, domain.ErrInvitationProjectUnclaimed()
	}

	var activationLinkBase string
	if input.Type == domain.InvitationTypeUserActivation {
		activationLinkBase, err = s.prepareUserActivation(ctx, input.ProjectID, input.UserActivation.UserID)
		if err != nil {
			return nil, err
		}
	}

	// Minted before the transaction, so a retried callback reuses them.
	token, tokenHash, err := domain.NewInvitationToken()
	if err != nil {
		return nil, err
	}
	// The invitation is a carrier, and its journey_id the chain it holds: a
	// replace, a cancel and the link's answer reach the chain through it. A
	// new invitation takes the chain of the request that creates it; a
	// replacement joins the original's, inside the transaction.
	var journeyID string
	if input.ReplacesInvitationID == "" {
		if journeyID, err = audit.EnsureCorrelation(ctx); err != nil {
			return nil, err
		}
	}
	var encryptedMetadata *string
	if input.Metadata != nil {
		encryptedMetadata, err = s.encryptMetadata(ctx, input.ProjectID, input.Metadata)
		if err != nil {
			return nil, err
		}
	}
	// The metadata a replace moves is decrypted here: key lookups use the
	// pool, which inside the transaction can deadlock on SQLite's one connection.
	var moved *Invitation
	if input.ReplacesInvitationID != "" && input.Metadata == nil {
		original, err := s.db.Statements().GetInvitationByID(ctx, input.ProjectID, input.ReplacesInvitationID)
		if err != nil {
			return nil, mapInvitationError(err, "failed to create invitation")
		}
		if moved, err = decryptInvitation(decrypterOfWritingKey(ctx, s.keys), original); err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC()
	actor, _ := audit.ActorFromContext(ctx)

	var created *domain.Invitation
	var metadata *domain.InvitationMetadata
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// The cap holds only under this lock.
		if err := stmts.LockProject(ctx, input.ProjectID); err != nil {
			return err
		}
		entity := &domain.Invitation{
			ProjectID:         input.ProjectID,
			Type:              input.Type,
			ProjectMember:     input.ProjectMember,
			UserActivation:    input.UserActivation,
			EncryptedMetadata: encryptedMetadata,
			ExpiresAt:         now.Add(domain.InvitationExpiration),
			JourneyID:         journeyID,
			TokenHash:         tokenHash,
			CreatedBy:         actor.ActorID,
			CreatedByType:     actor.ActorType,
		}
		metadata = input.Metadata

		var replaced *domain.Invitation
		if input.ReplacesInvitationID != "" {
			var err error
			replaced, err = s.releaseReplaced(ctx, stmts, entity, input.ReplacesInvitationID)
			if err != nil {
				return err
			}
			entity.JourneyID = replaced.JourneyID
			// Metadata is never rewritten, only cleared, so the earlier read still matches.
			if moved != nil && moved.Metadata != nil && replaced.EncryptedMetadata != nil {
				entity.EncryptedMetadata = replaced.EncryptedMetadata
				metadata = moved.Metadata
			}
		}
		// One pending activation link per user. Replace deletes the original
		// first, so renewing that user's link still succeeds.
		if entity.Type == domain.InvitationTypeUserActivation {
			if err := refuseDuplicatePendingActivation(ctx, stmts, entity.ProjectID, entity.UserActivation.UserID, now); err != nil {
				return err
			}
		}

		pending, err := stmts.CountPendingInvitations(ctx, input.ProjectID, now)
		if err != nil {
			return err
		}
		if pending >= MaxPendingInvitations {
			return domain.ErrInvitationPendingLimit()
		}
		if err := stmts.CreateInvitation(ctx, entity); err != nil {
			return err
		}
		if replaced != nil {
			if err := emitInvitationCancelled(ctx, stmts, replaced, domain.InvitationCancelReasonReplaced, entity.ID); err != nil {
				return err
			}
		}
		if err := emitInvitationCreated(ctx, stmts, entity, input.ReplacesInvitationID); err != nil {
			return err
		}
		created = entity
		return nil
	})
	if err != nil {
		return nil, mapInvitationError(err, "failed to create invitation")
	}
	link, err := invitationLink(s.consoleBaseURL, activationLinkBase, created.Type, token)
	if err != nil {
		return nil, err
	}
	return &CreatedInvitation{
		Invitation: Invitation{Invitation: created, Metadata: metadata},
		Link:       link,
	}, nil
}

// prepareUserActivation loads the project and user, refuses when the user
// already has a durable sign-in method, and returns the validated login URL.
func (s *InvitationService) prepareUserActivation(ctx context.Context, projectID, userID string) (string, error) {
	project, err := s.db.Statements().GetProjectByID(ctx, projectID)
	if err != nil {
		return "", mapInvitationError(err, "failed to load project for invitation")
	}
	if project.InvitationLoginURL == "" {
		return "", domain.ErrInvitationLoginURLRequired()
	}
	loginURL, err := validateInvitationLoginURL(project.InvitationLoginURL, project.Origins)
	if err != nil {
		return "", err
	}
	if _, err := s.db.Statements().GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), UserQueryOptions{}); err != nil {
		return "", mapInvitationError(err, "failed to load user for invitation")
	}
	active, err := userHasDurableSignInMethod(ctx, s.db.Statements(), projectID, userID)
	if err != nil {
		return "", err
	}
	if active {
		return "", domain.ErrInvitationUserAlreadyActive()
	}
	return loginURL, nil
}

func validateInvitationLoginURL(raw string, origins []domain.Origin) (string, error) {
	parsed, err := httputil.ParseRedirectTarget(raw)
	if err != nil {
		return "", domain.ErrInvitationLoginURLInvalid().WithParent(err)
	}
	origin := parsed.Scheme + "://" + parsed.Host
	if domain.IsLoopbackOrigin(origin) {
		return parsed.String(), nil
	}
	if _, ok := domain.MatchOrigin(origins, origin); !ok {
		return "", domain.ErrInvitationLoginURLInvalid()
	}
	return parsed.String(), nil
}

func invitationLink(consoleBaseURL, activationLoginURL string, typ domain.InvitationType, token string) (string, error) {
	switch typ {
	case domain.InvitationTypeProjectMember:
		return consoleBaseURL + "/invitations/accept#token=" + token, nil
	case domain.InvitationTypeUserActivation:
		u, err := url.Parse(activationLoginURL)
		if err != nil {
			return "", domain.ErrInvitationLoginURLInvalid().WithParent(err)
		}
		q := u.Query()
		q.Set("purpose", "invite")
		u.RawQuery = q.Encode()
		u.Fragment = "token=" + token
		return u.String(), nil
	default:
		return "", domain.ErrNotImplemented()
	}
}

func userHasDurableSignInMethod(ctx context.Context, stmts AllStatements, projectID, userID string) (bool, error) {
	_, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	if err == nil {
		return true, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return false, domain.ErrInternal(err).WithMessage("failed to check user password")
	}
	passkeys, err := stmts.ListUserPasskeys(ctx, &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
		Pagination: database.Page[domain.UserPasskeyField]{Limit: 1},
	})
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to check user passkeys")
	}
	if len(passkeys.Items) > 0 {
		return true, nil
	}
	links, err := stmts.ListIDPIdentityLinks(ctx, &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.And(
			database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), userID),
		),
		Pagination: database.Page[domain.IDPIdentityLinkField]{Limit: 1},
	})
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to check identity links")
	}
	return len(links.Items) > 0, nil
}

// releaseReplaced deletes the original a replace names, unless it was accepted.
// The replacement must keep the original's type, and for user_activation the
// same user: otherwise a member invite's journey can be reused for an
// activation link, or one user's link can move to another.
func (s *InvitationService) releaseReplaced(
	ctx context.Context,
	stmts AllStatements,
	replacement *domain.Invitation,
	id string,
) (*domain.Invitation, error) {
	original, err := stmts.GetInvitationByID(ctx, replacement.ProjectID, id)
	if err != nil {
		return nil, err
	}
	audit.JoinCorrelation(ctx, original.JourneyID)
	if original.Status == domain.InvitationStatusAccepted {
		return nil, domain.ErrInvitationNotPending()
	}
	if err := matchInvitationReplacement(original, replacement); err != nil {
		return nil, err
	}
	// A miss here means it was accepted after the read.
	if err := stmts.DeleteUnacceptedInvitation(ctx, replacement.ProjectID, id); err != nil {
		return nil, notPendingOnMiss(err)
	}
	return original, nil
}

func matchInvitationReplacement(original, replacement *domain.Invitation) error {
	if original.Type != replacement.Type {
		return domain.ErrInvitationInvalid().WithDetails("replacement must keep the original invitation type")
	}
	if original.Type != domain.InvitationTypeUserActivation {
		return nil
	}
	var originalUser, replacementUser string
	if original.UserActivation != nil {
		originalUser = original.UserActivation.UserID
	}
	if replacement.UserActivation != nil {
		replacementUser = replacement.UserActivation.UserID
	}
	if originalUser == "" || originalUser != replacementUser {
		return domain.ErrInvitationInvalid().WithDetails("replacement must keep the original user_activation user")
	}
	return nil
}

// refuseDuplicatePendingActivation refuses a second live activation link for
// the same user. Call it after any replace has deleted the original so a
// renew of that user's link still succeeds.
func refuseDuplicatePendingActivation(
	ctx context.Context,
	stmts AllStatements,
	projectID, userID string,
	now time.Time,
) error {
	typ := domain.InvitationTypeUserActivation
	result, err := stmts.ListInvitations(ctx, invitation.ListOptions(
		projectID,
		[]domain.InvitationStatus{domain.InvitationStatusPending},
		&typ,
		now,
		MaxPendingInvitations,
	))
	if err != nil {
		return err
	}
	for _, inv := range result.Items {
		if inv.UserActivation != nil && inv.UserActivation.UserID == userID {
			return domain.ErrInvitationInvalid().WithDetails("a pending user_activation invitation already exists for this user")
		}
	}
	return nil
}

func (s *InvitationService) Get(ctx context.Context, projectID, id string) (_ *Invitation, err error) {
	ctx, end := startSpan(ctx, "InvitationService.Get")
	defer end(&err)

	entity, err := s.db.Statements().GetInvitationByID(ctx, projectID, id)
	if err != nil {
		return nil, mapInvitationError(err, "failed to get invitation")
	}
	audit.JoinCorrelation(ctx, entity.JourneyID)
	return decryptInvitation(decrypterOfWritingKey(ctx, s.keys), entity)
}

// List returns a project's invitations newest first.
func (s *InvitationService) List(ctx context.Context, req ListInvitationsRequest) (_ *ListInvitationsResponse, err error) {
	ctx, end := startSpan(ctx, "InvitationService.List")
	defer end(&err)

	opts := invitation.ListOptions(req.ProjectID, req.Statuses, req.Type, time.Now().UTC(), uint32(normalizeLimit(req.Limit)))
	if req.PageToken != "" {
		opts.Pagination.Cursor = []byte(req.PageToken)
	}
	result, err := s.db.Statements().ListInvitations(ctx, opts)
	if err != nil {
		return nil, mapListError(err, "failed to list invitations")
	}
	decrypter := decrypterOfWritingKey(ctx, s.keys)
	invitations := make([]*Invitation, 0, len(result.Items))
	for _, entity := range result.Items {
		item, err := decryptInvitation(decrypter, entity)
		if err != nil {
			return nil, err
		}
		invitations = append(invitations, item)
	}
	if req.ExpandInviter {
		if err := s.resolveInviters(ctx, req.ProjectID, invitations); err != nil {
			return nil, err
		}
	}
	return &ListInvitationsResponse{
		Invitations:   invitations,
		NextPageToken: string(result.NextCursor),
	}, nil
}

// Cancel deletes a pending, expired or rejected invitation.
func (s *InvitationService) Cancel(ctx context.Context, projectID, id string) (err error) {
	ctx, end := startSpan(ctx, "InvitationService.Cancel")
	defer end(&err)

	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		entity, err := stmts.GetInvitationByID(ctx, projectID, id)
		if err != nil {
			return err
		}
		audit.JoinCorrelation(ctx, entity.JourneyID)
		if err := stmts.DeleteUnacceptedInvitation(ctx, projectID, id); err != nil {
			return notPendingOnMiss(err)
		}
		return emitInvitationCancelled(ctx, stmts, entity, domain.InvitationCancelReasonCancelled, "")
	})
	if err != nil {
		return mapInvitationError(err, "failed to cancel invitation")
	}
	return nil
}

// InvitationLookup is what the accept page shows of a pending invitation.
type InvitationLookup struct {
	*domain.Invitation
	ProjectName string
	// Inviter names CreatedBy for a redeemer who cannot read platform users.
	// Nil when a project secret created the invitation.
	Inviter *domain.UserRef
	// HeldRole is the role the redeemer already holds on the project,
	// which refuses accept and decline. Empty when they hold none.
	HeldRole string
}

// resolveInviters sets each invitation's Inviter from its CreatedBy.
func (s *InvitationService) resolveInviters(ctx context.Context, projectID string, invitations []*Invitation) error {
	var ids []string
	for _, item := range invitations {
		if item.CreatedBy != nil && !slices.Contains(ids, *item.CreatedBy) {
			ids = append(ids, *item.CreatedBy)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	refs, err := s.inviterRefs(ctx, projectID, ids)
	if err != nil {
		return err
	}
	for _, item := range invitations {
		if item.CreatedBy != nil {
			item.Inviter = new(refs[*item.CreatedBy])
		}
	}
	return nil
}

// inviterRefs resolves invitation creators in one batch per home: a creator
// is a platform user or a local user of projectID, the only users who can
// administer it. One that no longer resolves degrades to its id.
func (s *InvitationService) inviterRefs(ctx context.Context, projectID string, ids []string) (map[string]domain.UserRef, error) {
	out := make(map[string]domain.UserRef, len(ids))
	pending := ids
	for _, home := range []string{s.platformProjectID, projectID} {
		if home == "" || len(pending) == 0 {
			continue
		}
		refs, err := s.refs.ResolveUserRefs(ctx, home, pending)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to resolve the inviter")
		}
		var rest []string
		for _, id := range pending {
			if ref, ok := refs[id]; ok {
				out[id] = ref
			} else {
				rest = append(rest, id)
			}
		}
		pending = rest
		// The platform project's own invitations need only the one batch.
		if home == projectID {
			break
		}
	}
	for _, id := range pending {
		out[id] = domain.UserRef{UserID: id}
	}
	return out, nil
}

// ProjectRoleCheck returns userID's strongest role on projectID (viewer,
// editor or admin), "" for none, over every path the authorization check
// honors. It reads through stmts inside the caller's transaction. The API
// layer provides it (api.ProjectRoleCheck), next to the other authz checks.
type ProjectRoleCheck func(ctx context.Context, stmts AllStatements, projectID, userID string) (string, error)

// Lookup finds a pending invitation by its link's token for userID.
func (s *InvitationService) Lookup(ctx context.Context, token, userID string) (_ *InvitationLookup, err error) {
	ctx, end := startSpan(ctx, "InvitationService.Lookup")
	defer end(&err)

	stmts := s.db.Statements()
	entity, err := redeemable(ctx, stmts, token, userID, time.Now().UTC())
	if err != nil {
		return nil, mapInvitationError(err, "failed to look up invitation")
	}
	if entity.Type == domain.InvitationTypeUserActivation {
		return nil, domain.ErrInvitationRedeemViaFlow()
	}
	project, err := stmts.GetProjectByID(ctx, entity.ProjectID)
	if err != nil {
		return nil, mapInvitationError(err, "failed to look up invitation")
	}
	found := &InvitationLookup{Invitation: entity, ProjectName: project.Name}
	if entity.CreatedBy != nil {
		refs, err := s.inviterRefs(ctx, entity.ProjectID, []string{*entity.CreatedBy})
		if err != nil {
			return nil, err
		}
		found.Inviter = new(refs[*entity.CreatedBy])
	}
	if found.HeldRole, err = s.heldRole(ctx, stmts, entity, userID); err != nil {
		return nil, mapInvitationError(err, "failed to look up invitation")
	}
	return found, nil
}

// Accept redeems a pending invitation for userID in one transaction: the
// guarded status change marks it accepted and locks its row, then the type's
// adapter writes the access; a failure in either rolls both back (ADR 086).
func (s *InvitationService) Accept(ctx context.Context, token, userID string) (_ *Invitation, err error) {
	ctx, end := startSpan(ctx, "InvitationService.Accept")
	defer end(&err)

	if s.platformProjectID == "" {
		return nil, domain.ErrInvitationPlatformRequired()
	}
	var accepted *domain.Invitation
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// Read per attempt, so a retried transaction rechecks expiry.
		now := time.Now().UTC()
		entity, err := redeemable(ctx, stmts, token, userID, now)
		if err != nil {
			return err
		}
		if entity.Type == domain.InvitationTypeUserActivation {
			return domain.ErrInvitationRedeemViaFlow()
		}
		if entity.CreatedBy != nil && *entity.CreatedBy == userID {
			return domain.ErrInvitationSelfAccept()
		}
		now, err = s.lockForRedeem(ctx, stmts, entity, userID)
		if err != nil {
			return err
		}
		claimed, err := projectIsClaimedOrExempt(ctx, stmts, s.platformProjectID, entity.ProjectID)
		if err != nil {
			return err
		}
		if !claimed {
			return domain.ErrInvitationProjectUnclaimed()
		}
		// A project secret names no user, so only the project check applies.
		if entity.CreatedBy != nil {
			role, err := s.projectRole(ctx, stmts, entity.ProjectID, *entity.CreatedBy)
			if err != nil {
				return err
			}
			if role != domain.ProjectRoleAdmin {
				return domain.ErrInvitationInviterNotAdmin()
			}
		}
		// The guarded status change goes first: it locks the row, so a racing
		// accept misses here instead of colliding on the grant.
		accepted, err = stmts.ChangeInvitationStatus(ctx, entity.ProjectID, entity.ID, domain.InvitationStatusAccepted, userID, now)
		if err != nil {
			return notPendingOnMiss(err)
		}
		if err := s.grantInvited(ctx, stmts, entity, userID); err != nil {
			return err
		}
		return emitInvitationAccepted(ctx, stmts, accepted, userID)
	})
	if err != nil {
		// Only the token lookup's miss is a 404; any other miss is a fault.
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to accept invitation")
	}
	return &Invitation{Invitation: accepted}, nil
}

// grantInvited is the invitation type's adapter: it calls the service that
// owns the target, and acceptance continues only on its success.
func (s *InvitationService) grantInvited(ctx context.Context, stmts AllStatements, entity *domain.Invitation, userID string) error {
	switch entity.Type {
	case domain.InvitationTypeProjectMember:
		if entity.ProjectMember == nil {
			return domain.ErrInternal(fmt.Errorf("invitation %q has no project_member object", entity.ID))
		}
		err := s.grants.WriteUserGrant(ctx, stmts, entity.ProjectID, userID, entity.ProjectMember.Relation)
		// Create validated the relation, so a refusal here is a stored fault.
		if errors.Is(err, domain.ErrGrantInvalid()) {
			return domain.ErrInternal(err).WithMessage("invitation holds an invalid relation")
		}
		// The user was deactivated since the redeem check.
		if errors.Is(err, domain.ErrGrantPrincipalNotFound()) {
			return domain.ErrAuthUnauthorized(err)
		}
		return err
	default:
		return domain.ErrNotImplemented()
	}
}

// heldRole is the type's adapter for what userID already holds of what the
// invitation grants: for project_member, their strongest role on the project
// by any path. Empty when they hold none, and for a type with no check yet.
func (s *InvitationService) heldRole(ctx context.Context, stmts AllStatements, entity *domain.Invitation, userID string) (string, error) {
	if entity.Type != domain.InvitationTypeProjectMember {
		return "", nil
	}
	return s.projectRole(ctx, stmts, entity.ProjectID, userID)
}

// lockForRedeem locks the project, as create does, then refuses a user who
// already has access. It returns the time read after the lock, which can wait.
func (s *InvitationService) lockForRedeem(ctx context.Context, stmts AllStatements, entity *domain.Invitation, userID string) (time.Time, error) {
	if err := stmts.LockProject(ctx, entity.ProjectID); err != nil {
		return time.Time{}, err
	}
	held, err := s.heldRole(ctx, stmts, entity, userID)
	if err != nil {
		return time.Time{}, err
	}
	if held != "" {
		return time.Time{}, domain.ErrInvitationAlreadyMember(held)
	}
	return time.Now().UTC(), nil
}

// Reject declines a pending invitation for userID.
func (s *InvitationService) Reject(ctx context.Context, token, userID string) (_ *Invitation, err error) {
	ctx, end := startSpan(ctx, "InvitationService.Reject")
	defer end(&err)

	var rejected *domain.Invitation
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		now := time.Now().UTC()
		entity, err := redeemable(ctx, stmts, token, userID, now)
		if err != nil {
			return err
		}
		if entity.Type == domain.InvitationTypeUserActivation {
			return domain.ErrInvitationRedeemViaFlow()
		}
		// An administrator cancels their own invitation instead.
		if entity.CreatedBy != nil && *entity.CreatedBy == userID {
			return domain.ErrInvitationSelfReject()
		}
		now, err = s.lockForRedeem(ctx, stmts, entity, userID)
		if err != nil {
			return err
		}
		rejected, err = stmts.ChangeInvitationStatus(ctx, entity.ProjectID, entity.ID, domain.InvitationStatusRejected, userID, now)
		if err != nil {
			return notPendingOnMiss(err)
		}
		return emitInvitationRejected(ctx, stmts, rejected, userID)
	})
	if err != nil {
		return nil, mapInvitationError(err, "failed to reject invitation")
	}
	// The metadata stays for administrators; the link holder doesn't see it.
	rejected.EncryptedMetadata = nil
	return &Invitation{Invitation: rejected}, nil
}

// redeemable is what lookup, accept and decline share: an active user and the
// pending invitation the token names.
func redeemable(ctx context.Context, stmts AllStatements, token, userID string, now time.Time) (*domain.Invitation, error) {
	if err := requireActiveRedeemer(ctx, stmts, userID); err != nil {
		return nil, err
	}
	return pendingInvitationByToken(ctx, stmts, token, now)
}

// requireActiveRedeemer refuses a session whose user was deactivated or
// removed: deactivation leaves sessions usable, and these calls run no
// authorization check that would catch it.
func requireActiveRedeemer(ctx context.Context, stmts AllStatements, userID string) error {
	home, err := stmts.GetResourceScope(ctx, userID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrAuthUnauthorized(nil)
		}
		return err
	}
	_, err = stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), home.ProjectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
		database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
	), UserQueryOptions{})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrAuthUnauthorized(nil)
		}
		return err
	}
	return nil
}

// pendingInvitationByToken finds the invitation a link's token redeems. An
// unknown token and a finished invitation miss alike.
func pendingInvitationByToken(ctx context.Context, stmts InvitationStatements, token string, now time.Time) (*domain.Invitation, error) {
	entity, err := stmts.GetInvitationByTokenHash(ctx, domain.HashSecret(token))
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrInvitationNotFound()
		}
		return nil, err
	}
	// The link's token names the invitation, so whoever presents it is in
	// the invitation's chain: the look at it, and the answer.
	audit.JoinCorrelation(ctx, entity.JourneyID)
	if entity.StatusAt(now) != domain.InvitationStatusPending {
		return nil, domain.ErrInvitationNotPending()
	}
	return entity, nil
}

func validateCreateInvitation(input *CreateInvitationInput) error {
	if input.ProjectID == "" {
		return domain.ErrInvitationInvalid().WithDetails("project_id is required")
	}
	switch input.Type {
	case domain.InvitationTypeProjectMember:
		if input.ProjectMember == nil {
			return domain.ErrInvitationInvalid().WithDetails("project_member is required")
		}
		if _, ok := allowedGrantRelations[input.ProjectMember.Relation]; !ok {
			return domain.ErrInvitationInvalid().WithDetails("relation must be viewer, editor or admin")
		}
		input.UserActivation = nil
	case domain.InvitationTypeUserActivation:
		if input.UserActivation == nil || strings.TrimSpace(input.UserActivation.UserID) == "" {
			return domain.ErrInvitationInvalid().WithDetails("user_activation.user_id is required")
		}
		input.UserActivation.UserID = strings.TrimSpace(input.UserActivation.UserID)
		input.ProjectMember = nil
	default:
		return domain.ErrNotImplemented()
	}
	input.ReplacesInvitationID = strings.TrimSpace(input.ReplacesInvitationID)
	if input.Metadata != nil {
		input.Metadata.Name = strings.TrimSpace(input.Metadata.Name)
		if input.Metadata.Name == "" || len([]rune(input.Metadata.Name)) > invitationMetadataMaxLen {
			return domain.ErrInvitationInvalid().WithDetails("metadata.name must be 1 to 200 characters")
		}
	}
	return nil
}

func (s *InvitationService) encryptMetadata(ctx context.Context, projectID string, metadata *domain.InvitationMetadata) (*string, error) {
	plain, err := json.Marshal(metadata)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode invitation metadata")
	}
	crypter, err := s.keys.GetProjectCrypter(ctx, projectID, domain.EncryptionKeyPurposeSecret)
	if err != nil {
		return nil, err
	}
	encrypted, err := crypter.Encrypt(string(plain))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encrypt invitation metadata")
	}
	return &encrypted, nil
}

// decryptInvitation reads an invitation's metadata with the key that wrote it.
func decryptInvitation(decrypter crypto.Decrypter, entity *domain.Invitation) (*Invitation, error) {
	item := &Invitation{Invitation: entity}
	if entity.EncryptedMetadata == nil {
		return item, nil
	}
	plain, err := decrypter.Decrypt(*entity.EncryptedMetadata)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to decrypt invitation metadata")
	}
	item.Metadata = new(domain.InvitationMetadata)
	if err := json.Unmarshal([]byte(plain), item.Metadata); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to decode invitation metadata")
	}
	return item, nil
}

func notPendingOnMiss(err error) error {
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return domain.ErrInvitationNotPending()
	}
	return err
}

func mapInvitationError(err error, internalMsg string) error {
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return domain.ErrInvitationNotFound()
	}
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	return domain.ErrInternal(err).WithMessage(internalMsg)
}

func emitInvitationCreated(ctx context.Context, stmts EventStatements, entity *domain.Invitation, replacesID string) error {
	payload := domain.InvitationCreatedPayload{
		Type:                 string(entity.Type),
		JourneyID:            entity.JourneyID,
		ReplacesInvitationID: replacesID,
		ExpiresAt:            entity.ExpiresAt,
	}
	if entity.ProjectMember != nil {
		payload.ProjectMember = &domain.InvitationProjectMemberPayload{Relation: entity.ProjectMember.Relation}
	}
	if entity.UserActivation != nil {
		payload.UserActivation = &domain.InvitationUserActivationPayload{UserID: entity.UserActivation.UserID}
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeInvitationCreated,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  entity.ProjectID,
		EntityType: "invitation",
		EntityID:   entity.ID,
		Payload:    payload,
	})
}

func emitInvitationAccepted(ctx context.Context, stmts EventStatements, entity *domain.Invitation, userID string) error {
	payload := domain.InvitationAcceptedPayload{
		Type:      string(entity.Type),
		JourneyID: entity.JourneyID,
		UserID:    userID,
	}
	if entity.UserActivation != nil {
		payload.UserActivation = &domain.InvitationUserActivationPayload{UserID: entity.UserActivation.UserID}
	}
	if entity.ProjectMember != nil {
		payload.ProjectMember = &domain.InvitationProjectMemberPayload{Relation: entity.ProjectMember.Relation}
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeInvitationAccepted,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  entity.ProjectID,
		EntityType: "invitation",
		EntityID:   entity.ID,
		Payload:    payload,
	})
}

func emitInvitationRejected(ctx context.Context, stmts EventStatements, entity *domain.Invitation, userID string) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeInvitationRejected,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  entity.ProjectID,
		EntityType: "invitation",
		EntityID:   entity.ID,
		Payload:    domain.InvitationRejectedPayload{JourneyID: entity.JourneyID, UserID: userID},
	})
}

func emitInvitationCancelled(ctx context.Context, stmts EventStatements, entity *domain.Invitation, reason, replacedBy string) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeInvitationCancelled,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  entity.ProjectID,
		EntityType: "invitation",
		EntityID:   entity.ID,
		Payload: domain.InvitationCancelledPayload{
			JourneyID:              entity.JourneyID,
			Reason:                 reason,
			ReplacedByInvitationID: replacedBy,
		},
	})
}
