//go:build postgres_integration || sqlite_integration

package helpers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// SignedPlatform is a platform in the test's process serving /_cp/v1 as the
// platform does (cphttp.PlatformHandler, every call but the join behind
// Verified), answering from the harness's database, with the harness's cell
// (domain.DefaultCellID, the cell of every test project) joined to it: the
// path a cell asks the platform by (ADR 102 §3, §7).
type SignedPlatform struct {
	Server *httptest.Server
	// Keys are the joined cell's signing keys.
	Keys *service.CellKeyService
	// Cells is the platform's side of the cells' calls.
	Cells *service.CellCallService
	down  atomic.Bool
}

// SetDown makes the platform answer nothing a cell can use (502), as a
// platform that cannot be reached, or answer again.
func (p *SignedPlatform) SetDown(down bool) { p.down.Store(down) }

// Client is the cell's client of the platform: every call signed with the
// cell's key.
func (p *SignedPlatform) Client(opts ...cphttp.Option) *cphttp.Client {
	return cphttp.NewClient(p.Server.URL, cphttp.NewSignedClient(domain.DefaultCellID, p.Keys, p.Server.Client().Transport), opts...)
}

// enrollOnce joins the harness's cell to signed platforms once per database:
// the cells table holds one cell of an id, and the cell's keys stay in the
// database the cell and the platform share here.
var enrollOnce sync.Mutex

// NewSignedPlatform starts a signed platform, closed when t ends.
func (h *Harness) NewSignedPlatform(t testing.TB) *SignedPlatform {
	t.Helper()
	return h.newSignedPlatform(t, t.Cleanup)
}

// newSignedPlatform starts a signed platform, closed through cleanup; one
// started with a nil cleanup lives as long as the run.
func (h *Harness) newSignedPlatform(t testing.TB, cleanup func(func())) *SignedPlatform {
	t.Helper()
	db := h.EnsureServiceDB(t)
	platformProjectID := h.platformProjectID(t)
	cells := service.NewCellService(db, platformProjectID)
	p := &SignedPlatform{
		Keys:  service.NewCellKeyService(db, h.EnsureKeyService(t), domain.DefaultCellID),
		Cells: service.NewCellCallService(db, platformProjectID, domain.DefaultCellID),
	}
	handler := cphttp.PlatformHandler(cphttp.PlatformConfig{
		Authority: api.NewLocalPlatformAuthority(h.baseSecurityHandler(t), db),
		Enroller:  cells,
		Verifier:  &assertion.Verifier{Store: cells},
		Cells:     p.Cells,
	})
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.down.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	if cleanup != nil {
		cleanup(p.Server.Close)
	}

	enrollOnce.Lock()
	defer enrollOnce.Unlock()
	joined, err := p.Keys.HasKey(t.Context())
	require.NoError(t, err)
	if !joined {
		_, token, err := cells.Create(context.Background(), domain.DefaultCellID, "eu", "https://"+domain.DefaultCellID+".example.com")
		if errors.Is(err, domain.ErrCellAlreadyExists()) {
			require.FailNow(t, "the test cell is a cell of the platform, but has no key", "a database of an earlier run: start from a fresh one")
		}
		require.NoError(t, err)
		require.NoError(t, cphttp.Join(context.Background(), p.Server.Client(), p.Server.URL, domain.DefaultCellID, token, p.Keys))
	}
	return p
}
