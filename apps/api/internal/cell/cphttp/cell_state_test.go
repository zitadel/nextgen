package cphttp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
)

// A cell asks the platform about its own state before an anonymous create
// (ADR 103 §11), keeps the answer 10 s, and keeps the last one while the
// platform cannot answer.
func TestACellKnowsWhetherItTakesNewProjects(t *testing.T) {
	t.Parallel()
	var (
		mu      sync.Mutex
		state   = cell.CellActive
		status  = http.StatusOK
		code    string
		asked   atomic.Int32
		answers = func(w http.ResponseWriter, r *http.Request) {
			asked.Add(1)
			require.Equal(t, cell.PathCellState, r.URL.Path)
			mu.Lock()
			defer mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			if status != http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message": "no"})
				return
			}
			_ = json.NewEncoder(w).Encode(cell.CellStateResponse{CellID: "us1", State: state, Residencies: []string{"eu1"}})
		}
	)
	set := func(s cell.CellState, st int, c string) {
		mu.Lock()
		defer mu.Unlock()
		state, status, code = s, st, c
	}
	server := httptest.NewServer(http.HandlerFunc(answers))
	t.Cleanup(server.Close)
	clk := newClock()
	client := cphttp.NewClient(server.URL, server.Client(), cphttp.WithClock(clk.Now), cphttp.WithTimeout(200*time.Millisecond))

	takes, _, err := client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.True(t, takes, "an active cell takes new projects")

	set(cell.CellDraining, http.StatusOK, "")
	takes, _, err = client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.True(t, takes, "the answer is kept 10 s")
	assert.EqualValues(t, 1, asked.Load())

	clk.advance(10 * time.Second)
	takes, residencies, err := client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.False(t, takes, "a draining cell takes none")
	assert.Equal(t, []string{"eu1"}, residencies)

	set(cell.CellActive, http.StatusBadGateway, "")
	clk.advance(time.Hour)
	takes, _, err = client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.False(t, takes, "while the platform cannot answer, the last answer stands")
	assert.EqualValues(t, 3, asked.Load())

	set(cell.CellActive, http.StatusOK, "")
	takes, _, err = client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.False(t, takes, "the last answer stands for the second after a failure")
	assert.EqualValues(t, 3, asked.Load(), "the platform is not asked again within it")

	clk.advance(time.Second)
	takes, _, err = client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.True(t, takes, "the platform is asked again after it")
	assert.EqualValues(t, 4, asked.Load())

	set(cell.CellActive, http.StatusUnauthorized, cell.ErrCodeAssertionRefused)
	clk.advance(10 * time.Second)
	takes, _, err = client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.False(t, takes, "a cell whose assertion the platform refuses (retired) takes none")
	assert.EqualValues(t, 5, asked.Load(), "the platform said so")

	asked.Store(0)
	fresh := cphttp.NewClient(server.URL, server.Client(), cphttp.WithClock(clk.Now), cphttp.WithTimeout(200*time.Millisecond))
	set(cell.CellActive, http.StatusBadGateway, "")
	takes, _, err = fresh.TakesNewProjects(t.Context())
	assert.Error(t, err)
	assert.True(t, takes, "a cell that never got an answer takes projects while the platform cannot say")

	set(cell.CellDraining, http.StatusOK, "")
	takes, _, err = fresh.TakesNewProjects(t.Context())
	assert.ErrorIs(t, err, domain.ErrPlatformUnavailable(), "the failure is answered for the second after it")
	assert.True(t, takes)
	assert.EqualValues(t, 1, asked.Load(), "the platform is not asked again within it")

	clk.advance(time.Second)
	takes, _, err = fresh.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.False(t, takes, "the platform is asked again after it")
	assert.EqualValues(t, 2, asked.Load())
}

// roundTrip is an http.RoundTripper: a platform that answers when a test
// says.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// takesAnswer is what TakesNewProjects answered a caller.
type takesAnswer struct {
	takes bool
	err   error
}

// asksInBackground calls TakesNewProjects as another request does.
func asksInBackground(ctx context.Context, client *cphttp.Client) <-chan takesAnswer {
	answered := make(chan takesAnswer, 1)
	go func() {
		takes, _, err := client.TakesNewProjects(ctx)
		answered <- takesAnswer{takes: takes, err: err}
	}()
	return answered
}

// answerOf is what came on answered, which must not wait for the platform.
func answerOf(t *testing.T, answered <-chan takesAnswer, why string) takesAnswer {
	t.Helper()
	select {
	case got := <-answered:
		return got
	case <-time.After(10 * time.Second):
		require.FailNow(t, "the caller still waits", why)
		return takesAnswer{}
	}
}

// Creates that arrive while the platform hangs share one question and its
// failure, so none waits for the timeouts of the ones before it.
func TestConcurrentCreatesShareOneQuestionToAHangingPlatform(t *testing.T) {
	t.Parallel()
	var asked atomic.Int32
	hangs := roundTrip(func(r *http.Request) (*http.Response, error) {
		asked.Add(1)
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	client := cphttp.NewClient("http://platform.example", &http.Client{Transport: hangs},
		cphttp.WithClock(newClock().Now), cphttp.WithTimeout(100*time.Millisecond))

	var callers []<-chan takesAnswer
	for range 10 {
		callers = append(callers, asksInBackground(t.Context(), client))
	}
	for _, answered := range callers {
		got := answerOf(t, answered, "the platform's timeout ends every caller's wait")
		assert.True(t, got.takes)
		assert.ErrorIs(t, got.err, domain.ErrPlatformUnavailable())
	}
	assert.EqualValues(t, 1, asked.Load(), "one question for all of them")
}

// A caller whose request ends stops waiting at once, and the question goes
// on for the others, also when it was that caller's.
func TestACallerThatLeavesDoesNotEndTheOthersQuestion(t *testing.T) {
	t.Parallel()
	var (
		asked   atomic.Int32
		asking  = make(chan struct{}, 1)
		release = make(chan struct{})
	)
	waits := roundTrip(func(r *http.Request) (*http.Response, error) {
		asked.Add(1)
		asking <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"cell_id":"us1","state":"draining","residencies":["eu1"]}`)),
			Request:    r,
		}, nil
	})
	client := cphttp.NewClient("http://platform.example", &http.Client{Transport: waits},
		cphttp.WithClock(newClock().Now), cphttp.WithTimeout(time.Minute))

	leaving, leave := context.WithCancel(t.Context())
	first := asksInBackground(leaving, client)
	<-asking
	stays := asksInBackground(t.Context(), client)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	got := answerOf(t, asksInBackground(gone, client), "its request has ended")
	assert.True(t, got.takes)
	assert.ErrorIs(t, got.err, domain.ErrPlatformUnavailable())
	leave()
	got = answerOf(t, first, "its request has ended")
	assert.True(t, got.takes)
	assert.ErrorIs(t, got.err, domain.ErrPlatformUnavailable())

	close(release)
	got = answerOf(t, stays, "the platform answered")
	assert.NoError(t, got.err)
	assert.False(t, got.takes, "the platform's answer, not the failure of the caller that left")
	assert.EqualValues(t, 1, asked.Load())
}
