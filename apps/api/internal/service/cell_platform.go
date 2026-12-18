package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// CellCallService is the platform's side of the calls its cells make about
// their projects (ADR 103 §3, §4, §11): where a project is placed, a claim's
// completion, a project's summary and deletion, and the request.api events of
// platform people. The calling cell is the one whose signed assertion the
// platform accepted; every call refuses a project that is not placed on it.
type CellCallService struct {
	db     *DB
	access PlatformAccess
	// platformProjectID is the project the platform's people are homed in,
	// whose event list holds their request.api events.
	platformProjectID string
	// selfCell is the platform's own cell (its built-in one), whose projects
	// are rows of this database. A project of any other cell has, on the
	// platform, only a placeholder row its access hangs off.
	selfCell string
	now      func() time.Time
}

// NewCellCallService serves the cells' calls from db, a platform whose people
// sign in to platformProjectID and whose own cell is selfCell.
func NewCellCallService(db *DB, platformProjectID, selfCell string) *CellCallService {
	return &CellCallService{
		db:                db,
		access:            NewPlatformAccess(platformProjectID),
		platformProjectID: platformProjectID,
		selfCell:          selfCell,
		now:               time.Now,
	}
}

// ProjectCell is the cell projectID is placed on: the registry's, or, for a
// project the platform has not recorded yet (not claimed), the one its id
// names. Empty for an id that names no cell, such as the platform project's.
func (s *CellCallService) ProjectCell(ctx context.Context, projectID string) (_ string, err error) {
	ctx, end := startSpan(ctx, "CellCallService.ProjectCell")
	defer end(&err)

	entry, err := s.db.Statements().GetProjectRegistryEntry(ctx, projectID)
	if err == nil {
		return entry.CellID, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return "", domain.ErrInternal(err).WithMessage("failed to read the registry of projects")
	}
	cellID, _ := domain.ProjectCell(projectID)
	return cellID, nil
}

// placedOn refuses projectID unless it is placed on cellID: its id names that
// cell and, when the registry has it, the registry does too.
func placedOn(ctx context.Context, stmts AllStatements, projectID, cellID string) (*domain.ProjectRegistryEntry, error) {
	if named, ok := domain.ProjectCell(projectID); !ok || named != cellID {
		return nil, domain.ErrCellNotPlaced()
	}
	entry, err := stmts.GetProjectRegistryEntry(ctx, projectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to read the registry of projects")
	}
	if entry.CellID != cellID {
		return nil, domain.ErrCellNotPlaced()
	}
	return entry, nil
}

// CompleteClaim records, in one transaction, the project callingCell created
// and userID claims: its registry entry with req's summary, and the team that
// holds it through the platform's access store (ADR 103 §11). The team is
// req.TeamID, which userID must admin, or their personal team. A repeat for
// the same project and team answers as the first did; a project another team
// holds is domain.ErrProjectAlreadyClaimed.
func (s *CellCallService) CompleteClaim(ctx context.Context, callingCell, userID string, req cell.ClaimCompleteRequest) (_ *cell.ClaimCompleteResponse, err error) {
	ctx, end := startSpan(ctx, "CellCallService.CompleteClaim")
	defer end(&err)

	projectID := req.Project.ProjectID
	if userID == "" {
		return nil, domain.ErrClaimNoPersonalTeam()
	}
	var answer *cell.ClaimCompleteResponse
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if _, err := placedOn(ctx, stmts, projectID, callingCell); err != nil {
			return err
		}
		team, err := s.access.TeamToHold(ctx, stmts, userID, req.TeamID)
		if err != nil {
			return err
		}
		if err := checkTeamProjectLimit(ctx, stmts, team); err != nil {
			return err
		}
		held, err := s.access.HoldingTeam(ctx, stmts, projectID)
		switch {
		case err == nil && held.PrincipalID == team.ID:
			// The same claim again: the cell lost the first answer.
			answer = &cell.ClaimCompleteResponse{ProjectID: projectID, TeamID: team.ID, ClaimedAt: held.CreatedAt}
			return nil
		case err == nil:
			return domain.ErrProjectAlreadyClaimed().WithDetails(domain.ClaimConflictDetails{TeamID: held.PrincipalID})
		default:
			if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
				return domain.ErrInternal(err).WithMessage("failed to read the team holding the project")
			}
		}
		if err := s.ensureProjectRow(ctx, stmts, callingCell, req.Project); err != nil {
			return err
		}
		entry, err := registryEntry(req.Project, callingCell)
		if err != nil {
			return err
		}
		if err := stmts.PutProjectRegistryEntry(ctx, entry); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to record the project in the registry of projects")
		}
		asgn, err := s.access.Hold(ctx, stmts, projectID, team.ID, &userID)
		if err != nil {
			return err
		}
		answer = &cell.ClaimCompleteResponse{ProjectID: projectID, TeamID: team.ID, ClaimedAt: asgn.CreatedAt}
		return nil
	})
	if err != nil {
		err = mapStorageError(err)
		// Two claims of one project at once: the loser's grant conflicts
		// (authz_assignments_one_owning_team); answer it as a repeat.
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			held, herr := s.access.HoldingTeam(ctx, s.db.Statements(), projectID)
			if herr == nil {
				if req.TeamID == "" || held.PrincipalID == req.TeamID {
					return s.CompleteClaim(ctx, callingCell, userID, req)
				}
				return nil, domain.ErrProjectAlreadyClaimed().WithDetails(domain.ClaimConflictDetails{TeamID: held.PrincipalID})
			}
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to complete the claim")
	}
	return answer, nil
}

// ProjectHolders is the team holding each of projectIDs a team holds on the
// platform: its owning-team grant, and when it was given. Each id names
// callingCell (holdersHandler checks it), and one the registry places on
// another cell is refused. A project the platform does not know, or knows
// unheld, is left out: the cell may delete it once its window has passed.
func (s *CellCallService) ProjectHolders(ctx context.Context, callingCell string, projectIDs []string) (_ []cell.ProjectHolder, err error) {
	ctx, end := startSpan(ctx, "CellCallService.ProjectHolders")
	defer end(&err)

	stmts := s.db.Statements()
	var holders []cell.ProjectHolder
	for _, projectID := range projectIDs {
		if _, err := placedOn(ctx, stmts, projectID, callingCell); err != nil {
			return nil, err
		}
		held, err := s.access.HoldingTeam(ctx, stmts, projectID)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				continue
			}
			return nil, domain.ErrInternal(err).WithMessage("failed to read the team holding the project")
		}
		holders = append(holders, cell.ProjectHolder{ProjectID: projectID, TeamID: held.PrincipalID, ClaimedAt: held.CreatedAt})
	}
	return holders, nil
}

// CellState is callingCell's state and the cells new projects are created
// in, the platform's active ones (ADR 103 §11): a cell that is not one of
// them takes no new project.
func (s *CellCallService) CellState(ctx context.Context, callingCell string) (_ *cell.CellStateResponse, err error) {
	ctx, end := startSpan(ctx, "CellCallService.CellState")
	defer end(&err)

	cells, err := s.db.Statements().ListCells(ctx)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the cells")
	}
	answer := &cell.CellStateResponse{CellID: callingCell, Residencies: []string{}}
	for _, c := range cells {
		if c.ID == callingCell {
			answer.State = c.State
		}
		if c.State == cell.CellActive {
			answer.Residencies = append(answer.Residencies, c.ID)
		}
	}
	return answer, nil
}

// checkTeamProjectLimit is where the platform checks a team's limits before
// it holds one more project (ADR 103 §11). No limit on the projects a team
// holds exists yet, so it allows every claim.
func checkTeamProjectLimit(context.Context, AllStatements, *domain.Team) error {
	return nil
}

// ensureProjectRow makes sure the platform's database has a row for the
// project, which the roles on it hang off (authz_assignments references
// projects). A project of the platform's own cell is a row already; one of
// another cell gets a placeholder: its id and name, no keys, no origins and
// no data. The cell holds the project; nothing on the platform serves it
// (ADR 103 §8 routes its paths to its cell), and its deletion removes the
// placeholder.
func (s *CellCallService) ensureProjectRow(ctx context.Context, stmts AllStatements, callingCell string, summary cell.ProjectSummary) error {
	_, err := stmts.GetProjectByID(ctx, summary.ProjectID)
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return domain.ErrInternal(err).WithMessage("failed to read the project")
	}
	if callingCell == s.selfCell {
		// The platform's own cell writes its projects in this database.
		return domain.ErrProjectNotFound()
	}
	name := summary.Name
	if strings.TrimSpace(name) == "" {
		name = summary.ProjectID
	}
	placeholder := &domain.Project{ID: summary.ProjectID, Name: name}
	if err := stmts.CreateProject(ctx, placeholder); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to record the project the claim is for")
	}
	return nil
}

// registryEntry is the registry's entry for a project cellID holds, as its
// summary describes it.
func registryEntry(summary cell.ProjectSummary, cellID string) (*domain.ProjectRegistryEntry, error) {
	if summary.ProjectID == "" {
		return nil, domain.ErrRequestInvalid().WithDetails("the project has no id")
	}
	return &domain.ProjectRegistryEntry{
		ProjectID: summary.ProjectID,
		CellID:    cellID,
		Name:      summary.Name,
		Origins:   domain.RegistryOrigins(summary.Origins, summary.OriginKinds),
		CreatedAt: summary.CreatedAt,
		UpdatedAt: summary.UpdatedAt,
	}, nil
}

// UpdateSummary carries a project's name and origins into its registry entry
// (ADR 103 §4). A project the platform has not recorded (not claimed yet) is
// left alone: its claim brings the summary. A summary older than the entry's
// is a late delivery and changes nothing.
func (s *CellCallService) UpdateSummary(ctx context.Context, callingCell string, summary cell.ProjectSummary) (err error) {
	ctx, end := startSpan(ctx, "CellCallService.UpdateSummary")
	defer end(&err)

	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		entry, err := placedOn(ctx, stmts, summary.ProjectID, callingCell)
		if err != nil || entry == nil {
			return err
		}
		if summary.UpdatedAt.Before(entry.UpdatedAt) {
			return nil
		}
		origins := domain.RegistryOrigins(summary.Origins, summary.OriginKinds)
		if err := stmts.UpdateProjectRegistrySummary(ctx, summary.ProjectID, summary.Name, origins, summary.UpdatedAt); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to update the project in the registry of projects")
		}
		return nil
	})
	return cellCallError(err, "failed to update the project's summary")
}

// DeleteProject drops what the platform keeps of a project its cell deleted
// (ADR 103 §4): every role a platform principal holds on it, through the
// platform's access store, its registry entry and, for a project of another
// cell, its placeholder row. A project it knows nothing of is done already.
func (s *CellCallService) DeleteProject(ctx context.Context, callingCell string, deletion cell.ProjectDeletion) (err error) {
	ctx, end := startSpan(ctx, "CellCallService.DeleteProject")
	defer end(&err)

	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if _, err := placedOn(ctx, stmts, deletion.ProjectID, callingCell); err != nil {
			return err
		}
		if err := s.access.DropProject(ctx, stmts, deletion.ProjectID); err != nil {
			return err
		}
		if callingCell == s.selfCell {
			// The cell deleted the row itself, in this database.
			return nil
		}
		if _, err := stmts.DeleteProjectByID(ctx, deletion.ProjectID); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to remove the project's placeholder")
		}
		return nil
	})
	return cellCallError(err, "failed to drop the project")
}

// StoreEvents stores request.api events of platform people, which a cell
// recorded, in their home project's event list (ADR 103 §4, ADR 075 §5). An
// event whose id is stored already is skipped, so a batch sent again stores
// nothing twice.
func (s *CellCallService) StoreEvents(ctx context.Context, callingCell string, batch []cell.Event) (err error) {
	ctx, end := startSpan(ctx, "CellCallService.StoreEvents")
	defer end(&err)

	if len(batch) > cell.MaxEventsBatch {
		return domain.ErrRequestInvalid().WithDetails("too many events in one batch")
	}
	events := make([]*domain.Event, 0, len(batch))
	for _, wire := range batch {
		ev, err := s.eventFromWire(wire)
		if err != nil {
			return err
		}
		events = append(events, ev)
	}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		fresh := make([]*domain.Event, 0, len(events))
		seen := make(map[string]bool, len(events))
		for _, ev := range events {
			if seen[ev.ID] {
				continue
			}
			seen[ev.ID] = true
			_, err := stmts.GetEventByID(ctx, ev.ProjectID, ev.ID)
			if err == nil {
				continue
			}
			if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok && !errors.Is(err, domain.ErrEventNotFound()) {
				return err
			}
			copied := *ev
			fresh = append(fresh, &copied)
		}
		return stmts.InsertEvents(ctx, fresh)
	})
	return cellCallError(err, "failed to store the cell's events")
}

// eventFromWire is the event a cell sent, held to what a cell may send: a
// request.api event of a person homed in the platform project, with its id.
func (s *CellCallService) eventFromWire(wire cell.Event) (*domain.Event, error) {
	switch {
	case wire.ID == "" || !strings.HasPrefix(wire.ID, string(domain.PrefixEvent)+"_"):
		return nil, domain.ErrRequestInvalid().WithDetails("an event has no event id")
	case domain.EventType(wire.Type) != domain.EventTypeRequestAPI:
		return nil, domain.ErrRequestInvalid().WithDetails("a cell sends only request.api events")
	case wire.ProjectID != s.platformProjectID:
		return nil, domain.ErrRequestInvalid().WithDetails("an event is not of a person homed in the platform project")
	case !json.Valid(wire.Payload):
		return nil, domain.ErrRequestInvalid().WithDetails("an event's payload is not JSON")
	case len(wire.Metadata) > 0 && !json.Valid(wire.Metadata):
		return nil, domain.ErrRequestInvalid().WithDetails("an event's metadata is not JSON")
	}
	ev := &domain.Event{
		ProjectID:      wire.ProjectID,
		ID:             wire.ID,
		EventType:      domain.EventTypeRequestAPI,
		Category:       domain.EventCategoryRequest,
		ActorID:        optional(wire.ActorID),
		UserID:         optional(wire.UserID),
		ClientID:       wire.ClientID,
		TokenID:        wire.TokenID,
		DelegationType: wire.DelegationType,
		DelegationID:   wire.DelegationID,
		RequestID:      optional(wire.RequestID),
		SessionID:      optional(wire.SessionID),
		CorrelationID:  optional(wire.CorrelationID),
		Payload:        wire.Payload,
		Metadata:       wire.Metadata,
	}
	if wire.ActorType != "" {
		actorType := domain.EventActorType(wire.ActorType)
		ev.ActorType = &actorType
	}
	var request domain.RequestAPIPayload
	if err := json.Unmarshal(wire.Payload, &request); err == nil {
		ev.OperationID, ev.StatusClass = request.Indexed()
	}
	// The event keeps when it happened on the cell, not when it arrived.
	if wait := s.now().Sub(wire.OccurredAt); !wire.OccurredAt.IsZero() && wait > 0 {
		ev.OccurredAtWait = wait
	}
	return ev, nil
}

// EventToWire is the request.api event ev as a cell sends it to the platform.
func EventToWire(ev *domain.Event) cell.Event {
	wire := cell.Event{
		ID:             ev.ID,
		Type:           string(ev.EventType),
		OccurredAt:     ev.OccurredAt,
		Payload:        ev.Payload,
		ProjectID:      ev.ProjectID,
		Category:       string(ev.Category),
		ActorID:        deref(ev.ActorID),
		UserID:         deref(ev.UserID),
		ClientID:       ev.ClientID,
		TokenID:        ev.TokenID,
		DelegationType: ev.DelegationType,
		DelegationID:   ev.DelegationID,
		RequestID:      deref(ev.RequestID),
		SessionID:      deref(ev.SessionID),
		CorrelationID:  deref(ev.CorrelationID),
		Metadata:       ev.Metadata,
	}
	if ev.ActorType != nil {
		wire.ActorType = string(*ev.ActorType)
	}
	if wire.OccurredAt.IsZero() {
		wire.OccurredAt = time.Now().Add(-ev.OccurredAtWait).UTC()
	}
	return wire
}

// cellCallError keeps a domain error as it is and turns anything else into
// an internal error with message.
func cellCallError(err error, message string) error {
	if err == nil {
		return nil
	}
	err = mapStorageError(err)
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	return domain.ErrInternal(err).WithMessage(message)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
