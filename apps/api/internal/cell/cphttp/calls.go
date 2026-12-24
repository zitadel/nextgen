package cphttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// CellCalls is the platform's side of the calls a cell makes about its
// projects (ADR 103 §3, §4, §11). cellID is always the calling cell, whose
// assertion [Verified] accepted; each refuses a project that is not placed
// on it with domain.ErrCellNotPlaced.
type CellCalls interface {
	// ProjectCell is the cell projectID is placed on: the registry's, or,
	// for a project not recorded yet, the one its id names; "" for none.
	ProjectCell(ctx context.Context, projectID string) (string, error)
	// CompleteClaim records the project and the team holding it, for the
	// person userID the claim's credential stands for.
	CompleteClaim(ctx context.Context, cellID, userID string, req cell.ClaimCompleteRequest) (*cell.ClaimCompleteResponse, error)
	// UpdateSummary updates the project's summary in the registry.
	UpdateSummary(ctx context.Context, cellID string, summary cell.ProjectSummary) error
	// DeleteProject drops the registry entry and every platform role on the
	// project.
	DeleteProject(ctx context.Context, cellID string, deletion cell.ProjectDeletion) error
	// StoreEvents stores request.api events of platform people.
	StoreEvents(ctx context.Context, cellID string, events []cell.Event) error
	// ProjectHolders is the team holding each project of projectIDs a team
	// holds, each of which the calling cell's id names.
	ProjectHolders(ctx context.Context, cellID string, projectIDs []string) ([]cell.ProjectHolder, error)
	// CellState is the calling cell's state and the cells new projects are
	// created in.
	CellState(ctx context.Context, cellID string) (*cell.CellStateResponse, error)
}

// placedAuthorizeHandler is /_cp/v1/authorize on the platform: it answers
// only for a project placed on the calling cell, and, for a question naming
// no project, the principal alone.
type placedAuthorizeHandler struct {
	authority cell.PlatformAuthority
	cells     CellCalls
}

func (h placedAuthorizeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req cell.AuthorizeRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Credential == "" || (req.Endpoint != cell.EndpointAPI && req.Endpoint != cell.EndpointMCP) {
		writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the question is not an authorize request")
		return
	}
	if req.ProjectID != "" && !h.placed(w, r, req.ProjectID) {
		return
	}
	answer, err := h.authority.Authorize(r.Context(), req)
	if err != nil {
		writeCallError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

// placed answers 403 cell.not_placed, and false, unless projectID is placed
// on the calling cell.
func (h placedAuthorizeHandler) placed(w http.ResponseWriter, r *http.Request, projectID string) bool {
	caller, _ := CallingCell(r.Context())
	if h.cells == nil {
		writeError(w, http.StatusForbidden, cell.ErrCodeNotPlaced, "the project is not placed on the calling cell")
		return false
	}
	placedOn, err := h.cells.ProjectCell(r.Context(), projectID)
	if err != nil {
		writeFault(w, err)
		return false
	}
	if placedOn == "" || placedOn != caller {
		writeError(w, http.StatusForbidden, cell.ErrCodeNotPlaced, "the project is not placed on the calling cell")
		return false
	}
	return true
}

// claimHandler serves /_cp/v1/claims/complete: the person's credential is
// verified by the platform's own authority, never taken from the cell.
type claimHandler struct {
	authority cell.PlatformAuthority
	cells     CellCalls
}

func (h claimHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	caller, _ := CallingCell(r.Context())
	var req cell.ClaimCompleteRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Credential == "" || req.Project.ProjectID == "" {
		writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the claim names no credential or no project")
		return
	}
	endpoint := cmp.Or(req.Endpoint, cell.EndpointAPI)
	if endpoint != cell.EndpointAPI && endpoint != cell.EndpointMCP {
		writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the claim names an unknown endpoint")
		return
	}
	if named, ok := domain.ProjectCell(req.Project.ProjectID); !ok || named != caller {
		writeError(w, http.StatusForbidden, cell.ErrCodeNotPlaced, "the project is not placed on the calling cell")
		return
	}
	answer, err := h.authority.Authorize(r.Context(), cell.AuthorizeRequest{
		Credential: req.Credential, Endpoint: endpoint, ClientAddress: req.ClientAddress,
	})
	if err != nil {
		writeCallError(w, err)
		return
	}
	if answer.Principal.UserID == "" || !answer.Principal.Active {
		writeError(w, http.StatusUnauthorized, codeRefused, "the credential is no active person's")
		return
	}
	done, err := h.cells.CompleteClaim(r.Context(), caller, answer.Principal.UserID, req)
	if err != nil {
		writeCallError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, done)
}

type summaryHandler struct{ cells CellCalls }

func (h summaryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	caller, _ := CallingCell(r.Context())
	var summary cell.ProjectSummary
	if !decode(w, r, &summary) {
		return
	}
	if summary.ProjectID != r.PathValue("project_id") {
		writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the summary is not of the path's project")
		return
	}
	if err := h.cells.UpdateSummary(r.Context(), caller, summary); err != nil {
		writeCallError(w, err)
		return
	}
	writeNoContent(w)
}

type deletionHandler struct{ cells CellCalls }

func (h deletionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	caller, _ := CallingCell(r.Context())
	var deletion cell.ProjectDeletion
	if !decode(w, r, &deletion) {
		return
	}
	if deletion.ProjectID != r.PathValue("project_id") {
		writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the deletion is not of the path's project")
		return
	}
	if err := h.cells.DeleteProject(r.Context(), caller, deletion); err != nil {
		writeCallError(w, err)
		return
	}
	writeNoContent(w)
}

type cellStateHandler struct{ cells CellCalls }

func (h cellStateHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	caller, _ := CallingCell(r.Context())
	var empty struct{}
	if !decode(w, r, &empty) {
		return
	}
	state, err := h.cells.CellState(r.Context(), caller)
	if err != nil {
		writeCallError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

type eventsHandler struct{ cells CellCalls }

func (h eventsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	caller, _ := CallingCell(r.Context())
	var batch cell.EventsBatch
	if !decode(w, r, &batch) {
		return
	}
	if len(batch.Events) > cell.MaxEventsBatch {
		writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the batch holds too many events")
		return
	}
	if err := h.cells.StoreEvents(r.Context(), caller, batch.Events); err != nil {
		writeCallError(w, err)
		return
	}
	writeNoContent(w)
}

// holdersHandler is /_cp/v1/projects/holders: which team holds each of the
// calling cell's projects the question names. A project another cell's id
// names is refused, as every call about a project is.
type holdersHandler struct{ cells CellCalls }

func (h holdersHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	caller, _ := CallingCell(r.Context())
	var req cell.ProjectHoldersRequest
	if !decode(w, r, &req) {
		return
	}
	if len(req.ProjectIDs) > cell.MaxProjectHolders {
		writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the question names too many projects")
		return
	}
	for _, id := range req.ProjectIDs {
		if named, ok := domain.ProjectCell(id); !ok || named != caller {
			writeError(w, http.StatusForbidden, cell.ErrCodeNotPlaced, "a project is not placed on the calling cell")
			return
		}
	}
	holders, err := h.cells.ProjectHolders(r.Context(), caller, req.ProjectIDs)
	if err != nil {
		writeCallError(w, err)
		return
	}
	if holders == nil {
		holders = []cell.ProjectHolder{}
	}
	writeJSON(w, http.StatusOK, cell.ProjectHoldersResponse{Holders: holders})
}

// writeCallError answers err: the platform's refusal of the credential is
// 401, a refusal of the call (an error that is no server fault) a 4xx with
// its code, and a server fault what writeFault answers (internal/AGENTS.md,
// Errors).
func writeCallError(w http.ResponseWriter, err error) {
	if errors.Is(err, cell.ErrRefused) {
		writeError(w, http.StatusUnauthorized, codeRefused, "the platform refused the credential")
		return
	}
	e, ok := errors.AsType[domain.Error](err)
	if !ok || domain.IsServerFault(err) {
		writeFault(w, err)
		return
	}
	switch e.Code {
	case domain.ErrRequestInvalid().Code:
		writeFault(w, err)
	case domain.ErrProjectAlreadyClaimed().Code:
		writeRefusal(w, http.StatusConflict, e)
	case domain.ErrTeamNotFound().Code, domain.ErrProjectNotFound().Code:
		writeError(w, http.StatusNotFound, e.Code, e.Message)
	default:
		writeRefusal(w, http.StatusForbidden, e)
	}
}

// writeRefusal answers e with status, its details included, which the cell
// passes on to its caller (claimRefusal).
func writeRefusal(w http.ResponseWriter, status int, e domain.Error) {
	body := errorBody{Code: e.Code, Message: e.Message}
	if e.Details != nil {
		body.Details, _ = json.Marshal(e.Details)
	}
	writeJSON(w, status, body)
}

func writeNoContent(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// CallError is the platform's refusal of a cell's call: an answer with a
// 4xx status other than the refusal of the credential. The cell's outbox
// keeps the call and sends it again; a claim tells the person.
type CallError struct {
	Status  int
	Code    string
	Message string
	Details json.RawMessage
}

func (e *CallError) Error() string {
	return fmt.Sprintf("cphttp: the platform refused the call (%d %s): %s", e.Status, e.Code, e.Message)
}

// call posts v to path and reads a 2xx answer into out, when set. A refused
// credential is cell.ErrRefused, another 4xx a [*CallError], and a platform
// that does not answer, or answers 5xx, domain.ErrPlatformUnavailable.
func (c *Client) call(ctx context.Context, timeout time.Duration, path string, v, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	status, raw, err := c.send(ctx, path, v)
	if err != nil {
		return err
	}
	switch {
	case status >= 200 && status < 300:
		if out != nil {
			if err := json.Unmarshal(raw, out); err != nil {
				return unavailable(fmt.Errorf("decode the answer: %w", err))
			}
		}
		return nil
	case status >= 400 && status < 500:
		var e errorBody
		_ = json.Unmarshal(raw, &e)
		if status == http.StatusUnauthorized && e.Code == codeRefused {
			return fmt.Errorf("%w (%s)", cell.ErrRefused, e.Message)
		}
		return &CallError{Status: status, Code: e.Code, Message: e.Message, Details: e.Details}
	}
	return unavailable(fmt.Errorf("the platform answered %d", status))
}

// callTimeout bounds the calls the outbox sends and a claim's completion,
// which nobody's every request waits for.
const callTimeout = 10 * time.Second

// CompleteClaim asks the platform to record the claim of req's project for
// the person req's credential stands for (ADR 103 §11). A refused credential
// is cell.ErrRefused; the platform's refusal of the claim is the domain
// error it answered with (claimRefusal); a platform that does not answer is
// domain.ErrPlatformUnavailable.
func (c *Client) CompleteClaim(ctx context.Context, req cell.ClaimCompleteRequest) (*cell.ClaimCompleteResponse, error) {
	var done cell.ClaimCompleteResponse
	if err := c.call(ctx, callTimeout, cell.PathClaimComplete, req, &done); err != nil {
		if refused, ok := errors.AsType[*CallError](err); ok {
			return nil, claimRefusal(refused)
		}
		return nil, err
	}
	return &done, nil
}

// CompleteClaimForTeam is CompleteClaim for a req that names the team to
// hold the project (ADR 054 §7): the platform's refusal of that team is the
// domain error it answered with (teamClaimRefusal).
func (c *Client) CompleteClaimForTeam(ctx context.Context, req cell.ClaimCompleteRequest) (*cell.ClaimCompleteResponse, error) {
	var done cell.ClaimCompleteResponse
	if err := c.call(ctx, callTimeout, cell.PathClaimComplete, req, &done); err != nil {
		if refused, ok := errors.AsType[*CallError](err); ok {
			return nil, teamClaimRefusal(refused)
		}
		return nil, err
	}
	return &done, nil
}

// teamClaimRefusal is claimRefusal for a claim that names its team: the
// platform refuses a team the person cannot see with team.team_not_found and
// one they do not admin with team.admin_required (PlatformAccess.TeamToHold).
func teamClaimRefusal(e *CallError) error {
	switch e.Code {
	case domain.ErrTeamNotFound().Code:
		return domain.ErrTeamNotFound().WithMessage(domain.TeamNotHoldableMessage)
	case domain.ErrTeamAdminRequired().Code:
		return domain.ErrTeamAdminRequired()
	}
	return claimRefusal(e)
}

// claimRefusal is the domain error of the platform's refusal of a claim, as
// the cell answers it: the codes the platform refuses a claim of the
// person's personal team with (CellCallService.CompleteClaim). Any other is
// a server fault: the cell sent what the platform could not take (a claim of
// the personal team names no team, so only one that does is refused with a
// team's codes, teamClaimRefusal).
func claimRefusal(e *CallError) error {
	switch e.Code {
	case domain.ErrProjectAlreadyClaimed().Code:
		var details domain.ClaimConflictDetails
		_ = json.Unmarshal(e.Details, &details)
		// The cell's own dashboard URL replaces the platform's.
		return domain.ErrProjectAlreadyClaimed().WithDetails(domain.ClaimConflictDetails{TeamID: details.TeamID})
	case domain.ErrClaimNoPersonalTeam().Code:
		return domain.ErrClaimNoPersonalTeam()
	case domain.ErrPersonalTeamNotActive("").Code:
		var details domain.PersonalTeamNotActiveDetails
		_ = json.Unmarshal(e.Details, &details)
		return domain.ErrPersonalTeamNotActive(details.MembershipStatus)
	}
	return domain.ErrInternal(e).WithMessage("the platform refused the claim")
}

// SendSummary sends a project's summary.
func (c *Client) SendSummary(ctx context.Context, summary cell.ProjectSummary) error {
	return c.call(ctx, callTimeout, projectPath(cell.PathProjectSummary, summary.ProjectID), summary, nil)
}

// SendDeletion tells the platform a project is gone.
func (c *Client) SendDeletion(ctx context.Context, deletion cell.ProjectDeletion) error {
	return c.call(ctx, callTimeout, projectPath(cell.PathProjectDeletion, deletion.ProjectID), deletion, nil)
}

// ProjectHolders asks the platform which team holds each of projectIDs, the
// cell's own projects, at most cell.MaxProjectHolders: the answer lists the
// ones a team holds. A platform that does not answer is
// domain.ErrPlatformUnavailable; the cell then knows nothing more, and
// deletes nothing.
func (c *Client) ProjectHolders(ctx context.Context, projectIDs []string) ([]cell.ProjectHolder, error) {
	var answer cell.ProjectHoldersResponse
	if err := c.call(ctx, callTimeout, cell.PathProjectHolders, cell.ProjectHoldersRequest{ProjectIDs: projectIDs}, &answer); err != nil {
		return nil, err
	}
	return answer.Holders, nil
}

// SendEvents sends a batch of request.api events of platform people.
func (c *Client) SendEvents(ctx context.Context, events []cell.Event) error {
	return c.call(ctx, callTimeout, cell.PathEvents, cell.EventsBatch{Events: events}, nil)
}

func projectPath(pattern, projectID string) string {
	return strings.Replace(pattern, "{project_id}", projectID, 1)
}

// How long a cell keeps what the platform said, or did not say, about the
// cell's own state.
const (
	// cellStateFor is how long an answer is used without asking again: a
	// cell set draining stops taking new projects within it.
	cellStateFor = 10 * time.Second
	// cellStateFailedFor is how long a failure is repeated without asking
	// again, so a platform that hangs does not hold up every create.
	cellStateFailedFor = RefusalFor
)

// cellState is the platform's last answer about the cell itself.
type cellState struct {
	mu     sync.Mutex
	answer *cell.CellStateResponse
	at     time.Time
	// failure is why the platform last could not answer; it is not asked
	// again before retry.
	failure error
	retry   time.Time
	flight  singleflight.Group
}

// last is the last answer, nil for none yet, and the last failure. due
// reports whether the platform is to be asked at now.
func (s *cellState) last(now time.Time) (answer *cell.CellStateResponse, failure error, due bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	due = !now.Before(s.retry) && (s.answer == nil || now.Sub(s.at) >= cellStateFor)
	return s.answer, s.failure, due
}

func (s *cellState) answered(answer *cell.CellStateResponse, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answer, s.at = answer, at
}

func (s *cellState) failed(err error, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failure, s.retry = err, now.Add(cellStateFailedFor)
}

// TakesNewProjects reports whether the platform still has the cell take new
// projects (ADR 103 §11): it is active. residencies are the cells the
// platform creates new projects in. The answer is kept [cellStateFor]; when
// the platform cannot answer, the last answer stands, however old, and a
// cell that never got one takes projects, as an outage of the platform
// stops no create of a project nobody holds yet: takes is then true, and err
// the platform's failure, for the caller to log. The platform is not asked
// again for [cellStateFailedFor] after a failure. A platform that refuses the
// cell's assertion (a retired cell) is a no. Callers at the same time share
// one question; one whose ctx ends stops waiting for it, as if the platform
// could not answer.
func (c *Client) TakesNewProjects(ctx context.Context) (takes bool, residencies []string, err error) {
	answer, failure, due := c.state.last(c.now())
	if due {
		// The caller that asks does not end the others' wait with its own
		// request, the timeout does.
		asked := context.WithoutCancel(ctx)
		asking := c.state.flight.DoChan("", func() (any, error) { return c.askCellState(asked), nil })
		select {
		case done := <-asking:
			if refused, _ := done.Val.(bool); refused {
				return false, nil, nil
			}
			answer, failure, _ = c.state.last(c.now())
		case <-ctx.Done():
			failure = unavailable(context.Cause(ctx))
		}
	}
	if answer == nil {
		return true, nil, failure
	}
	return answer.State == cell.CellActive, answer.Residencies, nil
}

// askCellState asks the platform about the cell itself and keeps its answer
// or failure. It reports whether the platform refused the cell's assertion,
// which is not kept.
func (c *Client) askCellState(ctx context.Context) (refused bool) {
	now := c.now()
	if _, _, due := c.state.last(now); !due {
		// Another caller's question ended since this one looked.
		return false
	}
	var answer cell.CellStateResponse
	err := c.call(ctx, c.timeout, cell.PathCellState, struct{}{}, &answer)
	if refusal, ok := errors.AsType[*CallError](err); ok && refusal.Status == http.StatusUnauthorized && refusal.Code == cell.ErrCodeAssertionRefused {
		return true
	}
	if err != nil {
		c.state.failed(err, c.now())
		return false
	}
	c.state.answered(&answer, now)
	return false
}
