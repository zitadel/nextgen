package cell

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// A project's claim lives on the control plane, next to its stub: claiming
// gives the project an owning team, and teams and grants are the control
// plane's. The CLI starts and polls a claim with the project secret, which
// only the project's cell can check (the secret's token is in the cell's
// database). So the cell checks the secret, then asks the control plane to
// start or read the claim for it, signed like a Check: the control plane
// takes the cell's word for the secret, and only for its own projects.

// ClaimPath is where a cell asks the control plane about a claim.
const ClaimPath = "/.well-known/zitadel/cell/claim"

const claimPurpose = "cell-claim:"

// ClaimQuestion is what a cell asks about a project's claim. SecretHash is
// the hash of the project secret the cell checked; the control plane keeps it
// so only the secret that started a claim can read it.
type ClaimQuestion struct {
	Op          string `json:"op"` // init, status
	ProjectID   string `json:"project_id"`
	ChallengeID string `json:"challenge_id,omitempty"`
	SecretHash  string `json:"secret_hash"`
}

// ClaimAnswerer answers a cell's claim question on the control plane, as the
// JSON body to send back (the API package owns the claim service).
type ClaimAnswerer func(ctx context.Context, q ClaimQuestion) (status int, body []byte)

var (
	claimMu       sync.RWMutex
	claimAnswerer ClaimAnswerer
)

// SetClaimAnswerer installs the control plane's claim service.
func SetClaimAnswerer(a ClaimAnswerer) {
	claimMu.Lock()
	claimAnswerer = a
	claimMu.Unlock()
}

func currentClaimAnswerer() ClaimAnswerer {
	claimMu.RLock()
	defer claimMu.RUnlock()
	return claimAnswerer
}

// serveClaim answers a cell's claim question about one of its own projects.
func (c *controlPlane) serveClaim(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	if err != nil {
		writeError(w, http.StatusBadRequest, "cell.claim_invalid", "the question could not be read")
		return
	}
	bearer, _ := cutBearer(r.Header.Get("Authorization"))
	cellID, err := c.cfg.verifyAsk(claimPurpose, bearer, time.Now(), raw)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "cell.claim_unauthorized", "claim questions are for cells only")
		return
	}
	ans := currentClaimAnswerer()
	if ans == nil || c.dir == nil {
		writeError(w, http.StatusServiceUnavailable, "cell.claim_unavailable", "the control plane answers no claims")
		return
	}
	var q ClaimQuestion
	if err := json.Unmarshal(raw, &q); err != nil || q.ProjectID == "" || q.SecretHash == "" ||
		(q.Op != "init" && q.Op != "status") || (q.Op == "status" && q.ChallengeID == "") {
		writeError(w, http.StatusBadRequest, "cell.claim_invalid", "a claim question is init or status for one project")
		return
	}
	trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("zitadel.cell.route", "claim"),
		attribute.String("zitadel.cell.asking", cellID), attribute.String("zitadel.claim.op", q.Op))
	home, err := c.dir.Get(r.Context(), q.ProjectID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the cell directory could not be read")
		return
	}
	if home != cellID {
		writeError(w, http.StatusForbidden, "cell.claim_project", "a cell asks only about its own projects")
		return
	}
	status, body := ans(r.Context(), q)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// AskClaim sends a claim question from this cell to the control plane and
// returns its answer as is: the status and the API's JSON body.
func AskClaim(ctx context.Context, q ClaimQuestion) (int, []byte, error) {
	cfg := Load()
	ctx, cancel := context.WithTimeout(ctx, authzTimeout)
	defer cancel()
	ctx, span := trace.SpanFromContext(ctx).TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(ctx, "cell.claim "+q.Op, trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()
	body, err := json.Marshal(q)
	if err != nil {
		return 0, nil, err
	}
	bearer, err := cfg.signAsk(claimPurpose, time.Now(), body)
	if err != nil {
		return 0, nil, err
	}
	if cfg.ControlPlaneBase() == "" {
		return 0, nil, fmt.Errorf("cell: no control plane base to ask about the claim")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.ControlPlaneBase()+ClaimPath, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	if cfg.Bypass != "" {
		req.Header.Set(bypassHeader, cfg.Bypass)
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	resp, err := client.Do(req)
	if err != nil {
		span.RecordError(err)
		return 0, nil, fmt.Errorf("cell: claim %s: %w", q.Op, err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return 0, nil, err
	}
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden && bytes.Contains(out, []byte(`"cell.`)) {
		slog.WarnContext(ctx, "cell: the control plane refused a claim question", slog.Int("status", resp.StatusCode))
		return 0, nil, fmt.Errorf("cell: claim %s answered %d", q.Op, resp.StatusCode)
	}
	return resp.StatusCode, out, nil
}
