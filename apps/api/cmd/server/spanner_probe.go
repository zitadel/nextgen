package server

// Test branch only (Vercel + Spanner latency test): a probe that times
// Spanner operations from inside the function, so the round trip from a
// Vercel region to each Spanner configuration is measured without client or
// edge noise. Mounted only when SPANNER_PROBE_TOKEN and
// SPANNER_PROBE_DATABASES (name=projects/.../databases/...,...) are set.

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/spanner"
	"google.golang.org/api/iterator"
)

const spannerProbePath = "/api/v1/__spanner_probe"

type spannerProbe struct {
	token     string
	databases map[string]string

	mu      sync.Mutex
	clients map[string]*spanner.Client
}

func newSpannerProbe() *spannerProbe {
	token := os.Getenv("SPANNER_PROBE_TOKEN")
	list := os.Getenv("SPANNER_PROBE_DATABASES")
	if len(token) < 16 || list == "" {
		return nil
	}
	dbs := map[string]string{}
	for _, entry := range strings.Split(list, ",") {
		name, path, ok := strings.Cut(strings.TrimSpace(entry), "=")
		if ok && name != "" && path != "" {
			dbs[name] = path
		}
	}
	if len(dbs) == 0 {
		return nil
	}
	return &spannerProbe{token: token, databases: dbs, clients: map[string]*spanner.Client{}}
}

// client returns the cached client for name and how long creating it took
// (0 when it was cached).
func (p *spannerProbe) client(ctx context.Context, name string) (*spanner.Client, time.Duration, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.clients[name]; ok {
		return c, 0, nil
	}
	path, ok := p.databases[name]
	if !ok {
		return nil, 0, errors.New("unknown database")
	}
	start := time.Now()
	c, err := spanner.NewClient(context.WithoutCancel(ctx), path)
	if err != nil {
		return nil, 0, err
	}
	p.clients[name] = c
	return c, time.Since(start), nil
}

type probeStats struct {
	N      int     `json:"n"`
	Errors int     `json:"errors"`
	MinMS  float64 `json:"min_ms"`
	P50MS  float64 `json:"p50_ms"`
	P90MS  float64 `json:"p90_ms"`
	MaxMS  float64 `json:"max_ms"`
	First  float64 `json:"first_ms"`
	LastEr string  `json:"last_error,omitempty"`
}

func summarize(samples []time.Duration, errs int, lastErr error) probeStats {
	s := probeStats{N: len(samples), Errors: errs}
	if lastErr != nil {
		s.LastEr = lastErr.Error()
	}
	if len(samples) == 0 {
		return s
	}
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	s.First = ms(samples[0])
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	pick := func(q float64) time.Duration { return sorted[int(q*float64(len(sorted)-1)+0.5)] }
	s.MinMS, s.P50MS, s.P90MS, s.MaxMS = ms(sorted[0]), ms(pick(0.5)), ms(pick(0.9)), ms(sorted[len(sorted)-1])
	return s
}

func (p *spannerProbe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(q.Get("token")), []byte(p.token)) != 1 {
		http.NotFound(w, r)
		return
	}
	// Echo only a configured name, never the request's own text.
	name := ""
	for key := range p.databases {
		if key == q.Get("db") {
			name = key
		}
	}
	if name == "" {
		http.Error(w, "unknown database", http.StatusBadRequest)
		return
	}
	n, _ := strconv.Atoi(q.Get("n"))
	if n <= 0 || n > 200 {
		n = 20
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	c, created, err := p.client(ctx, name)
	if err != nil {
		http.Error(w, "spanner client unavailable", http.StatusBadGateway)
		return
	}

	type op struct {
		name string
		run  func() error
	}
	read := func(tb spanner.TimestampBound) func() error {
		return func() error {
			it := c.Single().WithTimestampBound(tb).Query(ctx, spanner.Statement{
				SQL:    "SELECT id FROM projects WHERE id = @id",
				Params: map[string]any{"id": "proj_platform"},
			})
			defer it.Stop()
			if _, err := it.Next(); err != nil && !errors.Is(err, iterator.Done) {
				return err
			}
			return nil
		}
	}
	ops := []op{
		{"strong_read", read(spanner.StrongRead())},
		{"stale_read_10s", read(spanner.ExactStaleness(10 * time.Second))},
		{"rw_txn_read_update", func() error {
			_, err := c.ReadWriteTransaction(ctx, func(ctx context.Context, tx *spanner.ReadWriteTransaction) error {
				it := tx.Query(ctx, spanner.Statement{SQL: "SELECT n FROM spanner_probe WHERE id = 'probe'"})
				defer it.Stop()
				if _, err := it.Next(); err != nil && !errors.Is(err, iterator.Done) {
					return err
				}
				_, err := tx.Update(ctx, spanner.Statement{SQL: "INSERT OR UPDATE INTO spanner_probe (id, n, ts) VALUES ('probe', 1, PENDING_COMMIT_TIMESTAMP())"})
				return err
			})
			return err
		}},
	}
	only := q.Get("ops")
	result := map[string]any{
		"db":                name,
		"database":          p.databases[name],
		"region":            os.Getenv("VERCEL_REGION"),
		"client_created_ms": float64(created.Microseconds()) / 1000,
		"iterations":        n,
	}
	stats := map[string]probeStats{}
	for _, o := range ops {
		if only != "" && !strings.Contains(only, o.name) {
			continue
		}
		var samples []time.Duration
		errs := 0
		var lastErr error
		for range n {
			start := time.Now()
			if err := o.run(); err != nil {
				errs++
				lastErr = err
				continue
			}
			samples = append(samples, time.Since(start))
		}
		stats[o.name] = summarize(samples, errs, lastErr)
	}
	result["ops"] = stats
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(result)
}
