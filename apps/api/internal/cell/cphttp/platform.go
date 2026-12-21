package cphttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/domain"
)

// Enroller is the platform's side of a cell's enrollment (ADR 103 §7).
type Enroller interface {
	// Join enrolls a cell with its join token and public key. A refused join
	// is [cell.ErrJoinRefused].
	Join(ctx context.Context, req cell.JoinRequest) (*cell.JoinResponse, error)
	// AddKey adds a newer key of cellID, the cell that signed the request.
	AddKey(ctx context.Context, cellID string, req cell.RotateKeyRequest) error
}

// PlatformConfig is what the platform serves /_cp/v1 with.
type PlatformConfig struct {
	// Authority answers /_cp/v1/authorize.
	Authority cell.PlatformAuthority
	// Enroller serves the join and the key rotation.
	Enroller Enroller
	// Verifier checks the assertion of every call but the join.
	Verifier *assertion.Verifier
	// Cells serves the calls about the cells' projects and says where a
	// project is placed. Without it no project is placed on any cell: a
	// question naming one is refused, and the project calls are not served.
	Cells CellCalls
}

// PlatformHandler serves every /_cp/v1 call a cell makes. The join is the one
// unsigned call, since a cell has no key before it; every other call needs an
// assertion the Verifier accepts, and its handler finds the calling cell with
// [CallingCell]. /_cp/v1/authorize answers only for a project placed on the
// calling cell (403 cell.not_placed), and, for a question naming no project,
// the principal alone.
func PlatformHandler(cfg PlatformConfig) http.Handler {
	signed := http.NewServeMux()
	signed.Handle("POST "+cell.PathAuthorize, placedAuthorizeHandler{authority: cfg.Authority, cells: cfg.Cells})
	signed.Handle("POST "+cell.PathRotateKey, rotateKeyHandler{enroller: cfg.Enroller})
	if cfg.Cells != nil {
		signed.Handle("POST "+cell.PathClaimComplete, claimHandler{authority: cfg.Authority, cells: cfg.Cells})
		signed.Handle("POST "+cell.PathProjectSummary, summaryHandler{cells: cfg.Cells})
		signed.Handle("POST "+cell.PathProjectDeletion, deletionHandler{cells: cfg.Cells})
		signed.Handle("POST "+cell.PathEvents, eventsHandler{cells: cfg.Cells})
		signed.Handle("POST "+cell.PathProjectHolders, holdersHandler{cells: cfg.Cells})
		signed.Handle("POST "+cell.PathCellState, cellStateHandler{cells: cfg.Cells})
	}

	mux := http.NewServeMux()
	mux.Handle("POST "+cell.PathJoin, joinHandler{enroller: cfg.Enroller})
	mux.Handle("/_cp/v1/", Verified(cfg.Verifier, signed))
	return mux
}

type callingCellKey struct{}

// CallingCell is the cell whose assertion [Verified] accepted for the request.
func CallingCell(ctx context.Context) (string, bool) {
	cellID, ok := ctx.Value(callingCellKey{}).(string)
	return cellID, ok && cellID != ""
}

// Verified serves next only a request whose [cell.AssertionHeader] verifier
// accepts, with the calling cell in its context ([CallingCell]). A refused
// assertion answers 401 [cell.ErrCodeAssertionRefused], which a cell's client
// never takes for a refused credential; a platform that cannot decide
// answers 500.
func Verified(verifier *assertion.Verifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the body cannot be read")
			return
		}
		verified, err := verifier.Verify(r.Context(), r.Header.Get(cell.AssertionHeader), r.Method, assertion.Target(r.URL), body)
		if errors.Is(err, assertion.ErrRefused) {
			writeError(w, http.StatusUnauthorized, cell.ErrCodeAssertionRefused, "the platform does not accept the call's assertion")
			return
		}
		if err != nil {
			writeFault(w, err)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), callingCellKey{}, verified.CellID))
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}

type joinHandler struct {
	enroller Enroller
}

func (h joinHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req cell.JoinRequest
	if !decode(w, r, &req) {
		return
	}
	answer, err := h.enroller.Join(r.Context(), req)
	switch {
	case errors.Is(err, cell.ErrJoinRefused):
		writeError(w, http.StatusUnauthorized, cell.ErrCodeJoinRefused, "the platform refused the join: the token is unknown, used or expired, or the cell is not pending")
		return
	case err != nil:
		writeFault(w, err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

type rotateKeyHandler struct {
	enroller Enroller
}

func (h rotateKeyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	caller, ok := CallingCell(r.Context())
	if !ok || caller != r.PathValue("cell_id") {
		writeError(w, http.StatusForbidden, domain.ErrPlatformPermissionDenied().Code, "a cell adds only its own keys")
		return
	}
	var req cell.RotateKeyRequest
	if !decode(w, r, &req) {
		return
	}
	err := h.enroller.AddKey(r.Context(), caller, req)
	switch {
	case errors.Is(err, assertion.ErrUnknownKey):
		writeError(w, http.StatusUnauthorized, cell.ErrCodeAssertionRefused, "the cell may no longer call the platform")
		return
	case err != nil:
		writeFault(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// decode reads the JSON body into v, answering 400 when it cannot.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, domain.ErrRequestInvalid().Code, "the body is not the call's JSON")
		return false
	}
	return true
}

// writeFault answers an error that is no refusal: a request the service
// found invalid is 400, an unavailable platform 503, anything else 500.
func writeFault(w http.ResponseWriter, err error) {
	e, ok := errors.AsType[domain.Error](err)
	switch {
	case ok && e.Code == domain.ErrRequestInvalid().Code:
		message := e.Message
		if details, isString := e.Details.(string); isString && details != "" {
			message = details
		}
		writeError(w, http.StatusBadRequest, e.Code, message)
	case ok && e.Code == domain.ErrUnavailable().Code:
		writeError(w, http.StatusServiceUnavailable, e.Code, "the platform could not answer")
	default:
		writeError(w, http.StatusInternalServerError, domain.ErrInternal(nil).Code, "the platform could not answer")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
