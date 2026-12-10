package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/url"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ClaimService is the claim use-case surface (ADR 046): the server side of the
// init/poll/complete dance that attaches an unclaimed project to the claiming
// user's personal team. Handler wiring is Claim E2 (#612).
type ClaimService interface {
	// Init opens a single-use challenge for an unclaimed project, or hands out
	// the one already open: a project has at most one, and it lives until the
	// claim window ends (on-ramp.md §1). secretHash is the hex SHA-256 of the
	// presented project-secret bearer, computed by the handler; a new
	// challenge stores it so Status can verify proof of possession.
	Init(ctx context.Context, projectID, secretHash string) (*ClaimInitResult, error)
	// Required is claim.required for an unclaimed project: Init's link in
	// the error's details, for an operation that needs a claimed project.
	Required(ctx context.Context, projectID, secretHash string) error
	// Status reports the challenge state. challengeID is the plaintext token
	// from Init; secretHash must match the initiating secret's hash.
	Status(ctx context.Context, projectID, challengeID, secretHash string) (*ClaimStatusResult, error)
	// Complete spends the challenge and attaches the project to userID's
	// personal team in one transaction. userID comes from the platform-session
	// check (verifyClaimSession, C2).
	Complete(ctx context.Context, projectID, challengeID, userID string) (*ClaimCompleteResult, error)
	// Window reports when the project's claim window closes. Authorized by the
	// challenge alone, so the claim page can show the deadline before the
	// developer has signed in.
	Window(ctx context.Context, projectID, challengeID string) (*ClaimWindowResult, error)
}

type ClaimInitResult struct {
	// ClaimURL is the browser URL the developer opens; it embeds the plaintext
	// challenge token so the browser leg never needs the project secret.
	ClaimURL string
	// ChallengeID is the plaintext challenge token the CLI polls with.
	ChallengeID string
	ExpiresAt   time.Time
}

type ClaimStatusResult struct {
	Status domain.ClaimChallengeStatus
	// TeamID, ClaimedAt, and DashboardURL are set only when Status is
	// completed, reconstructed from the grant (claim state lives in the
	// permission engine, ADR 046 §1).
	TeamID       string
	ClaimedAt    time.Time
	DashboardURL string
}

type ClaimCompleteResult struct {
	ProjectID string
	TeamID    string
	ClaimedAt time.Time
}

type ClaimWindowResult struct {
	ExpiresAt time.Time
	// Expired is the server's own verdict, so a browser with a skewed clock
	// cannot decide the opposite of what the claim legs will enforce.
	Expired bool
}

type claimService struct {
	v2Pool *DB
	// keys encrypts an open challenge's token, so its link can be handed out
	// again, with the project's secret key.
	keys KeyService
	now  func() time.Time
	// consoleBaseURL is origin plus console path without a trailing slash,
	// e.g. "https://host/ui/console"; claim and dashboard URLs hang off it.
	consoleBaseURL    string
	platformProjectID string
}

var _ ClaimService = (*claimService)(nil)

// Caller-side statement dependencies: the exact slice of AllStatements the
// claim flow touches, so the future per-resource Statements split has its
// seam ready. The pool-level half (ClaimPool, Statementer[ClaimStatements])
// waits on go 1.27 generic methods; see the commented block in database.go.

// claimedProjectStatements is what the claimed-check reads (Init, Complete).
// The active owning-team grant is the claim source of truth (ADR 046 / 054 §2).
type claimedProjectStatements interface {
	GetProjectByID(ctx context.Context, id string) (*domain.Project, error)
	GetActiveOwningTeamGrant(ctx context.Context, projectID string) (*domain.AuthzAssignment, error)
}

// claimStatements is the claim service's full statement surface.
type claimStatements interface {
	claimedProjectStatements
	CreateChallenge(ctx context.Context, entity *domain.ClaimChallenge) error
	GetChallengeByID(ctx context.Context, projectID, id string) (*domain.ClaimChallenge, error)
	GetOpenChallenge(ctx context.Context, projectID string) (*domain.ClaimChallenge, error)
	MarkChallengeCompleted(ctx context.Context, projectID, id string) error
	SetProjectClaimWindowEnd(ctx context.Context, id string, end *time.Time) error
	GetPersonalTeamForUser(ctx context.Context, projectID, userID string) (*domain.Team, error)
	GetEarliestTeamMembership(ctx context.Context, projectID, userID string) (*domain.TeamMembership, error)
	CreateAuthzAssignment(ctx context.Context, assignment *domain.AuthzAssignment) error
	InsertEvent(ctx context.Context, event *domain.Event) error
}

// noPersonalTeamErr splits the resolver's single not-found into the two states
// behind it. GetPersonalTeamForUser collapses them because the claim is refused
// either way, but a caller has to tell them apart: "you hold no membership at
// all" resolves itself, since the next sign-in provisions one (#527), while a
// membership that exists but is not active will not be provisioned around.
//
// What clears the second depends on the status, which is why it travels with
// the error rather than being summarised in it: `removed` follows a team or
// user deactivation and needs someone to restore the user's access (a user
// deactivation cascades without touching their teams, so the team itself may
// still be active), while `pending` is an invitation the user can still accept.
//
// This refines a verdict already reached; it does not revisit it. The two reads
// take separate snapshots under read-committed, so provisioning or a
// reactivation committing in between can show an *active* membership here even
// though the resolver just refused the claim. Reporting "not active: active"
// would be self-contradictory, so an active membership falls back to the
// original verdict: the refusal is then transient and the next attempt sees the
// team. (The same fallback covers an active membership on a deactivated team,
// which DeactivateTeam's cascade to removed should already prevent.)
func (s *claimService) noPersonalTeamErr(ctx context.Context, stmts claimStatements, userID string) error {
	return personalTeamRefusal(ctx, stmts, s.platformProjectID, userID)
}

// personalTeamRefusal is the refusal for a person GetPersonalTeamForUser
// found no personal team for in platformProjectID, told apart as
// noPersonalTeamErr says. Creating a project for a person refuses the same
// way a claim does, since it attaches the project to the same team.
func personalTeamRefusal(ctx context.Context, stmts interface {
	GetEarliestTeamMembership(ctx context.Context, projectID, userID string) (*domain.TeamMembership, error)
}, platformProjectID, userID string) error {
	membership, err := stmts.GetEarliestTeamMembership(ctx, platformProjectID, userID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrClaimNoPersonalTeam()
		}
		return err
	}
	if membership.Status == domain.MembershipStatusActive {
		return domain.ErrClaimNoPersonalTeam()
	}
	return domain.ErrPersonalTeamNotActive(membership.Status.String())
}

// NewClaimService builds the claim service. platformProjectID is the project
// hosting the claiming humans' accounts and personal teams (ADR 046 §2).
func NewClaimService(v2Pool *DB, keys KeyService, consoleBaseURL, platformProjectID string) ClaimService {
	return &claimService{
		v2Pool:            v2Pool,
		keys:              keys,
		now:               time.Now,
		consoleBaseURL:    consoleBaseURL,
		platformProjectID: platformProjectID,
	}
}

func (s *claimService) Init(ctx context.Context, projectID, secretHash string) (_ *ClaimInitResult, err error) {
	ctx, end := startSpan(ctx, "ClaimService.Init")
	defer end(&err)

	var stmts claimStatements = s.v2Pool.Statements()
	project, grant, err := claimedProjectState(ctx, stmts, projectID)
	if err != nil {
		return nil, err
	}
	if grant != nil {
		return nil, s.alreadyClaimedErr(projectID, grant.PrincipalID)
	}
	if err := s.checkClaimWindow(project); err != nil {
		return nil, err
	}
	// Hand out the open challenge when there is one; open one otherwise. Two
	// inits racing both miss, and the second insert loses to the unique index
	// on open challenges: it reads the winner's.
	for attempt := 0; ; attempt++ {
		open, err := s.openChallenge(ctx, stmts, projectID)
		if err != nil {
			return nil, err
		}
		if open != nil {
			return open, nil
		}
		created, err := s.createChallenge(ctx, project, secretHash)
		if _, lost := errors.AsType[*database.UniqueError](err); lost && attempt == 0 {
			continue
		}
		return created, err
	}
}

// openChallenge is the project's open challenge as Init answers it, nil when
// none is open or the open one holds no token to hand out again.
func (s *claimService) openChallenge(ctx context.Context, stmts claimStatements, projectID string) (*ClaimInitResult, error) {
	challenge, err := stmts.GetOpenChallenge(ctx, projectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil
		}
		return nil, domain.ErrInternal(mapStorageError(err)).WithMessage("failed to load the open claim challenge")
	}
	if challenge.TokenEncrypted == "" {
		return nil, domain.ErrInternal(nil).WithMessage("open claim challenge without a token")
	}
	plain, err := decrypterOfWritingKey(ctx, s.keys).Decrypt(challenge.TokenEncrypted)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to decrypt the claim challenge")
	}
	audit.JoinCorrelation(ctx, challenge.CorrelationID)
	return s.initResult(projectID, plain, challenge.ExpiresAt), nil
}

// createChallenge opens the project's challenge, which expires when the claim
// window ends.
func (s *claimService) createChallenge(ctx context.Context, project *domain.Project, secretHash string) (*ClaimInitResult, error) {
	plain, id, err := domain.NewClaimChallengeToken()
	if err != nil {
		return nil, err
	}
	challenge, err := domain.NewClaimChallenge(id, project.ID, secretHash, claimWindowEnd(project))
	if err != nil {
		return nil, err
	}
	crypter, err := s.keys.GetProjectCrypter(ctx, project.ID, domain.EncryptionKeyPurposeSecret)
	if err != nil {
		return nil, err
	}
	if challenge.TokenEncrypted, err = crypter.Encrypt(plain); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encrypt the claim challenge")
	}
	// The challenge is a carrier: the polls for its status and the completion
	// in the browser reach the claim's chain through it.
	if challenge.CorrelationID, err = audit.EnsureCorrelation(ctx); err != nil {
		return nil, err
	}
	// The challenge and its event commit together, so an audit trail never
	// shows a claim that has no challenge, nor the reverse.
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().CreateChallenge(ctx, challenge); err != nil {
			return err
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeClaimChallengeCreated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  project.ID,
			EntityType: "claim_challenge",
			EntityID:   challenge.ID,
			Payload:    domain.ClaimChallengeCreatedPayload{ExpiresAt: challenge.ExpiresAt},
		})
	})
	if err != nil {
		err = mapStorageError(err)
		if ue, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil, ue
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to create claim challenge")
	}
	return s.initResult(project.ID, plain, challenge.ExpiresAt), nil
}

func (s *claimService) initResult(projectID, plain string, expiresAt time.Time) *ClaimInitResult {
	return &ClaimInitResult{
		ClaimURL: s.consoleBaseURL +
			"/claim?" +
			url.Values{"challenge_id": {plain}, "project_id": {projectID}}.Encode(),
		ChallengeID: plain,
		ExpiresAt:   expiresAt,
	}
}

func (s *claimService) Required(ctx context.Context, projectID, secretHash string) (err error) {
	ctx, end := startSpan(ctx, "ClaimService.Required")
	defer end(&err)

	res, err := s.Init(ctx, projectID, secretHash)
	if err != nil {
		return err
	}
	return domain.ErrClaimRequired(domain.ClaimRequiredDetails{
		ClaimURL:    res.ClaimURL,
		ChallengeID: res.ChallengeID,
		ExpiresAt:   res.ExpiresAt,
	})
}

func (s *claimService) Status(ctx context.Context, projectID, challengeID, secretHash string) (_ *ClaimStatusResult, err error) {
	ctx, end := startSpan(ctx, "ClaimService.Status")
	defer end(&err)

	var stmts claimStatements = s.v2Pool.Statements()
	challenge, err := stmts.GetChallengeByID(ctx, projectID, domain.HashClaimChallengeToken(challengeID))
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrClaimChallengeNotFound()
		}
		return nil, domain.ErrInternal(mapStorageError(err)).WithMessage("failed to load claim challenge")
	}
	// Proof of possession before anything else: a caller without the
	// initiating secret learns nothing about the challenge, not even expiry.
	// Constant-time comparison as defense in depth; both sides are SHA-256
	// hex digests, so equal length is the normal case.
	if subtle.ConstantTimeCompare([]byte(challenge.InitiatingSecretHash), []byte(secretHash)) == 0 {
		return nil, domain.ErrProjectPermissionDenied()
	}
	audit.JoinCorrelation(ctx, challenge.CorrelationID)
	// The grant, not the polled challenge, is the claim source of truth
	// (ADR 046 §1): a project claimed through another challenge reports
	// completed with its owning team — the poller's goal state is reached
	// either way — rather than a false expiry or closed-window verdict once
	// this challenge lapses or day 14 passes.
	project, grant, err := claimedProjectState(ctx, stmts, projectID)
	if err != nil {
		return nil, err
	}
	if grant != nil {
		return &ClaimStatusResult{
			Status:       domain.ClaimChallengeStatusCompleted,
			TeamID:       grant.PrincipalID,
			ClaimedAt:    grant.CreatedAt,
			DashboardURL: s.dashboardURL(projectID),
		}, nil
	}
	// A completed challenge wrote the grant in the same transaction, so a
	// completed challenge without one is corrupt state.
	if challenge.Status == domain.ClaimChallengeStatusCompleted {
		return nil, domain.ErrInternal(nil).WithMessage("completed claim challenge without a project-team grant")
	}
	// The closed window outranks challenge expiry: both answer 410, but a
	// fresh claim init recovers only from an expired challenge, so a polling
	// CLI must learn the final refusal, not the retryable one. Reachable when
	// the window closes between init and poll, since Init refuses to mint
	// once it is already closed.
	if err := s.checkClaimWindow(project); err != nil {
		return nil, err
	}
	if s.now().After(challenge.ExpiresAt) {
		return nil, domain.ErrProjectClaimExpired()
	}
	return &ClaimStatusResult{Status: domain.ClaimChallengeStatusPending}, nil
}

func (s *claimService) Complete(ctx context.Context, projectID, challengeID, userID string) (_ *ClaimCompleteResult, err error) {
	ctx, end := startSpan(ctx, "ClaimService.Complete")
	defer end(&err)

	challengeIDHash := domain.HashClaimChallengeToken(challengeID)
	var result *ClaimCompleteResult
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		var stmts claimStatements = tx.Statements()
		challenge, err := stmts.GetChallengeByID(ctx, projectID, challengeIDHash)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrClaimChallengeNotFound()
			}
			return err
		}
		audit.JoinCorrelation(ctx, challenge.CorrelationID)
		// The claimed-check runs before both expiry checks and also answers a
		// re-spent completed challenge: completion wrote the grant in this
		// same transaction shape, so a completed challenge always reports 409
		// with the owning team rather than 410 (matching the OpenAPI contract
		// and the api-mock).
		//
		// Two different pending challenges racing on one project cannot
		// double-write the grant: authz_assignments_one_owning_team keeps at
		// most one active owning-team row per project (ADR 054 §2), so the
		// losing insert conflicts and Complete's caller-side handler below
		// turns it into the same 409.
		project, grant, err := claimedProjectState(ctx, stmts, projectID)
		if err != nil {
			return err
		}
		if grant != nil {
			return s.alreadyClaimedErr(projectID, grant.PrincipalID)
		}
		// The closed window outranks challenge expiry, matching Status: both
		// answer 410, but a fresh claim init recovers only from an expired
		// challenge, so a both-expired complete must report the final refusal.
		if err := s.checkClaimWindow(project); err != nil {
			return err
		}
		if challenge.Status == domain.ClaimChallengeStatusPending && s.now().After(challenge.ExpiresAt) {
			return domain.ErrProjectClaimExpired()
		}
		team, err := stmts.GetPersonalTeamForUser(ctx, s.platformProjectID, userID)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return s.noPersonalTeamErr(ctx, stmts, userID)
			}
			return err
		}
		// Single-use guard: the pending→completed UPDATE serializes concurrent
		// completes of the same challenge; the loser sees no row and gets 410.
		if err := stmts.MarkChallengeCompleted(ctx, projectID, challengeIDHash); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrProjectClaimExpired()
			}
			return err
		}
		asgn := domain.NewClaimTeamAssignment(projectID, team.ID)
		if err := stmts.CreateAuthzAssignment(ctx, asgn); err != nil {
			return err
		}
		// A claimed project has no window: it never stops.
		if err := stmts.SetProjectClaimWindowEnd(ctx, projectID, nil); err != nil {
			return err
		}
		// claimed_by_user_id provenance (ADR 046 §1) lives on the audit event:
		// the grantor columns are reserved for delegations by a schema CHECK.
		actorType := domain.EventActorTypeHuman
		if err := audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeAuthzGranted,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  asgn.ProjectID,
			EntityType: "authz_assignment",
			EntityID:   asgn.ID,
			UserID:     asgn.PrincipalUserID(),
			ActorID:    &userID,
			ActorType:  &actorType,
			Payload: domain.AuthzGrantedPayload{
				PrincipalType: asgn.PrincipalType.String(),
				PrincipalID:   asgn.PrincipalID,
				Relation:      asgn.Relation,
			},
		}); err != nil {
			return err
		}
		teamID := team.ID
		if err := audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeClaimCompleted,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  projectID,
			EntityType: "claim_challenge",
			EntityID:   challengeIDHash,
			TeamID:     &teamID,
			UserID:     userID,
			ActorID:    &userID,
			ActorType:  &actorType,
			Payload:    domain.ClaimCompletedPayload{TeamID: teamID},
		}); err != nil {
			return err
		}
		if err := audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeProjectUpdated,
			Category:   domain.EventCategoryEntity,
			ProjectID:  projectID,
			EntityType: "project",
			EntityID:   projectID,
			TeamID:     &teamID,
			ActorID:    &userID,
			ActorType:  &actorType,
			Payload:    domain.ProjectUpdatedPayload{OwningTeamID: teamID},
		}); err != nil {
			return err
		}
		result = &ClaimCompleteResult{ProjectID: projectID, TeamID: team.ID, ClaimedAt: asgn.CreatedAt}
		return nil
	})
	if err != nil {
		err = mapStorageError(err)
		// A unique violation out of this transaction is the lost cross-challenge
		// claim race (authz_assignments_one_owning_team): the winner's grant
		// committed first. Re-read it for the 409's owning-team details.
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			if _, grant, terr := claimedProjectState(ctx, s.v2Pool.Statements(), projectID); terr == nil && grant != nil {
				return nil, s.alreadyClaimedErr(projectID, grant.PrincipalID)
			}
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to complete claim")
	}
	return result, nil
}

// Window is the browser-plane read behind the claim page's countdown. It is
// deliberately the thinnest claim leg there is: no secret, no session, no
// state written, and nothing returned but the deadline the other legs already
// enforce through checkClaimWindow.
//
// The challenge is the authorization, exactly as it is for Complete — but
// unlike Complete it is only matched, never spent, so reloading the page costs
// nothing. Every failure to match one collapses into the same not-found, so a
// caller guessing project ids cannot use this to discover which of them exist.
// An expired or already-completed challenge still answers: the page shows the
// window beside the outcome it is explaining, and the window is a property of
// the project rather than of the challenge.
func (s *claimService) Window(ctx context.Context, projectID, challengeID string) (_ *ClaimWindowResult, err error) {
	ctx, end := startSpan(ctx, "ClaimService.Window")
	defer end(&err)

	var stmts claimStatements = s.v2Pool.Statements()
	challenge, err := stmts.GetChallengeByID(ctx, projectID, domain.HashClaimChallengeToken(challengeID))
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrClaimChallengeNotFound()
		}
		return nil, domain.ErrInternal(mapStorageError(err)).WithMessage("failed to load claim challenge")
	}
	// Bind only after the challenge resolves so a made-up project ID writes
	// no request.api, and join its chain before the response is observed.
	audit.BindPublicRequest(ctx, projectID, "", "")
	audit.JoinCorrelation(ctx, challenge.CorrelationID)
	project, err := stmts.GetProjectByID(ctx, projectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrClaimChallengeNotFound()
		}
		return nil, domain.ErrInternal(mapStorageError(err)).WithMessage("failed to load project for claim window")
	}
	expiresAt := claimWindowEnd(project)
	return &ClaimWindowResult{ExpiresAt: expiresAt, Expired: !s.now().Before(expiresAt)}, nil
}

// claimedProjectState resolves the claim state every leg branches on: a
// missing project is ErrProjectNotFound, an unclaimed project (no active
// owning-team grant) is (project, nil, nil), a claimed project returns its
// active owning-team grant. The loaded project rides along so callers can
// enforce the claim window, and the full grant so Status can report the
// owning team and claim time without a second read.
// projectIsClaimed (event_claim.go) is deliberately not reused: events
// visibility treats a missing project as unclaimed, while claim needs the 404
// and the team id for the 409 details.
func claimedProjectState(ctx context.Context, stmts claimedProjectStatements, projectID string) (*domain.Project, *domain.AuthzAssignment, error) {
	project, err := stmts.GetProjectByID(ctx, projectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil, domain.ErrProjectNotFound()
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to load project for claim")
	}
	grant, err := stmts.GetActiveOwningTeamGrant(ctx, projectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return project, nil, nil
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to load claim grant for project")
	}
	return project, grant, nil
}

// checkClaimWindow enforces the claim window at claim time: once it ended the
// project can no longer be claimed; it is stopped, and the claims.lapse job
// deletes it (on-ramp.md §1). Callers order it after the already-claimed
// check so a claimed project keeps answering 409, not 410.
func (s *claimService) checkClaimWindow(project *domain.Project) error {
	if !s.now().Before(claimWindowEnd(project)) {
		return domain.ErrProjectClaimWindowExpired()
	}
	return nil
}

// claimWindowEnd is when an unclaimed project's claim window ends: its own
// record, or for a project created before the record, 14 days after
// creation.
func claimWindowEnd(project *domain.Project) time.Time {
	if project.ClaimWindowEndsAt != nil {
		return *project.ClaimWindowEndsAt
	}
	return project.CreatedAt.Add(domain.ClaimWindow)
}

func (s *claimService) alreadyClaimedErr(projectID, teamID string) error {
	return domain.ErrProjectAlreadyClaimed().WithDetails(domain.ClaimConflictDetails{
		TeamID:       teamID,
		DashboardURL: s.dashboardURL(projectID),
	})
}

func (s *claimService) dashboardURL(projectID string) string {
	return s.consoleBaseURL + "/projects/" + projectID
}
