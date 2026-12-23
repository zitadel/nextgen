package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	slogctx "github.com/veqryn/slog-context"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/jobs"
	"github.com/zitadel/nextgen/internal/service"
)

// app is what a start built: the handler the server listens with, and what
// stops when it does.
type app struct {
	handler http.Handler
	db      *service.DB
	keys    service.KeyService
	jobs    *jobs.Engine
	closers []func()
}

// onClose has close run stop, after everything added later.
func (a *app) onClose(stop func()) {
	a.closers = append(a.closers, stop)
}

// close stops what the app started, last started first.
func (a *app) close() {
	for _, stop := range slices.Backward(a.closers) {
		stop()
	}
	a.closers = nil
}

// inMemoryPlatformURL is the platform's URL as its built-in cell asks it: the
// request never leaves the process (cphttp.InMemoryTransport), so the host
// names nothing on a network.
const inMemoryPlatformURL = "http://platform.internal"

// cellOutboxPeriod is how often a cell sends what its outbox holds.
const cellOutboxPeriod = 5 * time.Second

// sideOf says which side of a deployment with cells serves a request
// (api.SideOfPath), the console's paths included: the console signs in to
// the platform.
func sideOf(cfg ServerConfig) func(*http.Request) api.Side {
	consolePath := strings.TrimRight(cfg.ConsolePath, "/")
	return func(r *http.Request) api.Side {
		path := r.URL.EscapedPath()
		if path == consoleRuntimePath || (consolePath != "" && (path == consolePath || strings.HasPrefix(path, consolePath+"/"))) {
			return api.SidePlatform
		}
		return api.SideOfRequest(r)
	}
}

// bySide serves a request of the cell's side with cellSide, and every other
// with platformSide: a platform with its built-in cell, in one process.
func bySide(sideOf func(*http.Request) api.Side, platformSide, cellSide http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sideOf(r) == api.SideCell {
			cellSide.ServeHTTP(w, r)
			return
		}
		platformSide.ServeHTTP(w, r)
	})
}

// mountCellCalls mounts the calls the cells make under /_cp/v1 (ADR 103 §3,
// §4, §7), the join unsigned and every other call behind the assertion
// check, outside the API's chain: a cell's call carries no session, no CSRF
// token and no credential of the API.
func mountCellCalls(cfg cphttp.PlatformConfig) muxMount {
	return func(mux httputil.Mux, _, observe func(http.Handler) http.Handler, _ api.Servers) error {
		mux.Handle("/_cp/v1/", observe(cphttp.PlatformHandler(cfg)))
		return nil
	}
}

// enrollBuiltinCell enrolls the platform's built-in cell with the platform,
// as a platform admin and a remote cell would (ADR 103 §7, §10), unless it
// has joined: the platform records the cell, and the cell joins with the
// one-time token over platform, the in-memory client. A start that stopped on
// the way is finished by the next one ([resumeBuiltinCell]).
func enrollBuiltinCell(ctx context.Context, cfg Config, cells *service.CellService, keys *service.CellKeyService, platform *http.Client) error {
	joined, err := keys.HasKey(ctx)
	if err != nil || joined {
		return err
	}
	cellURL, err := publicOrigin(cfg.Server.PublicBase)
	if err != nil {
		return err
	}
	jurisdiction := cfg.Cell.Jurisdiction
	if jurisdiction == "" {
		jurisdiction = defaultBuiltinCellJurisdiction
	}
	_, token, err := cells.Create(ctx, cfg.Cell.ID, jurisdiction, cellURL)
	if errors.Is(err, domain.ErrCellAlreadyExists()) {
		if joined, token, err = resumeBuiltinCell(ctx, cfg.Cell.ID, cells, keys); err != nil || joined {
			return err
		}
	} else if err != nil {
		return fmt.Errorf("add the built-in cell %s: %w", cfg.Cell.ID, err)
	}
	if err := cphttp.Join(ctx, platform, inMemoryPlatformURL, cfg.Cell.ID, token, keys); err != nil {
		return fmt.Errorf("join the built-in cell %s: %w", cfg.Cell.ID, err)
	}
	slog.InfoContext(ctx, "the built-in cell joined the platform", slog.String("cell", cfg.Cell.ID))
	return nil
}

// resumeBuiltinCell picks up the enrollment of the built-in cell where an
// earlier start stopped. If the platform took the join, the key the cell
// offered is the platform's to accept already, and only becomes the one it
// signs with: joined is true. If it did not, the cell joins with token, a new
// one, since the earlier start took the only copy of its own with it.
func resumeBuiltinCell(ctx context.Context, cellID string, cells *service.CellService, keys *service.CellKeyService) (joined bool, token string, err error) {
	key, err := keys.PendingKey(ctx)
	if err != nil {
		return false, "", err
	}
	_, err = cells.PublicKey(ctx, cellID, key.ID, time.Now())
	if err == nil {
		slog.InfoContext(ctx, "the built-in cell had joined the platform in an earlier start", slog.String("cell", cellID))
		return true, "", keys.Activate(ctx, key.ID)
	}
	if !errors.Is(err, assertion.ErrUnknownKey) {
		return false, "", err
	}
	token, err = cells.RenewJoinToken(ctx, cellID)
	if errors.Is(err, service.ErrCellNotPending) {
		return false, "", fmt.Errorf("the built-in cell %s joined the platform with a key this server does not have: its signing keys are missing from the database: %w", cellID, err)
	}
	if err != nil {
		return false, "", fmt.Errorf("renew the join token of the built-in cell %s: %w", cellID, err)
	}
	return false, token, nil
}

// startCell is a cell's side of the platform, once it has joined: the client
// that asks the platform signed with the cell's key, sent through transport
// (the network when nil), keeping the platform's answers as ADR 103 §6 says;
// the outbox worker, registered with engine, that sends the platform what
// the cell owes it (ADR 103 §4); and the cell.unclaimed_deletion worker,
// which deletes the cell's projects nobody claimed within the claim window
// (ADR 046, amendment of 2026-12-16).
func startCell(ctx context.Context, cellCfg CellConfig, platformURL string, keys *service.CellKeyService, transport http.RoundTripper,
	db *service.DB, engine *jobs.Engine,
) (*cphttp.Client, error) {
	client := cphttp.NewClient(platformURL, cphttp.NewSignedClient(cellCfg.ID, keys, transport), cphttp.WithCache())
	var _ cell.PlatformAuthority = client
	sender := service.NewCellOutboxSender(db, client)
	if err := engine.RegisterWorker("cell-outbox", service.JobNameCellOutbox, func(ctx context.Context, _ jobs.Work) error {
		return sender.Perform(ctx)
	}, jobs.WorkerOpts{}); err != nil {
		return nil, err
	}
	unclaimedCfg := service.ApplyUnclaimedDeletionDefaults(cellCfg.UnclaimedDeletion)
	deletion := service.NewUnclaimedDeletion(db, service.CellOutbox{PlatformProjectID: domain.PlatformProjectID}, cellCfg.ID, unclaimedCfg).
		AskingPlatform(client)
	if err := engine.RegisterWorker("cell-unclaimed-deletion", service.JobNameUnclaimedDeletion, func(ctx context.Context, _ jobs.Work) error {
		_, err := deletion.Perform(ctx)
		return err
	}, jobs.WorkerOpts{}); err != nil {
		return nil, err
	}
	for name, period := range map[string]time.Duration{
		service.JobNameCellOutbox:        cellOutboxPeriod,
		service.JobNameUnclaimedDeletion: unclaimedCfg.Period,
	} {
		schedulePeriodic(ctx, db, name, period)
	}
	if unclaimedCfg.DryRun {
		slog.InfoContext(ctx, "cell.unclaimed_deletion runs dry: it logs the unclaimed projects it would delete and deletes none")
	}
	return client, nil
}

// startProjectRegistryReconcile registers with engine, and schedules, the
// worker that keeps the registry of projects of an `all` server of cellID in
// step with projects a release without a registry still writes.
func startProjectRegistryReconcile(ctx context.Context, cellID string, db *service.DB, engine *jobs.Engine) error {
	if err := engine.RegisterWorker("project-registry-reconcile", service.JobNameProjectRegistryReconcile, func(ctx context.Context, _ jobs.Work) error {
		return service.ReconcileProjectRegistry(ctx, db, cellID)
	}, jobs.WorkerOpts{}); err != nil {
		return err
	}
	schedulePeriodic(ctx, db, service.JobNameProjectRegistryReconcile, service.ProjectRegistryReconcilePeriod)
	return nil
}

// schedulePeriodic has the job name run every period. It soft-fails, as
// sessions.gc does: the work waits, nothing is lost.
func schedulePeriodic(ctx context.Context, db *service.DB, name string, period time.Duration) {
	set := func(ctx context.Context) error {
		return db.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			_, err := tx.Statements().SetPeriodic(ctx, name, period, domain.PeriodicOpts{})
			return err
		})
	}
	if err := set(ctx); err != nil {
		slog.WarnContext(ctx, "jobs: could not SetPeriodic; retrying in background", slog.String("job", name), slogctx.Err(err))
		go retrySetPeriodic(ctx, time.Second, 30*time.Second, set)
	}
}

// platformClaimer completes claims on the platform through the cell's
// client, which exists only once the cell has joined, after the services are
// built (ADR 103 §11).
type platformClaimer struct {
	client atomic.Pointer[cphttp.Client]
}

var _ service.PlatformClaimer = (*platformClaimer)(nil)

func (p *platformClaimer) set(client *cphttp.Client) { p.client.Store(client) }

// CompleteClaim implements [service.PlatformClaimer].
func (p *platformClaimer) CompleteClaim(ctx context.Context, req cell.ClaimCompleteRequest) (*cell.ClaimCompleteResponse, error) {
	client := p.client.Load()
	if client == nil {
		return nil, domain.ErrPlatformUnavailable().WithParent(errors.New("the cell has not joined the platform yet"))
	}
	return client.CompleteClaim(ctx, req)
}

// CompleteClaimForTeam implements [service.PlatformClaimer].
func (p *platformClaimer) CompleteClaimForTeam(ctx context.Context, req cell.ClaimCompleteRequest) (*cell.ClaimCompleteResponse, error) {
	client := p.client.Load()
	if client == nil {
		return nil, domain.ErrPlatformUnavailable().WithParent(errors.New("the cell has not joined the platform yet"))
	}
	return client.CompleteClaimForTeam(ctx, req)
}

// Forward implements [api.PlatformForwarder]: the cell forwards a secret's
// access requests through the same client (ADR 103 §5).
func (p *platformClaimer) Forward(ctx context.Context, r *http.Request, body []byte, vouch string) (*http.Response, error) {
	client := p.client.Load()
	if client == nil {
		return nil, domain.ErrPlatformUnavailable().WithParent(errors.New("the cell has not joined the platform yet"))
	}
	return client.Forward(ctx, r, body, vouch)
}

// TakesNewProjects implements [api.CellGate]: before the cell joined, it
// takes every project, as it does when the platform cannot say.
func (p *platformClaimer) TakesNewProjects(ctx context.Context) (bool, []string, error) {
	client := p.client.Load()
	if client == nil {
		return true, nil, nil
	}
	return client.TakesNewProjects(ctx)
}

// ForgetProject implements [service.PlatformClaimer].
func (p *platformClaimer) ForgetProject(projectID string) {
	if client := p.client.Load(); client != nil {
		client.ForgetProject(projectID)
	}
}

// cellPlacement is where a server of cfg's role creates projects (ADR 103
// §11): an `all` server keeps every one where it runs; a cell, the
// platform's built-in one included, creates those of its own residency.
func cellPlacement(cfg Config, gate api.CellGate) api.CellPlacement {
	switch cfg.Role {
	case RolePlatform:
		return api.CellPlacement{Self: cfg.Cell.ID, Builtin: cfg.Cell.ID, Gate: gate}
	case RoleCell:
		return api.CellPlacement{Self: cfg.Cell.ID, Gate: gate}
	}
	return api.CellPlacement{}
}

// observeWith is the request ID, the access log and panic recovery: the
// middleware of a mount outside the API's chain.
func observeWith(cfg ServerConfig, reqIDGen middleware.RequestIDGenerator) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		return middleware.Chain(h,
			func(next http.Handler) http.Handler {
				return middleware.WithRequestContextMiddleware(reqIDGen, cfg.RequestIDHeader, next)
			},
			middleware.WithLogging,
			api.WithRecover,
		)
	}
}
