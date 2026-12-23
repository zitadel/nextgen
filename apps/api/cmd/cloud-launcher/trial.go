package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zitadel/nextgen/cmd/server"
)

// The container runtime trial: a preview's server answers under /api/trial/ with
// what its instance saw, so scripts/container-trial.mjs can compare Vercel's
// container runtime with its Go runtime on one deployment. It reports runtime
// facts only, never configuration, and never runs in production.
//
//	GET /api/trial/status?hold=<ms>    this instance, after holding the request
//	GET /api/trial/after?seconds=<n>   answers at once, then works for n seconds
//	GET /api/trial/telemetry           whether Vercel takes spans and metrics here
const (
	trialPrefix   = "/api/trial/"
	trialMaxHold  = 10 * time.Second
	trialMaxAfter = 2 * time.Minute

	heartbeatEvery = time.Second
	afterEvery     = 250 * time.Millisecond
)

// ticks counts the beats of a loop and the longest pause between two of them,
// by the wall clock: the monotonic clock may stop with a paused instance.
type ticks struct {
	Count    int   `json:"count"`
	MaxGapMS int64 `json:"max_gap_ms"`
	last     time.Time
}

func (t *ticks) beat(now time.Time) {
	if !t.last.IsZero() {
		t.MaxGapMS = max(t.MaxGapMS, now.Sub(t.last).Milliseconds())
	}
	t.Count++
	t.last = now
}

// afterWork is the work one /api/trial/after request left behind.
type afterWork struct {
	Expected   int   `json:"expected"`
	Ticks      ticks `json:"ticks"`
	Done       bool  `json:"done"`
	FinishedMS int64 `json:"finished_ms"`
}

type trial struct {
	instance string
	runtime  string
	started  time.Time

	mu          sync.Mutex
	requests    int
	inFlight    int
	maxInFlight int
	heartbeat   ticks
	after       *afterWork
}

// startTrial mounts the trial's endpoints in front of the server's, on a
// preview only. The function it returns reports the instance's end and belongs
// after the server's own shutdown.
func startTrial() func() {
	if os.Getenv("VERCEL_ENV") != "preview" {
		return func() {}
	}
	id := make([]byte, 6)
	_, _ = rand.Read(id)
	t := &trial{instance: hex.EncodeToString(id), runtime: os.Getenv("TRIAL_RUNTIME"), started: wallNow()}
	if t.runtime == "" {
		t.runtime = "go"
	}
	slog.Info("trial: instance started", "trial.instance", t.instance, "trial.runtime", t.runtime)
	go t.beatForever()
	server.WrapHandler = t.wrap
	return t.reportShutdown
}

// wallNow is the time without its monotonic reading.
func wallNow() time.Time { return time.Now().Round(0) }

func (t *trial) beatForever() {
	for {
		t.mu.Lock()
		t.heartbeat.beat(wallNow())
		t.mu.Unlock()
		time.Sleep(heartbeatEvery)
	}
}

// reportShutdown runs once the server has shut down cleanly, which on Vercel
// follows a SIGTERM. The span shows whether telemetry sent that late arrives.
func (t *trial) reportShutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), telemetryTimeout)
	defer cancel()
	probe := newTrialSpan("shutdown")
	answer := t.sendSpan(ctx, "tcp", collectorAddress(), probe)
	t.mu.Lock()
	defer t.mu.Unlock()
	slog.Info("trial: instance stopped", "trial.instance", t.instance, "trial.runtime", t.runtime,
		"trial.uptime_ms", wallNow().Sub(t.started).Milliseconds(), "trial.requests", t.requests,
		"trial.heartbeats", t.heartbeat.Count, "trial.max_gap_ms", t.heartbeat.MaxGapMS,
		"trial.trace_id", probe.traceID, "trial.span", answer)
}

func (t *trial) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived := wallNow()
		t.mu.Lock()
		t.requests++
		number := t.requests
		t.inFlight++
		t.maxInFlight = max(t.maxInFlight, t.inFlight)
		t.mu.Unlock()
		defer func() {
			t.mu.Lock()
			t.inFlight--
			t.mu.Unlock()
		}()
		w.Header().Set("X-Trial-Instance", t.instance)
		w.Header().Set("X-Trial-Runtime", t.runtime)
		w.Header().Set("X-Trial-Request", strconv.Itoa(number))
		w.Header().Set("X-Trial-Uptime-Ms", strconv.FormatInt(arrived.Sub(t.started).Milliseconds(), 10))
		switch r.URL.Path {
		case trialPrefix + "status":
			time.Sleep(queryDuration(r, "hold", time.Millisecond, trialMaxHold))
			t.writeStatus(w)
		case trialPrefix + "after":
			t.workAfter(queryDuration(r, "seconds", time.Second, trialMaxAfter))
			t.writeStatus(w)
		case trialPrefix + "telemetry":
			writeTrialJSON(w, t.probeTelemetry(r.Context()))
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// queryDuration reads a whole number of units from the query, capped at limit.
func queryDuration(r *http.Request, name string, unit, limit time.Duration) time.Duration {
	n, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || n <= 0 {
		return 0
	}
	if n > int(limit/unit) {
		return limit
	}
	return time.Duration(n) * unit
}

// workAfter starts work that outlives the request: a little hashing four
// times a second, so a throttled CPU shows as well as a paused instance.
func (t *trial) workAfter(d time.Duration) {
	work := &afterWork{Expected: int(d / afterEvery)}
	t.mu.Lock()
	t.after = work
	t.mu.Unlock()
	go func() {
		began := wallNow()
		block := make([]byte, 1<<20)
		for range work.Expected {
			time.Sleep(afterEvery)
			_ = sha256.Sum256(block)
			t.mu.Lock()
			work.Ticks.beat(wallNow())
			t.mu.Unlock()
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		work.Done = true
		work.FinishedMS = wallNow().Sub(began).Milliseconds()
		slog.Info("trial: work after the response finished", "trial.instance", t.instance, "trial.runtime", t.runtime,
			"trial.expected_ms", int64(work.Expected)*afterEvery.Milliseconds(), "trial.finished_ms", work.FinishedMS)
	}()
}

func (t *trial) writeStatus(w http.ResponseWriter) {
	// Whether a server that is not root could take port 80 here.
	unprivileged, _ := os.ReadFile("/proc/sys/net/ipv4/ip_unprivileged_port_start")
	memoryLimit := debug.SetMemoryLimit(-1)
	if memoryLimit == math.MaxInt64 {
		memoryLimit = 0
	}
	t.mu.Lock()
	status := map[string]any{
		"instance":                t.instance,
		"runtime":                 t.runtime,
		"uptime_ms":               wallNow().Sub(t.started).Milliseconds(),
		"requests":                t.requests,
		"max_in_flight":           t.maxInFlight,
		"heartbeat":               t.heartbeat,
		"region":                  os.Getenv("VERCEL_REGION"),
		"uid":                     os.Getuid(),
		"cpus":                    runtime.NumCPU(),
		"memory_limit":            memoryLimit,
		"unprivileged_port_start": strings.TrimSpace(string(unprivileged)),
	}
	if t.after != nil {
		status["after"] = *t.after
	}
	t.mu.Unlock()
	writeTrialJSON(w, status)
}

func writeTrialJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(body)
}
