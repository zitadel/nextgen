package pgxbench

import (
	"context"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
)

// BeforeConnect works on a fresh pgx config per dial. The pgx frontend
// sits above TLS. Count read calls and nonempty flushes without peeking at
// payloads, parsing SQL or emitting any individual message sizes.
func ObserveWire(ctx context.Context, cfg *pgx.ConnConfig) {
	if _, ok := ctx.Value(key{}).(*run); !ok {
		return
	}
	makeFrontend := cfg.BuildFrontend
	cfg.BuildFrontend = func(r io.Reader, w io.Writer) *pgproto3.Frontend {
		c := &counter{ctx: ctx, r: r, w: w}
		return makeFrontend(c, c)
	}
}

type counter struct {
	ctx context.Context
	r   io.Reader
	w   io.Writer
}

func (c *counter) Read(b []byte) (int, error) {
	t := time.Now()
	n, err := c.r.Read(b)
	if n > 0 {
		tally(c.ctx, "read", n, t)
	}
	return n, err
}
func (c *counter) Write(b []byte) (int, error) {
	t := time.Now()
	n, err := c.w.Write(b)
	if n > 0 {
		tally(c.ctx, "flush", n, t)
	}
	return n, err
}
func tally(ctx context.Context, k string, n int, t time.Time) {
	s, ok := ctx.Value(key{}).(*run)
	if !ok {
		return
	}
	d := time.Since(t).Microseconds()
	s.Lock()
	defer s.Unlock()
	if s.data["ready"] == 0 {
		k = "init" + k
	}
	s.data[k+"n"]++
	s.data[k+"us"] += d
	s.data[k+"bytes"] += int64(n)
}

// Preserve cancellation and tracing. The preview-only identity check is
// setup work and must not change the application's query-mode counters.
func GuardContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, key{}, struct{}{})
}
