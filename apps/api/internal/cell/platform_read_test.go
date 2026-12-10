package cell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// readingCell is the us1 cell of a deployment eu1 leads, with the control
// plane's read side beside it (reader) and a copy the given time behind.
func readingCell(edge string, reader http.Handler, staleMs int64) Config {
	p := newPlatform(Config{Self: "us1"})
	// No probes in a test: the state below is the copy's.
	p.probeLoop.Do(func() {})
	p.primaryState.Store(&primaryProbe{probedAt: time.Now().Add(time.Hour)})
	p.state.Store(&platformState{replicaOK: true, primaryOK: true, staleMs: staleMs, probedAt: time.Now().Add(time.Hour)})
	until := time.Now().Add(time.Hour)
	p.pl["proj_us"] = placementEntry{pl: Placement{ProjectID: "proj_us", Cell: "us1"}, found: true, until: until}
	p.pl["proj_gone"] = placementEntry{found: false, until: until}
	return Config{Self: "us1", Lead: "eu1", Base: edge, Bypass: "bypass", Secret: []byte("hop-secret"), s: &shared{platform: p, reader: reader}}
}

// lead is the lead's function behind the edge: it records what reached it.
type lead struct {
	*httptest.Server
	paths []string
}

func newLead(t *testing.T, status int) *lead {
	l := &lead{}
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.paths = append(l.paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Set-Cookie", "session=lead; Path=/")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "lead")
	}))
	t.Cleanup(l.Close)
	return l
}

// TestARegionAnswersPlatformReadsFromItsCopy: a read the cell would send the
// lead is answered by the control plane's read side in this process, on the
// control plane's path, and the lead is not asked.
func TestARegionAnswersPlatformReadsFromItsCopy(t *testing.T) {
	l := newLead(t, http.StatusOK)
	var got []string
	reader := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		assert.Equal(t, "app.example", r.Host)
		assert.Equal(t, "session=s", r.Header.Get("Cookie"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"from":"copy"}`)
	})
	h := wrap(readingCell(l.URL, reader, 300), http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the cell's own API answered") }))

	for _, path := range []string{
		"/api/v1/platform/users/me",
		"/api/v1/projects/proj_us/members",
		"/api/v1/projects/proj_gone/sessions/me",
	} {
		got = nil
		req := httptest.NewRequest(http.MethodGet, "https://app.example"+path+"?page_size=5", nil)
		req.Header.Set("Cookie", "session=s")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, path)
		assert.Equal(t, `{"from":"copy"}`, w.Body.String(), path)
		assert.Equal(t, []string{"GET /cp" + path + "?page_size=5"}, got, path)
		assert.Equal(t, "us1", w.Header().Get(platformReadHeader), path)
		assert.Equal(t, controlPlanePath, w.Header().Get(servedByHeader), path)
	}
	assert.Empty(t, l.paths, "the lead was asked")
}

// TestARegionAsksTheLeadBeforeItSaysNo: the copy cannot tell "not arrived
// yet" from "does not exist", so its refusal or failure is not the answer:
// the lead's is.
func TestARegionAsksTheLeadBeforeItSaysNo(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		l := newLead(t, http.StatusOK)
		reader := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Set-Cookie", "session=; Max-Age=0")
			w.WriteHeader(status)
		})
		h := wrap(readingCell(l.URL, reader, 300), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "https://app.example/api/v1/platform/users/me", nil)
		req.Header.Set("Cookie", "session=s")
		h.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, status)
		assert.Equal(t, "lead", w.Body.String(), status)
		assert.Equal(t, []string{"GET /eu1/cp/api/v1/platform/users/me"}, l.paths, status)
		assert.Empty(t, w.Header().Get(platformReadHeader), status)
		// Nothing of the copy's answer reaches the caller: a refusal's
		// cleared cookie would sign the console out.
		assert.Equal(t, []string{"session=lead; Path=/"}, w.Header().Values("Set-Cookie"), status)
	}
}

// TestARegionRefusesACallerWithoutACredentialItself: nothing the lead knows
// turns a request without a session or a token into one with, so the
// region's 401 is the answer; its 404 still is not.
func TestARegionRefusesACallerWithoutACredentialItself(t *testing.T) {
	for status, asked := range map[int]bool{http.StatusUnauthorized: false, http.StatusNotFound: true} {
		l := newLead(t, http.StatusOK)
		reader := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		h := wrap(readingCell(l.URL, reader, 300), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://app.example/api/v1/platform/users/me", nil))
		assert.Equal(t, asked, len(l.paths) == 1, status)
		if !asked {
			assert.Equal(t, status, w.Code)
			assert.Equal(t, "us1", w.Header().Get(platformReadHeader))
		}
	}
}

// TestOnlyAFreshCopyAnswersAndOnlyReads: a write, a stream, a caller that
// just wrote, a program and a copy that is behind all go to the lead.
func TestOnlyAFreshCopyAnswersAndOnlyReads(t *testing.T) {
	reader := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the copy answered") })
	for name, tc := range map[string]struct {
		staleMs int64
		method  string
		path    string
		header  [2]string
	}{
		"a write":                {300, http.MethodPost, "/api/v1/platform/invitations", [2]string{}},
		"a delete":               {300, http.MethodDelete, "/api/v1/projects/proj_us/invitations/inv1", [2]string{}},
		"a stream":               {300, http.MethodGet, "/api/v1/platform/users/me", [2]string{"Accept", "text/event-stream"}},
		"the MCP endpoint":       {300, http.MethodGet, "/api/v1/mcp", [2]string{}},
		"a caller that wrote":    {300, http.MethodGet, "/api/v1/platform/users/me", [2]string{"Cookie", freshCookieName + "=1"}},
		"a program's token":      {300, http.MethodGet, "/api/v1/platform/users/me", [2]string{"Authorization", "Bearer pat"}},
		"a copy that is behind":  {staleSwitch.Milliseconds() + 1, http.MethodGet, "/api/v1/platform/users/me", [2]string{}},
		"a copy of unknown lag":  {-1, http.MethodPatch, "/api/v1/projects/proj_us", [2]string{}},
		"a create, to be placed": {300, http.MethodPost, "/api/v1/projects", [2]string{}},
	} {
		l := newLead(t, http.StatusOK)
		h := wrap(readingCell(l.URL, reader, tc.staleMs), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		req := httptest.NewRequest(tc.method, "https://app.example"+tc.path, strings.NewReader("{}"))
		if tc.header[0] != "" {
			req.Header.Set(tc.header[0], tc.header[1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, name)
		assert.Equal(t, []string{tc.method + " /eu1/cp" + tc.path}, l.paths, name)
	}
}

// TestAWriteSendsTheCallersNextReadsToTheLead: the answer to a write the
// lead took marks the caller for freshFor, beside the lead's own cookies. A
// write the lead refused changed nothing, and a read marks nobody.
func TestAWriteSendsTheCallersNextReadsToTheLead(t *testing.T) {
	fresh := func(w *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range w.Result().Cookies() {
			if c.Name == freshCookieName {
				return c
			}
		}
		return nil
	}
	reader := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	do := func(cfg Config, method string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		wrap(cfg, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).
			ServeHTTP(w, httptest.NewRequest(method, "https://app.example/api/v1/platform/invitations", strings.NewReader("{}")))
		return w
	}

	l := newLead(t, http.StatusCreated)
	w := do(readingCell(l.URL, reader, 300), http.MethodPost)
	c := fresh(w)
	require.NotNil(t, c, "a write the lead took")
	assert.Equal(t, int(freshFor/time.Second), c.MaxAge)
	assert.True(t, c.HttpOnly)
	assert.True(t, c.Secure)
	assert.Len(t, w.Result().Cookies(), 2, "the lead's own cookie stays")

	assert.Nil(t, fresh(do(readingCell(l.URL, reader, 300), http.MethodGet)), "a read")

	refusing := newLead(t, http.StatusConflict)
	assert.Nil(t, fresh(do(readingCell(refusing.URL, reader, 300), http.MethodPost)), "a write the lead refused")

	// Without a read side every read goes to the lead already.
	assert.Nil(t, fresh(do(readingCell(l.URL, nil, 300), http.MethodPost)), "a cell without a read side")
}

// TestAnAnswerTooLargeToHoldIsTheLeads: the copy's answer is read whole
// before it is given, up to maxReadAnswer.
func TestAnAnswerTooLargeToHoldIsTheLeads(t *testing.T) {
	l := newLead(t, http.StatusOK)
	reader := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("x"), maxReadAnswer+1))
	})
	h := wrap(readingCell(l.URL, reader, 300), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://app.example/api/v1/platform/users/me", nil))
	assert.Equal(t, "lead", w.Body.String())
}

// TestTheControlPlaneTakesEventsFromCellsOnly: a hand-over is signed for
// events by a cell the control plane knows, and is one batch.
func TestTheControlPlaneTakesEventsFromCellsOnly(t *testing.T) {
	cp := &controlPlane{cfg: Config{Secret: []byte("hop-secret"), Cells: []string{"eu1", "us1"}, s: &shared{}}}
	var took []QueuedEvent
	var from string
	failing := false
	cp.cfg.s.events = func(_ context.Context, cellID string, events []QueuedEvent) error {
		if failing {
			return errors.New("the database is away")
		}
		from, took = cellID, append(took, events...)
		return nil
	}
	us := Config{Self: "us1", Secret: []byte("hop-secret")}
	hand := func(body []byte, purpose string) int {
		bearer, err := us.signAsk(purpose, time.Now(), body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, eventsPath, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		cp.ServeHTTP(rec, req)
		return rec.Code
	}
	batch := func(events ...string) []byte {
		in := eventsHandOver{}
		for _, e := range events {
			in.Events = append(in.Events, QueuedEvent{Event: json.RawMessage(e), WaitedMs: 1200})
		}
		b, err := json.Marshal(in)
		require.NoError(t, err)
		return b
	}

	assert.Equal(t, http.StatusNoContent, hand(batch(`{"id":"evt_1"}`, `{"id":"evt_2"}`), eventsPurpose))
	assert.Equal(t, "us1", from)
	require.Len(t, took, 2)
	assert.JSONEq(t, `{"id":"evt_2"}`, string(took[1].Event))
	assert.Equal(t, int64(1200), took[1].WaitedMs)

	assert.Equal(t, http.StatusUnauthorized, hand(batch(`{"id":"evt_3"}`), claimPurpose), "a bearer for another purpose")
	assert.Equal(t, http.StatusBadRequest, hand([]byte(`{"events":[]}`), eventsPurpose), "an empty hand-over")
	failing = true
	assert.Equal(t, http.StatusServiceUnavailable, hand(batch(`{"id":"evt_3"}`), eventsPurpose), "events that could not be written stay the cell's")
	assert.Len(t, took, 2)

	cp.cfg.s.events = nil
	assert.Equal(t, http.StatusServiceUnavailable, hand(batch(`{"id":"evt_4"}`), eventsPurpose), "a control plane that takes none")
}

// TestARegionAnswersAPostQueryFromItsCopy: a query that takes its filter in a
// POST body (x-zitadel-read-only) is a read: the copy answers it with the
// body as sent, and it marks nobody as having written.
func TestARegionAnswersAPostQueryFromItsCopy(t *testing.T) {
	l := newLead(t, http.StatusOK)
	var got []string
	reader := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(b))
		_, _ = io.WriteString(w, `{"from":"copy"}`)
	})
	h := wrap(readingCell(l.URL, reader, 300), http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the cell's own API answered") }))
	for _, path := range []string{
		"/api/v1/platform/users/query",
		"/api/v1/projects/proj_gone/applications/query",
	} {
		got = nil
		req := httptest.NewRequest(http.MethodPost, "https://app.example"+path, strings.NewReader(`{"page_size":5}`))
		req.Header.Set("Cookie", "session=s")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, path)
		assert.Equal(t, `{"from":"copy"}`, w.Body.String(), path)
		assert.Equal(t, []string{"POST /cp" + path + ` {"page_size":5}`}, got, path)
		assert.Equal(t, "us1", w.Header().Get(platformReadHeader), path)
		for _, c := range w.Result().Cookies() {
			assert.NotEqual(t, freshCookieName, c.Name, path)
		}
	}
	assert.Empty(t, l.paths, "the lead was asked")
}

// TestAPostQueryTheCopyRefusesReachesTheLeadWhole: the copy read the body;
// the lead gets it all the same, and its answer to a query marks nobody.
func TestAPostQueryTheCopyRefusesReachesTheLeadWhole(t *testing.T) {
	var body string
	l := &lead{}
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		l.paths, body = append(l.paths, r.Method+" "+r.URL.Path), string(b)
		_, _ = io.WriteString(w, "lead")
	}))
	t.Cleanup(l.Close)
	reader := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNotFound)
	})
	h := wrap(readingCell(l.URL, reader, 300), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	req := httptest.NewRequest(http.MethodPost, "https://app.example/api/v1/platform/teams/query", strings.NewReader(`{"filter":"x"}`))
	req.Header.Set("Cookie", "session=s")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "lead", w.Body.String())
	assert.Equal(t, []string{"POST /eu1/cp/api/v1/platform/teams/query"}, l.paths)
	assert.Equal(t, `{"filter":"x"}`, body)
	for _, c := range w.Result().Cookies() {
		assert.NotEqual(t, freshCookieName, c.Name)
	}
}
