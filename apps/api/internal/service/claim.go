package service

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ClaimService is the claim use-case surface (ADR 046): the server side of the
// init/poll/complete dance that attaches an unclaimed project to the claiming
// user's personal team. Handler wiring is Claim E2 (#612).
type ClaimService interface {
	// Init mints a single-use challenge for an unclaimed project. secretHash
	// is the hex SHA-256 of the presented project-secret bearer, computed by
	// the handler; it is stored so Status can verify proof of possession.
	Init(ctx context.Context, projectID string, secretHash domain.Hashed) (*ClaimInitResult, error)
	// Status reports the challenge state. challengeID is the plaintext token
	// from Init; secretHash must match the initiating secret's hash.
	Status(ctx context.Context, projectID, challengeID string, secretHash domain.Hashed) (*ClaimStatusResult, error)
	// Complete spends the challenge and attaches the project to the
	// personal team of input's person. In `all` it does both in one
	// transaction; on a cell (WithPlatformClaims) the platform records the
	// team first, and the cell then marks the project claimed (ADR 103 §11).
	Complete(ctx context.Context, input ClaimCompleteInput) (*ClaimCompleteResult, error)
	// ClaimCreated completes, on the platform, the claim of project, which
	// this cell has just created for the person credential stands for, and
	// marks it claimed here (ADR 103 §11). Only a cell claims this way
	// (WithPlatformClaims); without it, it is domain.ErrInternal. A
	// credential the platform refuses is cell.ErrRefused; any other error
	// leaves the project unclaimed, to be claimed later. teamID is the team
	// the create named to hold the project (ADR 054 §7), which the platform
	// holds to PlatformAccess.TeamToHold; empty, the person's personal team.
	// endpoint is where credential was presented: the platform checks again
	// that it was issued for it.
	ClaimCreated(ctx context.Context, project *domain.Project, credential string, endpoint cell.Endpoint, clientAddress, teamID string) (*ClaimCompleteResult, error)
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

// ClaimCompleteInput is a claim's completion: the project and challenge, the
// person userID the platform session stands for (verifyClaimSession), and,
// for the platform a cell completes it on, that session's credential and the
// client's address.
type ClaimCompleteInput struct {
	ProjectID     string
	ChallengeID   string
	UserID        string
	Credential    string
	ClientAddress string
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
	// access is the platform's access store, which records the team that
	// holds a claimed project (ADR 103 §4).
	access PlatformAccess
	// consoleBaseURL is origin plus console path without a trailing slash,
	// e.g. "https://host/ui/console"; claim and dashboard URLs hang off it.
	consoleBaseURL    string
	platformProjectID string
	// platform, when set, is the platform a cell completes claims on: the
	// platform records the holding team, and the cell marks the project
	// claimed in its registry (ADR 103 §11). Nil in `all`, which writes both
	// in one transaction.
	platform PlatformClaimer
}

// PlatformClaimer completes a claim on the platform, as a cell reaches it
// (ADR 103 §4, §11): cphttp.Client. A credential the platform refuses is
// cell.ErrRefused; a platform that cannot be reached a server fault.
type PlatformClaimer interface {
	CompleteClaim(ctx context.Context, req cell.ClaimCompleteRequest) (*cell.ClaimCompleteResponse, error)
	// CompleteClaimForTeam is CompleteClaim for a req that names the team to
	// hold the project (ADR 054 §7): the platform's refusal of that team is
	// domain.ErrTeamNotFound (TeamNotHoldableMessage) or domain.ErrTeamAdminRequired.
	CompleteClaimForTeam(ctx context.Context, req cell.ClaimCompleteRequest) (*cell.ClaimCompleteResponse, error)
	// ForgetProject drops the platform's answers the cell keeps about
	// projectID: those from before a claim give no grant on it.
	ForgetProject(projectID string)
}

// ClaimServiceOption configures the claim service.
type ClaimServiceOption func(*claimService)

// WithPlatformClaims has a cell complete claims on platform (ADR 103 §11)
// instead of writing the holding team itself.
func WithPlatformClaims(platform PlatformClaimer) ClaimServiceOption {
	return func(s *claimService) { s.platform = platform }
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
	GetProjectRegistryEntry(ctx context.Context, projectID string) (*domain.ProjectRegistryEntry, error)
}

// claimStatements is the claim service's full statement surface.
type claimStatements interface {
	claimedProjectStatements
	CreateChallenge(ctx context.Context, entity *domain.ClaimChallenge) error
	GetChallengeByID(ctx context.Context, projectID, id string) (*domain.ClaimChallenge, error)
	MarkChallengeCompleted(ctx context.Context, projectID, id string) error
	InsertEvent(ctx context.Context, event *domain.Event) error
}

// NewClaimService builds the claim service. platformProjectID is the project
// hosting the claiming humans' accounts and personal teams (ADR 046 §2).
func NewClaimService(v2Pool *DB, consoleBaseURL, platformProjectID string, opts ...ClaimServiceOption) ClaimService {
	s := &claimService{
		v2Pool:            v2Pool,
		access:            NewPlatformAccess(platformProjectID),
		consoleBaseURL:    consoleBaseURL,
		platformProjectID: platformProjectID,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *claimService) Init(ctx context.Context, projectID string, secretHash domain.Hashed) (_ *ClaimInitResult, err error) {
	ctx, end := startSpan(ctx, "ClaimService.Init")
	defer end(&err)

	var stmts claimStatements = s.v2Pool.Statements()
	project, grant, err := s.claimedProjectState(ctx, stmts, projectID)
	if err != nil {
		return nil, err
	}
	if grant != nil {
		return nil, s.alreadyClaimedErr(projectID, grant.PrincipalID)
	}
	if err := checkClaimWindow(project); err != nil {
		return nil, err
	}

	plain, id, err := domain.NewClaimChallengeToken()
	if err != nil {
		return nil, err
	}
	challenge, err := domain.NewClaimChallenge(id, projectID, secretHash, time.Now().UTC().Add(domain.ClaimChallengeTTL))
	if err != nil {
		return nil, err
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
			ProjectID:  projectID,
			EntityType: "claim_challenge",
			EntityID:   challenge.ID,
			Payload:    domain.ClaimChallengeCreatedPayload{ExpiresAt: challenge.ExpiresAt},
		})
	})
	if err != nil {
		err = mapStorageError(err)
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to create claim challenge")
	}
	return &ClaimInitResult{
		ClaimURL: s.consoleBaseURL +
			"/claim?" +
			url.Values{"challenge_id": {plain}, "project_id": {projectID}}.Encode(),
		ChallengeID: plain,
		ExpiresAt:   challenge.ExpiresAt,
	}, nil
}

func (s *claimService) Status(ctx context.Context, projectID, challengeID string, secretHash domain.Hashed) (_ *ClaimStatusResult, err error) {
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
	if !challenge.InitiatingSecretHash.Equal(secretHash) {
		return nil, domain.ErrProjectPermissionDenied()
	}
	audit.JoinCorrelation(ctx, challenge.CorrelationID)
	// The grant, not the polled challenge, is the claim source of truth
	// (ADR 046 §1): a project claimed through another challenge reports
	// completed with its owning team — the poller's goal state is reached
	// either way — rather than a false expiry or closed-window verdict once
	// this challenge lapses or day 14 passes.
	project, grant, err := s.claimedProjectState(ctx, stmts, projectID)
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
	if err := checkClaimWindow(project); err != nil {
		return nil, err
	}
	if time.Now().After(challenge.ExpiresAt) {
		return nil, domain.ErrProjectClaimExpired()
	}
	return &ClaimStatusResult{Status: domain.ClaimChallengeStatusPending}, nil
}

func (s *claimService) Complete(ctx context.Context, input ClaimCompleteInput) (_ *ClaimCompleteResult, err error) {
	ctx, end := startSpan(ctx, "ClaimService.Complete")
	defer end(&err)

	if s.platform != nil {
		return s.completeOnPlatform(ctx, input)
	}
	projectID, userID := input.ProjectID, input.UserID
	challengeIDHash := domain.HashClaimChallengeToken(input.ChallengeID)
	var result *ClaimCompleteResult
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		var stmts claimStatements = tx.Statements()
		if err := s.claimable(ctx, stmts, projectID, challengeIDHash); err != nil {
			return err
		}
		team, err := s.access.HoldingTeamFor(ctx, tx.Statements(), userID)
		if err != nil {
			return err
		}
		if err := markChallengeCompleted(ctx, stmts, projectID, challengeIDHash); err != nil {
			return err
		}
		// The platform records the team as holding the project (ADR 103 §4):
		// the grant, the registry's holding team and role_assignment.created
		// in its events. claimed_by_user_id provenance (ADR 046 §1) lives on
		// that event: the grantor columns are reserved for delegations by a
		// schema CHECK.
		asgn, err := s.access.Hold(ctx, tx.Statements(), projectID, team.ID, &userID)
		if err != nil {
			return err
		}
		if err := emitClaimCompleted(ctx, stmts, projectID, challengeIDHash, team.ID, userID); err != nil {
			return err
		}
		result = &ClaimCompleteResult{ProjectID: projectID, TeamID: team.ID, ClaimedAt: asgn.CreatedAt}
		return nil
	})
	if err != nil {
		return nil, s.completeError(ctx, projectID, err)
	}
	return result, nil
}

// completeOnPlatform is Complete on a cell (ADR 103 §11), in two steps:
// the platform checks the person's credential and records the team that
// holds the project (its registry entry and the grant); then the cell spends
// the challenge and marks the project claimed in its own registry. A repeat
// after the second step failed is answered by the platform as the first.
func (s *claimService) completeOnPlatform(ctx context.Context, input ClaimCompleteInput) (*ClaimCompleteResult, error) {
	projectID := input.ProjectID
	challengeIDHash := domain.HashClaimChallengeToken(input.ChallengeID)
	// Read, not locked: the platform's answer decides a race between two
	// claims, and the challenge is spent below.
	stmts := s.v2Pool.Statements()
	if err := s.claimable(ctx, stmts, projectID, challengeIDHash); err != nil {
		return nil, s.completeError(ctx, projectID, err)
	}
	project, err := stmts.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, s.completeError(ctx, projectID, err)
	}
	held, err := s.claimOnPlatform(ctx, project, input.Credential, cell.EndpointAPI, input.ClientAddress, "")
	if err != nil {
		return nil, s.completeError(ctx, projectID, err)
	}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := markChallengeCompleted(ctx, stmts, projectID, challengeIDHash); err != nil {
			return err
		}
		if err := markClaimedHere(ctx, stmts, held); err != nil {
			return err
		}
		return emitClaimCompleted(ctx, stmts, projectID, challengeIDHash, held.TeamID, input.UserID)
	})
	// The team holds the project on the platform from here, whatever this
	// cell recorded: what it kept from before gives no grant on it.
	s.platform.ForgetProject(projectID)
	if err != nil {
		return nil, s.completeError(ctx, projectID, err)
	}
	return &ClaimCompleteResult{ProjectID: projectID, TeamID: held.TeamID, ClaimedAt: held.ClaimedAt}, nil
}

func (s *claimService) ClaimCreated(ctx context.Context, project *domain.Project, credential string, endpoint cell.Endpoint, clientAddress, teamID string) (_ *ClaimCompleteResult, err error) {
	ctx, end := startSpan(ctx, "ClaimService.ClaimCreated")
	defer end(&err)

	if s.platform == nil {
		return nil, domain.ErrInternal(nil).WithMessage("this server claims a project it creates in the same transaction")
	}
	held, err := s.claimOnPlatform(ctx, project, credential, endpoint, clientAddress, teamID)
	if err != nil {
		return nil, err
	}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		return markClaimedHere(ctx, tx.Statements(), held)
	})
	s.platform.ForgetProject(project.ID)
	if err != nil {
		if de, ok := errors.AsType[domain.Error](mapStorageError(err)); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to mark the project claimed")
	}
	return &ClaimCompleteResult{ProjectID: project.ID, TeamID: held.TeamID, ClaimedAt: held.ClaimedAt}, nil
}

// claimOnPlatform is the platform's step of a claim on a cell (ADR 103 §4,
// §11): the platform checks credential for endpoint, records the project in its registry
// with its summary, and records teamID, or the person's personal team when it
// is empty, as holding it.
func (s *claimService) claimOnPlatform(ctx context.Context, project *domain.Project, credential string, endpoint cell.Endpoint, clientAddress, teamID string) (*cell.ClaimCompleteResponse, error) {
	req := cell.ClaimCompleteRequest{
		Credential:    credential,
		Endpoint:      endpoint,
		TeamID:        teamID,
		ClientAddress: clientAddress,
		Project: cell.ProjectSummary{
			ProjectID:   project.ID,
			Name:        project.Name,
			Origins:     domain.OriginPatterns(project.Origins),
			OriginKinds: domain.OriginKinds(project.Origins),
			CreatedAt:   project.CreatedAt,
			UpdatedAt:   project.UpdatedAt,
		},
	}
	if teamID != "" {
		return s.platform.CompleteClaimForTeam(ctx, req)
	}
	return s.platform.CompleteClaim(ctx, req)
}

// markClaimedHere is the cell's step of a claim (ADR 103 §11): its registry
// of projects records the team the platform said holds the project, which is
// what the cell reads its claim state from (claimedProjectState).
func markClaimedHere(ctx context.Context, stmts AllStatements, held *cell.ClaimCompleteResponse) error {
	if err := stmts.ClaimProjectRegistryEntry(ctx, held.ProjectID, held.TeamID, held.ClaimedAt); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to record the claim in the registry of projects")
	}
	return nil
}

// claimable refuses a claim of projectID with the challenge challengeIDHash
// unless it can complete: the challenge exists, the project is unclaimed,
// its window is open and the challenge has not expired. It joins the
// challenge's chain.
func (s *claimService) claimable(ctx context.Context, stmts claimStatements, projectID, challengeIDHash string) error {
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
	project, grant, err := s.claimedProjectState(ctx, stmts, projectID)
	if err != nil {
		return err
	}
	if grant != nil {
		return s.alreadyClaimedErr(projectID, grant.PrincipalID)
	}
	// The closed window outranks challenge expiry, matching Status: both
	// answer 410, but a fresh claim init recovers only from an expired
	// challenge, so a both-expired complete must report the final refusal.
	if err := checkClaimWindow(project); err != nil {
		return err
	}
	if challenge.Status == domain.ClaimChallengeStatusPending && time.Now().After(challenge.ExpiresAt) {
		return domain.ErrProjectClaimExpired()
	}
	return nil
}

// markChallengeCompleted spends the challenge. The pending→completed UPDATE
// serializes concurrent completes of the same challenge; the loser sees no
// row and gets 410.
func markChallengeCompleted(ctx context.Context, stmts claimStatements, projectID, challengeIDHash string) error {
	if err := stmts.MarkChallengeCompleted(ctx, projectID, challengeIDHash); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrProjectClaimExpired()
		}
		return err
	}
	return nil
}

// emitClaimCompleted records claim.completed in the project's events.
func emitClaimCompleted(ctx context.Context, stmts claimStatements, projectID, challengeIDHash, teamID, userID string) error {
	actorType := domain.EventActorTypeHuman
	return audit.Emit(ctx, stmts, audit.EmitSpec{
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
	})
}

// completeError is the answer to a completion that failed with err.
func (s *claimService) completeError(ctx context.Context, projectID string, err error) error {
	err = mapStorageError(err)
	// A unique violation out of this transaction is the lost cross-challenge
	// claim race (authz_assignments_one_owning_team): the winner's grant
	// committed first. Re-read it for the 409's owning-team details.
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		if _, grant, terr := s.claimedProjectState(ctx, s.v2Pool.Statements(), projectID); terr == nil && grant != nil {
			return s.alreadyClaimedErr(projectID, grant.PrincipalID)
		}
	}
	if errors.Is(err, cell.ErrRefused) {
		return err
	}
	if de, ok := errors.AsType[domain.Error](err); ok {
		// The platform's 409 names the team, not the cell's dashboard.
		if de.Code == domain.ErrProjectAlreadyClaimed().Code {
			if details, ok := de.Details.(domain.ClaimConflictDetails); ok && details.DashboardURL == "" {
				return s.alreadyClaimedErr(projectID, details.TeamID)
			}
		}
		return de
	}
	return domain.ErrInternal(err).WithMessage("failed to complete claim")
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
	expiresAt := project.CreatedAt.Add(domain.ClaimWindow)
	return &ClaimWindowResult{ExpiresAt: expiresAt, Expired: time.Now().After(expiresAt)}, nil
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
func (s *claimService) claimedProjectState(ctx context.Context, stmts claimedProjectStatements, projectID string) (*domain.Project, *domain.AuthzAssignment, error) {
	project, err := stmts.GetProjectByID(ctx, projectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil, domain.ErrProjectNotFound()
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to load project for claim")
	}
	grant, err := s.access.HoldingTeam(ctx, stmts, projectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
			return nil, nil, domain.ErrInternal(err).WithMessage("failed to load claim grant for project")
		}
		if s.platform == nil {
			return project, nil, nil
		}
		// A cell holds no grant of the platform: its registry of projects
		// records the team the platform said holds the project (ADR 103
		// §11), which stands in for the grant here.
		return s.claimedHere(ctx, stmts, project)
	}
	return project, grant, nil
}

// claimedHere is claimedProjectState on a cell for a project with no grant:
// claimed when the cell's registry entry names the team holding it.
func (s *claimService) claimedHere(ctx context.Context, stmts claimedProjectStatements, project *domain.Project) (*domain.Project, *domain.AuthzAssignment, error) {
	entry, err := stmts.GetProjectRegistryEntry(ctx, project.ID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return project, nil, nil
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to load the project's registry entry")
	}
	if entry.HoldingTeamID == "" {
		return project, nil, nil
	}
	held := &domain.AuthzAssignment{
		ProjectID:     project.ID,
		PrincipalType: domain.AuthzPrincipalTypeTeam,
		PrincipalID:   entry.HoldingTeamID,
	}
	if entry.ClaimedAt != nil {
		held.CreatedAt = *entry.ClaimedAt
	}
	return project, held, nil
}

// checkClaimWindow enforces the claim window at claim time: a project older
// than domain.ClaimWindow can no longer be claimed (nothing is deleted when
// the window closes, ADR 046 §Non-goals). Callers order it after the
// already-claimed check so a claimed project keeps answering 409, not 410.
func checkClaimWindow(project *domain.Project) error {
	if time.Now().After(project.CreatedAt.Add(domain.ClaimWindow)) {
		return domain.ErrProjectClaimWindowExpired()
	}
	return nil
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
