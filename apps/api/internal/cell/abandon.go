package cell

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/domain"
)

// A create the control plane reserved and never saw answered (its call to
// the cell failed, or it failed before the registry entry turned active) may
// still have created the project in the cell: nobody holds its secrets, and
// nothing routes to it. The control plane's sweeper abandons the reservation
// and asks the cell, signed like a create, to remove the project (D94).

// AbandonPath is where the control plane asks a cell to remove a project it
// abandoned.
const AbandonPath = "/.well-known/zitadel/cell/abandon"

// AbandonHeader carries the control plane's signature of an abandon.
const AbandonHeader = "X-Zitadel-Cell-Abandon"

const abandonPurpose = "cell-abandon:"

// Abandoner removes a project the control plane abandoned, on a cell: what
// the control plane never activated was never answered to anyone. A project
// that is not there is already removed.
type Abandoner func(ctx context.Context, projectID string) error

type abandonRequest struct {
	ProjectID string `json:"project_id"`
}

// signAbandon is the control plane's AbandonHeader value for removing
// projectID in cellID.
func (c Config) signAbandon(cellID, projectID string, now time.Time) (string, error) {
	if len(c.Secret) == 0 || !c.knows(cellID) {
		return "", errors.New("cell: no hop secret to sign an abandon for this cell with")
	}
	return signStamp(c.hopKey(cellID), abandonPurpose, ".", now, "", cellID, projectID), nil
}

// verifyAbandon reports whether v is the control plane's abandon of
// projectID in this cell.
func (c Config) verifyAbandon(v, projectID string, now time.Time) error {
	f, ok := verifyStamp(c.hopKey(c.Self), abandonPurpose, ".", now, "", v, 2)
	if !ok || f[0] != c.Self || f[1] != projectID {
		return errors.New("cell: the abandon does not hold for this cell and project")
	}
	return nil
}

func (c Config) abandoner() Abandoner { return load(c, func(s *shared) Abandoner { return s.abandon }) }

// serveAbandon removes, on a cell, a project the control plane abandoned.
func serveAbandon(w http.ResponseWriter, r *http.Request, cfg Config) {
	w.Header().Set("Cache-Control", "no-store")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	var req abandonRequest
	if err != nil || json.Unmarshal(raw, &req) != nil || !domain.ValidCellSecretProject(req.ProjectID) {
		writeError(w, http.StatusBadRequest, "cell.abandon_invalid", "the abandon could not be read")
		return
	}
	if err := cfg.verifyAbandon(r.Header.Get(AbandonHeader), req.ProjectID, time.Now()); err != nil {
		writeError(w, http.StatusForbidden, "cell.abandon_forbidden", "only the control plane abandons a project in a cell")
		return
	}
	abandon := cfg.abandoner()
	if abandon == nil {
		writeUnavailable(w, "cell.abandon_unavailable", "this cell cannot remove projects")
		return
	}
	// The control plane abandons only what it never activated; the cell
	// checks that on the control plane's own database before it removes
	// anything, so an abandon cannot take a project somebody uses.
	if p := cfg.platform(); p != nil {
		active, err := p.entryActive(r.Context(), req.ProjectID)
		if err != nil {
			slog.ErrorContext(r.Context(), "cell: abandon could not read the registry", slog.String("project_id", logText(req.ProjectID)), slog.Any("err", err))
			writeUnavailable(w, "cell.abandon_unavailable", "the registry could not be read right now")
			return
		}
		if active {
			writeError(w, http.StatusConflict, "cell.abandon_active", "the project is active and is not removed")
			return
		}
	}
	trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("zitadel.project_id", req.ProjectID))
	if err := abandon(r.Context(), req.ProjectID); err != nil {
		slog.ErrorContext(r.Context(), "cell: abandon failed", slog.String("project_id", logText(req.ProjectID)), slog.Any("err", err))
		writeUnavailable(w, "cell.abandon_failed", "the project could not be removed right now")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// logText is text without its line breaks, for a log attribute that came
// with a request. The project id it gets here was checked already, but code
// scanning does not see that check; ReplaceAll is the sanitizer its
// log-injection query recognizes (as in the API's request log).
func logText(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
}

// AbandonIn asks cellID to remove projectID, which the control plane
// reserved and never saw created.
func (rt *Runtime) AbandonIn(ctx context.Context, cellID, projectID string) (int, []byte, error) {
	cfg := rt.Config()
	payload, err := json.Marshal(abandonRequest{ProjectID: projectID})
	if err != nil {
		return 0, nil, err
	}
	signed, err := cfg.signAbandon(cellID, projectID, time.Now())
	if err != nil {
		return 0, nil, err
	}
	return cfg.send(ctx, "cell.abandon "+cellID, http.MethodPost, cfg.cellBase(cellID)+AbandonPath, payload,
		http.Header{AbandonHeader: {signed}}, attribute.String("zitadel.cell.target", cellID), attribute.String("zitadel.project_id", projectID))
}

// entryActive reports whether the control plane's registry, read on its
// primary, holds projectID as an active entry.
func (p *Platform) entryActive(ctx context.Context, projectID string) (bool, error) {
	pool, err := p.primaryPool(ctx)
	if err != nil {
		return false, err
	}
	var active bool
	err = pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM zitadel_nextgen.project_registry WHERE project_id = $1 AND state = 'active')`, projectID).
		Scan(&active)
	return active, err
}
