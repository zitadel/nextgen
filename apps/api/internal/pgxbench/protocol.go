package pgxbench

import (
	"context"
	"io"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
)

// Serialized Wasm calls each use one current request. No request context is
// stored on the pgx connection, which can outlive this invocation.
var current atomic.Pointer[run]

func ObserveWire(ctx context.Context, cfg *pgx.ConnConfig) {
	Count(ctx, "dialing", 1)
	makeFrontend := cfg.BuildFrontend
	cfg.BuildFrontend = func(r io.Reader, w io.Writer) *pgproto3.Frontend {
		c := &counter{r: r, w: w}
		return makeFrontend(c, c)
	}
}

type counter struct {
	r io.Reader
	w io.Writer
}

func (c *counter) Read(b []byte) (int, error) {
	t := time.Now()
	n, err := c.r.Read(b)
	if n > 0 {
		tally("read", n, t)
	}
	return n, err
}
func (c *counter) Write(b []byte) (int, error) {
	t := time.Now()
	n, err := c.w.Write(b)
	if n > 0 {
		tally("flush", n, t)
	}
	return n, err
}
func tally(k string, n int, t time.Time) {
	s := current.Load()
	if s == nil {
		return
	}
	d := time.Since(t).Microseconds()
	s.Lock()
	defer s.Unlock()
	if s.data["dialing"] > s.data["ready"] {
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
