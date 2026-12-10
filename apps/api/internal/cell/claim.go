package cell

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/domain"
)

// A project's claim lives on the control plane, next to its registry
// entry: claiming gives the project an owning team, and teams and grants are
// the control plane's. The CLI starts and polls a claim with the project secret, which
// only the project's cell can check (the secret's token is in the cell's
// database). So the cell checks the secret, then asks the control plane to
// start or read the claim for it, signed like a Check: the control plane
// takes the cell's word for the secret, and only for its own projects.

// claimPath is where a cell asks the control plane about a claim.
const claimPath = "/.well-known/zitadel/cell/claim"

const claimPurpose = "cell-claim:"

// claimTimeout bounds a cell's claim question to the control plane.
const claimTimeout = 3 * time.Second

// ClaimQuestion is what a cell asks about a project's claim. SecretHash is
// the hash of the project secret the cell checked; the control plane keeps it
// so only the secret that started a claim can read it.
//
// Op describe is the cell's word that the project's name or origins changed
// here: the control plane's registry entry, which the console lists, takes
// Name and Origins (D94).
type ClaimQuestion struct {
	Op          string          `json:"op"` // init, status, describe
	ProjectID   string          `json:"project_id"`
	ChallengeID string          `json:"challenge_id,omitempty"`
	SecretHash  string          `json:"secret_hash,omitempty"`
	Name        string          `json:"name,omitempty"`
	Origins     []domain.Origin `json:"origins,omitempty"`
}

// valid reports whether q is a question the control plane answers.
func (q ClaimQuestion) valid() bool {
	switch q.Op {
	case "init":
		return q.ProjectID != "" && q.SecretHash != ""
	case "status":
		return q.ProjectID != "" && q.SecretHash != "" && q.ChallengeID != ""
	case "describe":
		return q.ProjectID != "" && q.Name != ""
	}
	return false
}

// ClaimAnswerer answers a cell's claim question on the control plane, as the
// JSON body to send back (the API package owns the claim service).
type ClaimAnswerer func(ctx context.Context, q ClaimQuestion) (status int, body []byte)

// serveClaim answers a cell's claim question about one of its own projects.
func (c *controlPlane) serveClaim(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	if err != nil {
		writeError(w, http.StatusBadRequest, "cell.claim_invalid", "the question could not be read")
		return
	}
	cellID, err := c.cfg.verifyAsk(claimPurpose, BearerOf(r), time.Now(), raw)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "cell.claim_unauthorized", "claim questions are for cells only")
		return
	}
	ans := c.cfg.claimAnswerer()
	if ans == nil || c.dir == nil {
		writeError(w, http.StatusServiceUnavailable, "cell.claim_unavailable", "the control plane answers no claims")
		return
	}
	var q ClaimQuestion
	if err := json.Unmarshal(raw, &q); err != nil || !q.valid() {
		writeError(w, http.StatusBadRequest, "cell.claim_invalid", "a claim question is init, status or describe for one project")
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
func (rt *Runtime) AskClaim(ctx context.Context, q ClaimQuestion) (int, []byte, error) {
	cfg := rt.Config()
	ctx, cancel := context.WithTimeout(ctx, claimTimeout)
	defer cancel()
	ctx, span := startSpan(ctx, "cell.claim "+q.Op, trace.SpanKindClient)
	defer span.End()
	body, err := json.Marshal(q)
	if err != nil {
		return 0, nil, err
	}
	bearer, err := cfg.signAsk(claimPurpose, time.Now(), body)
	if err != nil {
		return 0, nil, err
	}
	if cfg.controlPlaneBase() == "" {
		return 0, nil, fmt.Errorf("cell: no control plane base to ask about the claim")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.controlPlaneBase()+claimPath, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	if cfg.Bypass != "" {
		req.Header.Set(bypassHeader, cfg.Bypass)
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	var resp *http.Response
	if local := cfg.localPlatform(); local != nil && cfg.Bases[controlPlanePath] == "" {
		// The control plane in this process: in memory, on its path.
		rec := httptest.NewRecorder()
		in := httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+controlPlanePath+claimPath, bytes.NewReader(body))
		in.Header = req.Header.Clone()
		local.ServeHTTP(rec, in)
		resp = rec.Result()
	} else {
		resp, err = client.Do(req)
	}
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

// askPrefix starts the bearer a cell asks the control plane with (a claim,
// its events).
const askPrefix = "cellauthz."

// signAsk signs a cell's question to the control plane for one purpose and
// one body, so a bearer for one question is no bearer for another.
func (c Config) signAsk(purpose string, now time.Time, question []byte) (string, error) {
	if !c.IsCell() || len(c.Secret) == 0 && len(c.HopKey) == 0 {
		return "", errors.New("cell: no hop key to sign the request with")
	}
	return askPrefix + signStamp(c.hopKey(c.Self), purpose, ".", now, bodyHash(question), c.Self), nil
}

func bodyHash(b []byte) string {
	h := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// verifyAsk is the cell that signed bearer for purpose and question.
func (c Config) verifyAsk(purpose, bearer string, now time.Time, question []byte) (string, error) {
	rest, ok := strings.CutPrefix(bearer, askPrefix)
	cellID, _, _ := strings.Cut(rest, ".")
	if !ok || len(c.Secret) == 0 || !c.knows(cellID) {
		return "", errors.New("cell: not a cell's bearer")
	}
	if _, ok := verifyStamp(c.hopKey(cellID), purpose, ".", now, bodyHash(question), rest, 1); !ok {
		return "", errors.New("cell: the cell's bearer does not hold")
	}
	return cellID, nil
}
