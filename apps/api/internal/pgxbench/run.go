// Temporary PGX-PREVIEW-1 instrumentation. Only bounded counters and
// microsecond timings leave the process, including in the no-export Wasm build.
package pgxbench

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type key struct{}
type timer string
type run struct {
	sync.Mutex
	mode pgx.QueryExecMode
	data map[string]int64
}

var started atomic.Bool

func Wrap(h http.Handler) http.Handler {
	if os.Getenv("VERCEL_ENV") != "preview" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cold := !started.Swap(true)
		path := r.URL.Path
		if r.Method != "POST" || !(path == "/api/v1/flows" || path == "/api/v1/sessions/exchange" || strings.HasPrefix(path, "/api/v1/flows/") && strings.HasSuffix(path, "/submit")) {
			h.ServeHTTP(w, r)
			return
		}
		s := &run{data: map[string]int64{}}
		switch r.Header.Get("X-Pgx-Mode") {
		case "exec":
			s.mode = pgx.QueryExecModeExec
		case "cache_describe":
			s.mode = pgx.QueryExecModeCacheDescribe
		default:
			h.ServeHTTP(w, r)
			return
		}
		if cold {
			s.data["cold"] = 1
		}
		if runtime.GOOS == "js" {
			current.Store(s)
			defer current.Store(nil)
		}
		rec := httptest.NewRecorder()
		start := time.Now()
		h.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), key{}, s)))
		s.Lock()
		s.data["app"] = time.Since(start).Microseconds()
		b, _ := json.Marshal(s.data)
		s.Unlock()
		maps.Copy(w.Header(), rec.Header())
		w.Header().Set("X-Pgx-Trace", string(b))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
	})
}
func Args(ctx context.Context, a []any) []any {
	if s, ok := ctx.Value(key{}).(*run); ok {
		return append([]any{s.mode}, a...)
	}
	return a
}
func Count(ctx context.Context, k string, v int64) {
	if s, ok := ctx.Value(key{}).(*run); ok {
		s.Lock()
		s.data[k] += v
		s.Unlock()
	}
}
func Observe(ctx context.Context, a []any) {
	if len(a) == 0 {
		return
	}
	m, ok := a[0].(pgx.QueryExecMode)
	if !ok {
		Count(ctx, "unmarked", 1)
	} else if m == pgx.QueryExecModeExec {
		Count(ctx, "exec", 1)
	} else if m == pgx.QueryExecModeCacheDescribe {
		Count(ctx, "cache_describe", 1)
	}
}
func Start(ctx context.Context, k string) context.Context {
	if ctx.Value(key{}) == nil {
		return ctx
	}
	return context.WithValue(ctx, timer(k), time.Now())
}
func End(ctx context.Context, k string) {
	if t, ok := ctx.Value(timer(k)).(time.Time); ok {
		Count(ctx, k, time.Since(t).Microseconds())
		Count(ctx, k+"n", 1)
	}
}
