package service

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

// documentCache is a cache that keeps everything, so a test decides by its
// clock what is fresh.
type documentCache map[string]CachedClientDocument

func (c documentCache) Add(key string, value CachedClientDocument) bool {
	c[key] = value
	return false
}

func (c documentCache) Get(key string) (CachedClientDocument, bool) {
	value, ok := c[key]
	return value, ok
}

// documentHost serves a client's document over TLS. answer writes the
// response of each fetch; requests counts them.
type documentHost struct {
	*httptest.Server
	answer   func(w http.ResponseWriter, r *http.Request, clientID string)
	requests atomic.Int32
}

func newDocumentHost(t *testing.T) *documentHost {
	t.Helper()
	host := &documentHost{}
	host.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host.requests.Add(1)
		host.answer(w, r, host.URL+r.URL.Path)
	}))
	t.Cleanup(host.Close)
	host.answer = serveDocument("")
	return host
}

func (h *documentHost) clientID() string { return h.URL + "/oauth/client-metadata.json" }

// documents reads from the host with the test server's certificate trusted
// and no redirect followed, as the server's own client follows none.
func (h *documentHost) documents(now *time.Time) *ClientDocuments {
	client := h.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	d := NewClientDocuments(client, documentCache{})
	d.now = func() time.Time { return *now }
	return d
}

// serveDocument answers with a valid document, with cacheControl when set.
func serveDocument(cacheControl string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, _ *http.Request, clientID string) {
		w.Header().Set("Content-Type", "application/json")
		if cacheControl != "" {
			w.Header().Set("Cache-Control", cacheControl)
		}
		fmt.Fprintf(w, `{"client_id": %q, "client_name": "Example Code", "redirect_uris": ["http://127.0.0.1/callback"], "grant_types": ["authorization_code", "refresh_token"]}`, clientID)
	}
}

// A document is fetched once and then read from the cache until it is no
// longer fresh: every token request names the client, and a refresh comes
// every five minutes.
func TestClientDocuments_GetReadsADocumentOnce(t *testing.T) {
	t.Parallel()
	host := newDocumentHost(t)
	now := time.Now()
	documents := host.documents(&now)

	got, err := documents.Get(t.Context(), host.clientID())
	require.NoError(t, err)
	assert.Equal(t, domain.ApplicationClientDocument{
		Name: "Example Code", ClientID: new(host.clientID()), Type: "public",
		GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{"http://127.0.0.1/callback"},
	}, got)

	now = now.Add(clientDocumentTTL - time.Second)
	again, err := documents.Get(t.Context(), host.clientID())
	require.NoError(t, err)
	assert.Equal(t, got, again)
	assert.EqualValues(t, 1, host.requests.Load(), "a fresh document is not fetched again")

	now = now.Add(2 * time.Second)
	_, err = documents.Get(t.Context(), host.clientID())
	require.NoError(t, err)
	assert.EqualValues(t, 2, host.requests.Load(), "a document is read again once it is no longer fresh")
}

// A document's host says how long it stands, within the server's bounds: a
// host that forbids caching is still read at most every few minutes, and
// none is trusted for longer than a day.
func TestClientDocuments_FreshnessFollowsCacheControl(t *testing.T) {
	t.Parallel()
	tests := []struct {
		cacheControl string
		want         time.Duration
	}{
		{cacheControl: "", want: clientDocumentTTL},
		{cacheControl: "public, max-age=7200", want: 2 * time.Hour},
		{cacheControl: "max-age=60", want: minClientDocumentTTL},
		{cacheControl: "max-age=0", want: minClientDocumentTTL},
		{cacheControl: "no-store", want: minClientDocumentTTL},
		{cacheControl: "no-cache, max-age=7200", want: minClientDocumentTTL},
		{cacheControl: "max-age=86400, no-store", want: minClientDocumentTTL},
		{cacheControl: "max-age=31536000, immutable", want: MaxClientDocumentTTL},
		{cacheControl: "max-age=soon", want: clientDocumentTTL},
		{cacheControl: "MAX-AGE=7200", want: 2 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.cacheControl, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, clientDocumentFreshness(http.Header{"Cache-Control": {tt.cacheControl}}))
		})
	}
}

// What a host answers decides whether the client is refused or asked to try
// again. Neither is remembered: the next request fetches again.
func TestClientDocuments_GetRefusesWhatIsNoDocument(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		answer func(w http.ResponseWriter, r *http.Request, clientID string)
		// path replaces the document's path when set.
		path    string
		wantErr error
		// wantRequests is how often the host was asked; one when unset.
		wantRequests int32
	}{
		{name: "not found", answer: func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusNotFound) }, wantErr: domain.ErrClientDocumentInvalid("")},
		{
			// The document is at the client_id or nowhere: a redirect could
			// lead to an address the server must not fetch from.
			name: "a redirect",
			answer: func(w http.ResponseWriter, r *http.Request, _ string) {
				http.Redirect(w, r, "https://other.example.com/metadata", http.StatusFound)
			},
			wantErr: domain.ErrClientDocumentInvalid(""),
		},
		{
			name: "a page",
			answer: func(w http.ResponseWriter, _ *http.Request, _ string) {
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, `<html>`)
			},
			wantErr: domain.ErrClientDocumentInvalid(""),
		},
		{
			name: "no content type",
			answer: func(w http.ResponseWriter, _ *http.Request, clientID string) {
				w.Header()["Content-Type"] = nil
				fmt.Fprintf(w, `{"client_id": %q, "redirect_uris": ["http://127.0.0.1/callback"]}`, clientID)
			},
			wantErr: domain.ErrClientDocumentInvalid(""),
		},
		{
			name: "more than a document",
			answer: func(w http.ResponseWriter, _ *http.Request, clientID string) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"client_id": %q, "redirect_uris": ["http://127.0.0.1/callback"], "padding": %q}`, clientID, strings.Repeat("x", domain.MaxClientDocumentBytes))
			},
			wantErr: domain.ErrClientDocumentInvalid(""),
		},
		{
			name: "another client's document",
			answer: func(w http.ResponseWriter, _ *http.Request, _ string) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"client_id": "https://claude.ai/oauth/claude-code-client-metadata", "redirect_uris": ["http://127.0.0.1/callback"]}`)
			},
			wantErr: domain.ErrClientDocumentInvalid(""),
		},
		{name: "a server error", answer: func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusBadGateway) }, wantErr: domain.ErrClientDocumentUnavailable("")},
		{name: "too many requests", answer: func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusTooManyRequests) }, wantErr: domain.ErrClientDocumentUnavailable("")},
		{
			// Never fetched: the URL is none a server and a fetcher read
			// alike.
			name: "a client_id with a dot segment", path: "/oauth/../client-metadata.json",
			wantErr: domain.ErrClientDocumentInvalid(""), wantRequests: -1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			host := newDocumentHost(t)
			if tt.answer != nil {
				host.answer = tt.answer
			}
			now := time.Now()
			documents := host.documents(&now)
			clientID := host.clientID()
			if tt.path != "" {
				clientID = host.URL + tt.path
			}

			_, err := documents.Get(t.Context(), clientID)
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantRequests == -1 {
				assert.Zero(t, host.requests.Load(), "nothing is fetched")
				return
			}
			assert.EqualValues(t, 1, host.requests.Load())

			// The client fixed its document: it is served at once.
			host.answer = serveDocument("")
			_, err = documents.Get(t.Context(), clientID)
			require.NoError(t, err, "a failed fetch is not remembered")
		})
	}
}

// A host that does not answer in time is a fault that may pass, and the
// caller's own deadline bounds the wait.
// A fault of the network on the way to a host says nothing about the
// document, so a client is told to try again and not that it is refused.
// What the URL itself causes stays a refusal.
func TestFetchFailure(t *testing.T) {
	t.Parallel()
	unavailable, invalid := domain.ErrClientDocumentUnavailable(""), domain.ErrClientDocumentInvalid("")
	for name, tt := range map[string]struct {
		err  error
		want error
	}{
		"a refused connection":                      {&url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Err: errors.New("connection refused")}}, unavailable},
		"a reset connection":                        {&url.Error{Op: "Get", Err: &net.OpError{Op: "read", Err: errors.New("connection reset by peer")}}, unavailable},
		"a connection closed":                       {&url.Error{Op: "Get", Err: io.EOF}, unavailable},
		"a name server that fails":                  {&url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Err: &net.DNSError{Err: "server misbehaving", IsTemporary: true}}}, unavailable},
		"a deadline":                                {context.DeadlineExceeded, unavailable},
		"a name that is not there":                  {&url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", IsNotFound: true}}}, invalid},
		"an address the server does not fetch from": {&url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Err: httputil.NewAddressDeniedError("127.0.0.0/8")}}, invalid},
		"a certificate that does not verify":        {&url.Error{Op: "Get", Err: x509.UnknownAuthorityError{}}, invalid},
		"a redirect":                                {&url.Error{Op: "Get", Err: http.ErrUseLastResponse}, invalid},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.ErrorIs(t, fetchFailure(tt.err), tt.want)
		})
	}
}

func TestClientDocuments_GetGivesUpOnASlowHost(t *testing.T) {
	t.Parallel()
	host := newDocumentHost(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	host.answer = func(_ http.ResponseWriter, r *http.Request, _ string) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}
	now := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	_, err := host.documents(&now).Get(ctx, host.clientID())
	assert.ErrorIs(t, err, domain.ErrClientDocumentUnavailable(""))
}

// A document that is no longer fresh still describes its client while its
// host is down. Once the host says the document is gone, it is.
func TestClientDocuments_GetFallsBackOnWhatItReadBefore(t *testing.T) {
	t.Parallel()
	host := newDocumentHost(t)
	now := time.Now()
	documents := host.documents(&now)
	first, err := documents.Get(t.Context(), host.clientID())
	require.NoError(t, err)

	now = now.Add(clientDocumentTTL + time.Second)
	host.answer = func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusServiceUnavailable) }
	stale, err := documents.Get(t.Context(), host.clientID())
	require.NoError(t, err)
	assert.Equal(t, first, stale)

	host.answer = func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusNotFound) }
	_, err = documents.Get(t.Context(), host.clientID())
	assert.ErrorIs(t, err, domain.ErrClientDocumentInvalid(""), "a document its host withdrew describes no client")
	assert.ErrorIs(t, err, ErrClientDocumentGone)

	// Withdrawn stays withdrawn: an outage after that does not bring the
	// document back.
	host.answer = func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusServiceUnavailable) }
	_, err = documents.Get(t.Context(), host.clientID())
	assert.ErrorIs(t, err, domain.ErrClientDocumentUnavailable(""), "the host is down, and the server holds no document of it any more")

	// It is no remembered refusal either: a document served again is read.
	host.answer = serveDocument("")
	again, err := documents.Get(t.Context(), host.clientID())
	require.NoError(t, err)
	assert.Equal(t, first, again)
}

// Only a host that says the document is not there says it is gone. Any other
// answer may be the host's fault and pass, and ends nothing a client holds.
func TestClientDocuments_SaysWhichDocumentIsGone(t *testing.T) {
	t.Parallel()
	for status, gone := range map[int]bool{
		http.StatusNotFound:            true,
		http.StatusGone:                true,
		http.StatusUnauthorized:        false,
		http.StatusForbidden:           false,
		http.StatusTooManyRequests:     false,
		http.StatusInternalServerError: false,
		http.StatusServiceUnavailable:  false,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			host := newDocumentHost(t)
			host.answer = func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(status) }
			now := time.Now()
			_, err := host.documents(&now).Get(t.Context(), host.clientID())
			require.Error(t, err)
			assert.Equal(t, gone, errors.Is(err, ErrClientDocumentGone))
		})
	}
}

// A redirect, and a body announced as larger than a document may be, are
// answers of the host, which the hardened client refuses as errors. They
// withdraw a document as a 404 does: nothing the server read before
// outlasts them.
func TestClientDocuments_AnAnswerTheClientRefusesIsStillAnAnswer(t *testing.T) {
	t.Parallel()
	for name, refusal := range map[string]error{
		"a redirect":               httputil.ErrTooManyRedirects,
		"a redirect to http":       httputil.ErrHTTPSDowngrade,
		"a body that is too large": httputil.ErrResponseTooLarge,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			host := newDocumentHost(t)
			now := time.Now()
			documents := host.documents(&now)
			_, err := documents.Get(t.Context(), host.clientID())
			require.NoError(t, err)

			now = now.Add(clientDocumentTTL + time.Second)
			documents.client = &http.Client{Transport: refusingTransport{err: refusal}}
			_, err = documents.Get(t.Context(), host.clientID())
			require.ErrorIs(t, err, domain.ErrClientDocumentInvalid(""))
		})
	}
}

// refusingTransport stands in for the hardened client refusing an answer
// with err.
type refusingTransport struct{ err error }

func (r refusingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, r.err }

// A host that cannot be reached at all says nothing about its document: a
// client whose document the server has read keeps its grants through an
// outage of its vendor's host. A client the server never read is not
// served, and is told to try again: the outage is not its refusal.
func TestClientDocuments_GetKeepsADocumentThroughAnOutage(t *testing.T) {
	t.Parallel()
	host := newDocumentHost(t)
	now := time.Now()
	documents := host.documents(&now)
	clientID := host.clientID()
	first, err := documents.Get(t.Context(), clientID)
	require.NoError(t, err)

	host.Close()
	now = now.Add(clientDocumentTTL + time.Second)
	kept, err := documents.Get(t.Context(), clientID)
	require.NoError(t, err, "nothing answers at the host's address any more")
	assert.Equal(t, first, kept)

	_, err = documents.Get(t.Context(), strings.Replace(clientID, "client-metadata", "another-client", 1))
	assert.ErrorIs(t, err, domain.ErrClientDocumentUnavailable(""))
}

// Anyone can name a URL to fetch, so the fetches in flight are bounded: one
// more waits for a slot, and gives up with its caller.
func TestClientDocuments_GetBoundsTheFetchesInFlight(t *testing.T) {
	t.Parallel()
	host := newDocumentHost(t)
	now := time.Now()
	documents := host.documents(&now)
	for range cap(documents.slots) {
		documents.slots <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, err := documents.Get(ctx, host.clientID())
	assert.ErrorIs(t, err, domain.ErrClientDocumentUnavailable(""))
	assert.Zero(t, host.requests.Load())
}
