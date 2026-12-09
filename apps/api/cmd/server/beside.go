package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/trace"

	slogctx "github.com/veqryn/slog-context"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/instrumentation/instance"
)

// Beside is the control plane a cell's server runs beside it, in the same
// process: the lead's function of a deployment with one function per region.
// The launcher renders the control plane's configuration as it would for a
// server of its own, and hands it over here.
type Beside struct {
	// ConfigPath is the control plane's rendered configuration file.
	ConfigPath string
	// Env is the environment the control plane's configuration is read
	// under: the deployment's, before the launcher pointed it at the cell.
	Env []string
	// Reader makes it the control plane's read side: its configuration
	// names the region's copy of the control plane's database, and the
	// cell answers platform reads from it (cell/platform_read.go). The
	// lead's function runs the control plane itself, not a reader.
	Reader bool
}

// Option configures the server command.
type Option func(*options)

type options struct {
	beside *Beside
}

// WithPlatformBeside makes the server command run the control plane beside
// the cell it serves, in this process.
func WithPlatformBeside(b Beside) Option {
	return func(o *options) { o.beside = &b }
}

// loadBeside reads the control plane's configuration under its own
// environment, then puts the process's environment back. It runs at start,
// before anything else of the server does.
func loadBeside(b Beside, overrides ...configOverride) (Config, error) {
	saved := os.Environ()
	defer setEnviron(saved)
	setEnviron(b.Env)
	cfg, err := loadConfig(b.ConfigPath, overrides...)
	if err != nil {
		return Config{}, err
	}
	cfg.Cell = cell.New(cell.FromEnv())
	if !cfg.Cell.Config().IsControlPlane() {
		slog.Warn("the server beside this cell is not a control plane: it names no cells")
	}
	return cfg, nil
}

func setEnviron(env []string) {
	os.Clearenv()
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			_ = os.Setenv(k, v)
		}
	}
}

// besideWait is how long a request for the control plane waits for it to
// start before it is answered 503.
var besideWait = 10 * time.Second

// beside is an app built in the background and built again, waiting longer
// each time, while it fails (its database unreachable): the control plane
// in the lead's process, the cell answering its own requests meanwhile and
// the control plane's 503 until it is up; and the lead's cell itself, whose
// router sends the control plane its requests meanwhile.
type beside struct {
	ready   chan struct{}
	handler http.Handler
	// reader: the control plane's read side (Beside.Reader).
	reader bool

	mu     sync.Mutex
	app    *app
	cancel context.CancelFunc
	done   chan struct{}
}

func startBeside(ctx context.Context, proc *process, cfg Config, do phases) *beside {
	ctx, cancel := context.WithCancel(ctx)
	b := &beside{ready: make(chan struct{}), reader: do.queue != nil, cancel: cancel, done: make(chan struct{})}
	go b.build(ctx, proc, cfg, do)
	return b
}

func (b *beside) build(ctx context.Context, proc *process, cfg Config, do phases) {
	defer close(b.done)
	what := "the lead's cell"
	switch {
	case do.queue != nil:
		what = "the control plane's read side beside this cell"
	case do.beside:
		what = "the control plane beside this cell"
	}
	backoff := time.Second
	for {
		a, err := buildApp(ctx, proc, cfg, nil, do)
		if err == nil {
			b.mu.Lock()
			b.app = a
			b.mu.Unlock()
			b.handler = a.handler
			// Marked before the requests waiting for it go on, so the first
			// of them can carry it.
			switch {
			case do.queue != nil:
				instance.Mark(instance.StepPlatformReader)
			case do.beside:
				instance.Mark(instance.StepControlPlane)
			}
			close(b.ready)
			slog.Info(what + " runs")
			// A copy takes no key migration either: the lead's does it.
			// Cells verify the platform's access tokens with the public
			// halves it stores.
			if do.queue == nil {
				go migrateKeys(ctx, a.keys)
			}
			return
		}
		slog.Error(what+" did not start; trying again", slogctx.Err(err), slog.Duration("in", backoff))
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

// servedOr serves with the app once it is built, and with starting until
// then.
func (b *beside) servedOr(starting http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-b.ready:
			b.handler.ServeHTTP(w, r)
		default:
			starting.ServeHTTP(w, r)
		}
	})
}

// close stops building the control plane and closes it.
func (b *beside) close() {
	b.cancel()
	<-b.done
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.app != nil {
		b.app.close()
	}
}

// ServeHTTP hands a request to the control plane, across the boundary
// between the two apps: the control plane sees the request's cancellation
// and trace, and none of what the cell's middleware stored in its context.
func (b *beside) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	wait := besideWait
	if b.reader {
		// A read side that is not up yet is not waited for: the lead
		// answers meanwhile (cell/platform_read.go).
		wait = 0
	}
	select {
	case <-b.ready:
	default:
		select {
		case <-b.ready:
		case <-r.Context().Done():
			return
		case <-time.After(wait):
			b.starting(w)
			return
		}
	}
	ctx, done := crossApp(r.Context())
	defer done()
	b.handler.ServeHTTP(w, r.WithContext(ctx))
}

// starting answers a request the control plane beside this cell is not up
// for yet.
func (b *beside) starting(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Retry-After", "5")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write(cell.PublicErrorJSON("cell.platform_unavailable", "the control plane is starting"))
}

// crossApp is the context a request carries into the other app: the
// parent's cancellation, deadline and span, and the server's own values,
// but none of the values the first app's middleware set.
func crossApp(parent context.Context) (context.Context, func()) {
	ctx := trace.ContextWithSpan(context.Background(), trace.SpanFromContext(parent))
	for _, key := range []any{http.ServerContextKey, http.LocalAddrContextKey} {
		if v := parent.Value(key); v != nil {
			ctx = context.WithValue(ctx, key, v)
		}
	}
	var cancelDeadline context.CancelFunc = func() {}
	if d, ok := parent.Deadline(); ok {
		ctx, cancelDeadline = context.WithDeadline(ctx, d)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(parent, func() { cancel(context.Cause(parent)) })
	return ctx, func() {
		stop()
		cancel(nil)
		cancelDeadline()
	}
}
