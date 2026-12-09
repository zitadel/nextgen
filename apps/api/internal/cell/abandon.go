package cell

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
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
// projectID in cellID, valid for createTTL.
func (c Config) signAbandon(cellID, projectID string, now time.Time) (string, error) {
	if len(c.Secret) == 0 || !c.Knows(cellID) {
		return "", errors.New("cell: no hop secret to sign an abandon for this cell with")
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	return cellID + "." + projectID + "." + ts + "." + sign(c.hopKey(cellID), abandonPurpose+cellID+"."+projectID+"."+ts), nil
}

// verifyAbandon reports whether v is the control plane's abandon of
// projectID in this cell.
func (c Config) verifyAbandon(v, projectID string, now time.Time) error {
	parts := strings.Split(v, ".")
	if len(parts) != 4 || parts[0] != c.Self || parts[1] != projectID {
		return errors.New("cell: the abandon is for another cell or project")
	}
	unix, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return errors.New("cell: malformed abandon")
	}
	if d := now.Sub(time.Unix(unix, 0)); d > createTTL || d < -createTTL {
		return errors.New("cell: abandon expired")
	}
	key := c.hopKey(c.Self)
	if len(key) == 0 {
		return errors.New("cell: no hop key")
	}
	if !hmac.Equal([]byte(parts[3]), []byte(sign(key, abandonPurpose+parts[0]+"."+projectID+"."+parts[2]))) {
		return errors.New("cell: abandon signature does not hold")
	}
	return nil
}

func (c Config) abandoner() Abandoner {
	if c.s == nil {
		return nil
	}
	c.s.mu.RLock()
	defer c.s.mu.RUnlock()
	return c.s.abandon
}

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

// abandonIn asks cellID to remove projectID, which the control plane reserved
// and abandoned.
func abandonIn(ctx context.Context, cfg Config, cellID, projectID string) (int, []byte, error) {
	ctx, span := trace.SpanFromContext(ctx).TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(ctx, "cell.abandon "+cellID, trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("zitadel.cell.target", cellID), attribute.String("zitadel.project_id", projectID)))
	defer span.End()
	payload, err := json.Marshal(abandonRequest{ProjectID: projectID})
	if err != nil {
		return 0, nil, err
	}
	signed, err := cfg.signAbandon(cellID, projectID, time.Now())
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.CellBase(cellID)+AbandonPath, strings.NewReader(string(payload)))
	if err != nil {
		return 0, nil, err
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(AbandonHeader, signed)
	return send(req, cfg, span)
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
