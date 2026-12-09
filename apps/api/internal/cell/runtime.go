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
		if s.platform != nil {
			s.platform.own = s.outbox.db
		}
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
func (rt *Runtime) SetClaimAnswerer(a ClaimAnswerer) { store(rt.cfg.s, &rt.cfg.s.claims, a) }

// SetPersonOf installs how the control plane finds a request's person.
func (rt *Runtime) SetPersonOf(f PersonOf) { store(rt.cfg.s, &rt.cfg.s.personOf, f) }

// SetPlatformAnswerers installs the Check code a cell in the global control
// plane mode runs: reader over the platform reader, primary over the
// primary alone.
func (rt *Runtime) SetPlatformAnswerers(reader, primary Answerer) {
	var remote *PlatformRemote
	if pf := rt.cfg.platform(); pf != nil && reader != nil && primary != nil {
		remote = &PlatformRemote{platform: pf, reader: reader, primary: primary}
	}
	store(rt.cfg.s, &rt.cfg.s.remote, remote)
}

// PlatformRemote is the cell's PlatformRemote, nil outside the global
// control plane mode.
func (rt *Runtime) PlatformRemote() *PlatformRemote {
	return load(rt.Config(), func(s *shared) *PlatformRemote { return s.remote })
}

// SetLocalPlatform makes h, the control plane in this process, serve what
// this cell sends the control plane: in memory, on the control plane's
// explicit path ("/cp/..."), with the same signed markers a request through
// the edge carries. Only the lead's cell has one.
func (rt *Runtime) SetLocalPlatform(h http.Handler) { store(rt.cfg.s, &rt.cfg.s.local, h) }

// SetPlatformReader makes h, the control plane's handlers over this region's
// copy of its database, answer what this cell would otherwise ask the lead
// to read (see readsHere). Only a cell that does not lead has one.
func (rt *Runtime) SetPlatformReader(h http.Handler) { store(rt.cfg.s, &rt.cfg.s.reader, h) }

// Wrap routes next's requests by cell: a cell serves what is its own and
// relays the rest, a control plane forwards what belongs to a cell.
func (rt *Runtime) Wrap(next http.Handler) http.Handler { return wrap(rt.Config(), next) }

// ForwardPersons is the control plane's forwarding alone, for requests that
// reach the API in-process and not through Wrap: the MCP endpoint's tool
// calls. A person's call about a project in a cell goes to that cell on a
// hop that names them, as it would over HTTP; everything else, and anything
// off the control plane, goes to next.
func (rt *Runtime) ForwardPersons(next http.Handler) http.Handler {
	cfg := rt.Config()
	if !cfg.IsControlPlane() {
		return next
	}
	return &controlPlane{cfg: cfg, next: next, dir: cfg.directory(), region: servingRegion(), inProcess: true}
}

// SetAbandoner sets how a cell removes a project its control plane
// abandoned.
func (rt *Runtime) SetAbandoner(a Abandoner) { store(rt.cfg.s, &rt.cfg.s.abandon, a) }

// Migrate creates the control plane's cell tables (see migrate).
func (rt *Runtime) Migrate(ctx context.Context) error { return migrate(ctx, rt.Config()) }

// PlatformEpoch reads when the platform epoch was last raised, on a control
// plane (and its read side in a region) from its own database; nil off one.
func (rt *Runtime) PlatformEpoch() func(context.Context) (time.Time, error) {
	if d := rt.Config().directory(); d != nil {
		return d.EpochAt
	}
	return nil
}

// store sets a field of s, which a Set method installs at start.
func store[T any](s *shared, field *T, v T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*field = v
}

// load reads a field of c's shared state: the zero value on a Config built
// by hand.
func load[T any](c Config, field func(*shared) T) T {
	if c.s == nil {
		var zero T
		return zero
	}
	c.s.mu.RLock()
	defer c.s.mu.RUnlock()
	return field(c.s)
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
	return load(c, func(s *shared) ClaimAnswerer { return s.claims })
}

func (c Config) personOf() PersonOf { return load(c, func(s *shared) PersonOf { return s.personOf }) }

// platformReader is the control plane's read side in this process, nil
// without one.
func (c Config) platformReader() http.Handler {
	return load(c, func(s *shared) http.Handler { return s.reader })
}

// localPlatform is the control plane in this process, nil without one.
func (c Config) localPlatform() http.Handler {
	return load(c, func(s *shared) http.Handler { return s.local })
}
