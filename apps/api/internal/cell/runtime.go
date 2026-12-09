package cell

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Runtime is the cell layer of one server: its configuration and what it
// built from it (the control plane's directory, a cell's platform reader)
// or was given at start (the claim service, how to name a person, the Check
// code over the platform copy, the control plane beside it). A process that
// serves both a cell and the control plane (the lead's function) has one
// Runtime for each; nothing here is shared between them.
type Runtime struct {
	cfg Config
}

// shared is the state behind a Runtime that every copy of its Config sees.
type shared struct {
	dir      *Directory
	platform *Platform

	mu       sync.RWMutex
	remote   *PlatformRemote
	claims   ClaimAnswerer
	personOf PersonOf
	local    http.Handler
	reader   http.Handler
	events   EventAnswerer
	outbox   *Outbox
	abandon  Abandoner
}

// New builds the runtime of cfg: the control plane's directory when cfg is a
// control plane naming its database, a cell's platform reader when cfg names
// both of the control plane's databases.
func New(cfg Config) *Runtime {
	s := &shared{}
	if cfg.IsControlPlane() && cfg.Directory != "" {
		s.dir = &Directory{dsn: cfg.Directory}
	}
	if cfg.IsCell() && !cfg.ReadsPlatform() {
		slog.Error("cell: NEXTGEN_CELL_PLATFORM_DSN or NEXTGEN_CELL_PLATFORM_PRIMARY_DSN is missing; this cell cannot read platform data")
	}
	if cfg.ReadsPlatform() {
		s.platform = newPlatform(cfg)
		slog.Info("cell: reading platform data from the local copy of the control plane's database", slog.String("cell", cfg.Self))
	}
	cfg.s = s
	// A cell queues, in its own database, the events of the platform reads
	// it answers (events.go).
	if cfg.IsCell() && cfg.Directory != "" {
		s.outbox = newOutbox(cfg)
	}
	return &Runtime{cfg: cfg}
}

// Config is the runtime's configuration. A nil Runtime is a server without
// cells: the zero Config.
func (rt *Runtime) Config() Config {
	if rt == nil {
		return Config{}
	}
	return rt.cfg
}

// Directory is the control plane's directory, nil elsewhere.
func (rt *Runtime) Directory() *Directory { return rt.Config().directory() }

// Platform is the cell's platform reader, nil on anything but a cell with
// both of the control plane's databases named.
func (rt *Runtime) Platform() *Platform { return rt.Config().platform() }

// SetClaimAnswerer installs the control plane's claim service.
func (rt *Runtime) SetClaimAnswerer(a ClaimAnswerer) {
	rt.cfg.s.mu.Lock()
	rt.cfg.s.claims = a
	rt.cfg.s.mu.Unlock()
}

// SetPersonOf installs how the control plane finds a request's person.
func (rt *Runtime) SetPersonOf(f PersonOf) {
	rt.cfg.s.mu.Lock()
	rt.cfg.s.personOf = f
	rt.cfg.s.mu.Unlock()
}

// SetPlatformAnswerers installs the Check code a cell in the global control
// plane mode runs: reader over the platform reader, primary over the
// primary alone.
func (rt *Runtime) SetPlatformAnswerers(reader, primary Answerer) {
	pf := rt.cfg.platform()
	rt.cfg.s.mu.Lock()
	defer rt.cfg.s.mu.Unlock()
	if pf == nil || reader == nil || primary == nil {
		rt.cfg.s.remote = nil
		return
	}
	rt.cfg.s.remote = &PlatformRemote{platform: pf, reader: reader, primary: primary}
}

// PlatformRemote is the cell's PlatformRemote, nil outside the global
// control plane mode.
func (rt *Runtime) PlatformRemote() *PlatformRemote {
	if rt == nil {
		return nil
	}
	rt.cfg.s.mu.RLock()
	defer rt.cfg.s.mu.RUnlock()
	return rt.cfg.s.remote
}

// SetLocalPlatform makes h, the control plane in this process, serve what
// this cell sends the control plane: in memory, on the control plane's
// explicit path ("/cp/..."), with the same signed markers a request through
// the edge carries. Only the lead's cell has one.
func (rt *Runtime) SetLocalPlatform(h http.Handler) {
	rt.cfg.s.mu.Lock()
	rt.cfg.s.local = h
	rt.cfg.s.mu.Unlock()
}

// SetPlatformReader makes h, the control plane's handlers over this region's
// copy of its database, answer what this cell would otherwise ask the lead
// to read (see readsHere). Only a cell that does not lead has one.
func (rt *Runtime) SetPlatformReader(h http.Handler) {
	rt.cfg.s.mu.Lock()
	rt.cfg.s.reader = h
	rt.cfg.s.mu.Unlock()
}

// Wrap routes next's requests by cell: a cell serves what is its own and
// relays the rest, a control plane forwards what belongs to a cell.
func (rt *Runtime) Wrap(next http.Handler) http.Handler { return wrap(rt.Config(), next) }

// ForwardPersons is the control plane's forwarding alone, for requests that
// reach the API in-process and not through Wrap (see forwardPersons).
func (rt *Runtime) ForwardPersons(next http.Handler) http.Handler {
	return forwardPersons(rt.Config(), next)
}

// ForwardToPlatform serves a cell's function in a deployment that has not
// set the cell up: everything goes to the control plane in the lead's
// function.
func (rt *Runtime) ForwardToPlatform() http.Handler { return forwardToPlatform(rt.Config()) }

// CreateIn creates a project in a cell (see createIn).
func (rt *Runtime) CreateIn(ctx context.Context, cellID, projectID string, request any) (int, []byte, error) {
	return createIn(ctx, rt.Config(), cellID, projectID, request)
}

// UpdateIn sends a person's project update on to the project's cell (see
// hopIn).
func (rt *Runtime) UpdateIn(ctx context.Context, cellID, projectID string, person Person, request any) (int, []byte, error) {
	return hopIn(ctx, rt.Config(), cellID, projectID, person, http.MethodPatch, request)
}

// GetIn reads a project's record from its cell for person (see hopIn).
func (rt *Runtime) GetIn(ctx context.Context, cellID, projectID string, person Person) (int, []byte, error) {
	return hopIn(ctx, rt.Config(), cellID, projectID, person, http.MethodGet, nil)
}

// AbandonIn asks a cell to remove a project the control plane reserved and
// never saw created (see abandonIn).
func (rt *Runtime) AbandonIn(ctx context.Context, cellID, projectID string) (int, []byte, error) {
	return abandonIn(ctx, rt.Config(), cellID, projectID)
}

// SetAbandoner sets how a cell removes a project its control plane
// abandoned.
func (rt *Runtime) SetAbandoner(a Abandoner) {
	rt.cfg.s.mu.Lock()
	rt.cfg.s.abandon = a
	rt.cfg.s.mu.Unlock()
}

// AskClaim sends a claim question from this cell to the control plane (see
// askClaim).
func (rt *Runtime) AskClaim(ctx context.Context, q ClaimQuestion) (int, []byte, error) {
	return askClaim(ctx, rt.Config(), q)
}

// Migrate creates the control plane's cell tables (see migrate).
func (rt *Runtime) Migrate(ctx context.Context) error { return migrate(ctx, rt.Config()) }

// BeforeMigrate drops what blocks the server's migrations (see beforeMigrate).
func (rt *Runtime) BeforeMigrate(ctx context.Context) error { return beforeMigrate(ctx, rt.Config()) }

// LogPlatformMode says at start which of the control plane's databases this
// server reads.
func (rt *Runtime) LogPlatformMode() { logPlatformMode(rt.Config()) }

// StartHeartbeat makes a control plane write its heartbeat every second,
// until ctx ends.
func (rt *Runtime) StartHeartbeat(ctx context.Context) { startHeartbeat(ctx, rt.Config()) }

// PlatformEpoch reads when the platform epoch was last raised, on a control
// plane (and its read side in a region) from its own database; nil off one.
func (rt *Runtime) PlatformEpoch() func(context.Context) (time.Time, error) {
	if d := rt.Config().directory(); d != nil {
		return d.EpochAt
	}
	return nil
}

func (c Config) directory() *Directory {
	if c.s == nil {
		return nil
	}
	return c.s.dir
}

func (c Config) platform() *Platform {
	if c.s == nil {
		return nil
	}
	return c.s.platform
}

func (c Config) claimAnswerer() ClaimAnswerer {
	if c.s == nil {
		return nil
	}
	c.s.mu.RLock()
	defer c.s.mu.RUnlock()
	return c.s.claims
}

func (c Config) personOf() PersonOf {
	if c.s == nil {
		return nil
	}
	c.s.mu.RLock()
	defer c.s.mu.RUnlock()
	return c.s.personOf
}

// platformReader is the control plane's read side in this process, nil
// without one.
func (c Config) platformReader() http.Handler {
	if c.s == nil {
		return nil
	}
	c.s.mu.RLock()
	defer c.s.mu.RUnlock()
	return c.s.reader
}

// localPlatform is the control plane in this process, nil without one.
func (c Config) localPlatform() http.Handler {
	if c.s == nil {
		return nil
	}
	c.s.mu.RLock()
	defer c.s.mu.RUnlock()
	return c.s.local
}
