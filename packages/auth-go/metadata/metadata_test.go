package metadata_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"encoding/json"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/testkit"
)


func TestReadsTheDocumentOnce(t *testing.T) {
	t.Parallel()
	calls := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		calls++
		fmt.Fprintf(w, `{"issuer":%q,"token_endpoint":%q}`, server.URL, server.URL+"/token")
	}))
	defer server.Close()
	d := metadata.NewDiscovery(server.Client(), port.NewMemoryCache(time.Now, 0), time.Now)
	for range 2 {
		m, err := d.Discover(t.Context(), identifier.ZitadelIssuer(server.URL))
		if err != nil || m.Issuer != identifier.ZitadelIssuer(server.URL) {
			t.Fatal(m, err)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestFallsBackToTheRFC8414Address(t *testing.T) {
	t.Parallel()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/oauth-authorization-server" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"issuer":%q,"token_endpoint":%q}`, server.URL, server.URL+"/token")
	}))
	defer server.Close()
	d := metadata.NewDiscovery(server.Client(), port.NewMemoryCache(time.Now, 0), time.Now)
	if _, err := d.Discover(t.Context(), identifier.ZitadelIssuer(server.URL)); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesTheDocument(t *testing.T) {
	t.Parallel()
	issuer := identifier.ZitadelIssuer("https://id.example.com")
	for body, want := range map[string]error{
		`{"issuer":"https://id.example.com/"}`:                                       failure.CodeConfigInvalid,
		`{"issuer":"https://id.example.org"}`:                                        failure.CodeIssuerMismatch,
		`{"issuer":"https://id.example.com","token_endpoint":"http://evil.example"}`: failure.CodeServerRefused,
		`nope`: failure.CodeServerRefused,
	} {
		if _, err := metadata.Parse([]byte(body), issuer); !errors.Is(err, want) {
			t.Error(body, err)
		}
	}
}

func TestDocumentRoundTrip(t *testing.T) {
	t.Parallel()
	in := `{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","dpop_signing_alg_values_supported":["ES256"]}`
	m, err := metadata.Parse([]byte(in), "https://id.example.com")
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.Document()
	if err != nil || string(out) != in {
		t.Fatal(string(out), err)
	}
}

func TestMetadataVectors(t *testing.T) {
	t.Parallel()
	type metadataCase struct {
		Name     string
		Issuer   identifier.ZitadelIssuer
		Document json.RawMessage
		Error    failure.ZitadelErrorCode
	}
	for _, c := range []metadataCase{
		{
			Name:     "v4",
			Issuer:   "https://zitadel.example.com",
			Document: json.RawMessage(`{"issuer":"https://zitadel.example.com","authorization_endpoint":"https://zitadel.example.com/oauth/v2/authorize","token_endpoint":"https://zitadel.example.com/oauth/v2/token","jwks_uri":"https://zitadel.example.com/oauth/v2/keys","introspection_endpoint":"https://zitadel.example.com/oauth/v2/introspect","end_session_endpoint":"https://zitadel.example.com/oidc/v1/end_session"}`),
		},
		{
			Name:     "v5",
			Issuer:   "https://zitadel.example.com/project",
			Document: json.RawMessage(`{"issuer":"https://zitadel.example.com/project","authorization_endpoint":"https://zitadel.example.com/project/oauth/v2/authorize","token_endpoint":"https://zitadel.example.com/project/oauth/v2/token","jwks_uri":"https://zitadel.example.com/project/oauth/v2/keys","authorization_response_iss_parameter_supported":true,"client_id_metadata_document_supported":true,"code_challenge_methods_supported":["S256"]}`),
		},
		{
			Name:     "loopback",
			Issuer:   "http://localhost:8080",
			Document: json.RawMessage(`{"issuer":"http://localhost:8080","authorization_endpoint":"http://localhost:8080/oauth/v2/authorize","token_endpoint":"http://localhost:8080/oauth/v2/token","jwks_uri":"http://localhost:8080/oauth/v2/keys"}`),
		},
		{
			Name:     "other issuer",
			Issuer:   "https://zitadel.example.com",
			Document: json.RawMessage(`{"issuer":"https://zitadel.example.com/","authorization_endpoint":"https://zitadel.example.com//oauth/v2/authorize","token_endpoint":"https://zitadel.example.com//oauth/v2/token","jwks_uri":"https://zitadel.example.com//oauth/v2/keys"}`),
			Error:    "config_invalid",
		},
		{
			Name:     "plain endpoint",
			Issuer:   "https://zitadel.example.com",
			Document: json.RawMessage(`{"issuer":"https://zitadel.example.com","authorization_endpoint":"https://zitadel.example.com/oauth/v2/authorize","token_endpoint":"http://zitadel.example.com/token","jwks_uri":"https://zitadel.example.com/oauth/v2/keys"}`),
			Error:    "server_refused",
		},
		{
			Name:     "not an object",
			Issuer:   "https://zitadel.example.com",
			Document: json.RawMessage(`[1]`),
			Error:    "server_refused",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			_, err := metadata.Parse(c.Document, c.Issuer)
			if c.Error == "" && err != nil || c.Error != "" && !errors.Is(err, c.Error) {
				t.Error(c.Name, err)
			}
		})
	}
}

func TestAServerThatIsDownIsNotARefusal(t *testing.T) {
	t.Parallel()
	for _, down := range []string{"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == down {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()
		d := metadata.NewDiscovery(server.Client(), port.NewMemoryCache(time.Now, 0), time.Now)
		if _, err := d.Discover(t.Context(), identifier.ZitadelIssuer(server.URL)); !errors.Is(err, failure.CodeServerUnavailable) {
			t.Fatal(down, err)
		}
	}
}

type oldCopy struct {
	discovery *metadata.ZitadelDiscovery
	issuer    identifier.ZitadelIssuer
	clock     *testkit.ZitadelFixedClock
	status    atomic.Int32
	body      atomic.Pointer[string]
	requests  atomic.Int32
	hold      atomic.Pointer[chan struct{}]
}

func newOldCopy(t *testing.T) *oldCopy {
	t.Helper()
	o := &oldCopy{clock: testkit.NewFixedClock(time.Unix(1000, 0))}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		o.requests.Add(1)
		if hold := o.hold.Load(); hold != nil {
			<-*hold
		}
		w.WriteHeader(int(o.status.Load()))
		_, _ = w.Write([]byte(*o.body.Load()))
	}))
	t.Cleanup(server.Close)
	o.issuer = identifier.ZitadelIssuer(server.URL)
	o.good()
	o.discovery = metadata.NewDiscovery(server.Client(), port.NewMemoryCache(o.clock.Now, 0), o.clock.Now)
	return o
}

func (o *oldCopy) answer(status int32, body string) {
	o.status.Store(status)
	o.body.Store(&body)
}

func (o *oldCopy) good() {
	o.answer(http.StatusOK, fmt.Sprintf(`{"issuer":%q,"token_endpoint":%q}`, o.issuer, o.issuer+"/token"))
}

func expiredCopy(t *testing.T) *oldCopy {
	t.Helper()
	o := newOldCopy(t)
	if _, err := o.discovery.Discover(t.Context(), o.issuer); err != nil {
		t.Fatal(err)
	}
	o.clock.Advance(time.Hour + time.Second)
	return o
}

func TestIsUsedOnAndTheServerIsAskedAgainAfter30Seconds(t *testing.T) {
	t.Parallel()
	for _, status := range []int32{http.StatusServiceUnavailable, http.StatusTooManyRequests} {
		o := expiredCopy(t)
		o.answer(status, "")
		for _, wait := range []time.Duration{0, 29 * time.Second} {
			o.clock.Advance(wait)
			if _, err := o.discovery.Discover(t.Context(), o.issuer); err != nil {
				t.Fatal(status, err)
			}
		}
		if n := o.requests.Load(); n != 2 {
			t.Fatal(status, n)
		}
		o.clock.Advance(time.Second)
		o.good()
		if _, err := o.discovery.Discover(t.Context(), o.issuer); err != nil || o.requests.Load() != 3 {
			t.Fatal(status, err, o.requests.Load())
		}
	}
}

func TestIsNotWaitedForWhileAnotherCallerRefreshes(t *testing.T) {
	t.Parallel()
	o := expiredCopy(t)
	release := make(chan struct{})
	o.hold.Store(&release)
	first := make(chan error, 1)
	go func() {
		_, err := o.discovery.Discover(t.Context(), o.issuer)
		first <- err
	}()
	for o.requests.Load() < 2 {
		runtime.Gosched()
	}
	_, err := o.discovery.Discover(t.Context(), o.issuer)
	close(release)
	if err != nil || <-first != nil || o.requests.Load() != 2 {
		t.Fatal(err, o.requests.Load())
	}
}

func TestIsDroppedOn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status int32
		body   string
		want   error
	}{
		"another issuer": {http.StatusOK, `{"issuer":"x"}`, failure.CodeIssuerMismatch},
		"empty document": {http.StatusOK, `{}`, failure.CodeIssuerMismatch},
		"no JSON":        {http.StatusOK, `<html>`, failure.CodeServerRefused},
		"status 404":     {http.StatusNotFound, "", failure.CodeServerRefused},
	} {
		o := expiredCopy(t)
		o.answer(c.status, c.body)
		if _, err := o.discovery.Discover(t.Context(), o.issuer); !errors.Is(err, c.want) {
			t.Error(name, err)
		}
		o.answer(http.StatusServiceUnavailable, "")
		if _, err := o.discovery.Discover(t.Context(), o.issuer); !errors.Is(err, failure.CodeServerUnavailable) {
			t.Error(name, err)
		}
	}
}


func TestIsNotUsedAfter24Hours(t *testing.T) {
	t.Parallel()
	late := expiredCopy(t)
	late.clock.Advance(23 * time.Hour)
	late.answer(http.StatusServiceUnavailable, "")
	if _, err := late.discovery.Discover(t.Context(), late.issuer); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Error(err)
	}
}

func TestIsAbsentAtTheFirstLoadSoTheFailureIsAnError(t *testing.T) {
	t.Parallel()
	o := newOldCopy(t)
	o.answer(http.StatusServiceUnavailable, "")
	if _, err := o.discovery.Discover(t.Context(), o.issuer); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Error(err)
	}
}

type failingCache struct{}

func (failingCache) Get(context.Context, string) ([]byte, bool, error) {
	return nil, false, errors.New("down")
}

func (failingCache) Put(context.Context, string, []byte, time.Duration) error {
	return errors.New("down")
}

func (failingCache) AddIfAbsent(context.Context, string, time.Duration) (bool, error) {
	return false, errors.New("down")
}

func (failingCache) AddWithinLimit(context.Context, string, time.Duration, port.ZitadelQuota) (port.ZitadelAddOutcome, error) {
	var none port.ZitadelAddOutcome
	return none, errors.New("down")
}

func TestCountsAsEmptyAndTakesNothing(t *testing.T) {
	t.Parallel()
	o := newOldCopy(t)
	d := metadata.NewDiscovery(http.DefaultClient, failingCache{}, o.clock.Now)
	for range 2 {
		if _, err := d.Discover(t.Context(), o.issuer); err != nil {
			t.Fatal(err)
		}
	}
	if n := o.requests.Load(); n != 2 {
		t.Fatal(n)
	}
}

func TestIsReadAgainFromTheServer(t *testing.T) {
	t.Parallel()
	for _, entry := range []string{"not JSON", `{"until":9999999999,"document":{"issuer":"x"}}`} {
		o := newOldCopy(t)
		cache := port.NewMemoryCache(o.clock.Now, 0)
		if err := cache.Put(t.Context(), "zitadel:metadata:"+string(o.issuer), []byte(entry), time.Minute); err != nil {
			t.Fatal(err)
		}
		d := metadata.NewDiscovery(http.DefaultClient, cache, o.clock.Now)
		if _, err := d.Discover(t.Context(), o.issuer); err != nil || o.requests.Load() != 1 {
			t.Fatal(entry, err)
		}
	}
}

func TestReportsATrailingSlashInTheConfiguredIssuerAsAConfigurationError(t *testing.T) {
	t.Parallel()
	_, err := metadata.Parse([]byte(`{"issuer":"https://id.example.com"}`), identifier.ZitadelIssuer("https://id.example.com/"))
	if !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestMapsANetworkFailure(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.NotFoundHandler())
	address := identifier.ZitadelIssuer(server.URL)
	server.Close()
	d := metadata.NewDiscovery(http.DefaultClient, port.NewMemoryCache(time.Now, 0), time.Now)
	if _, err := d.Discover(t.Context(), address); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Fatal(err)
	}
}

func TestReadsItsCachedDocumentAsTheOneOfTheServer(t *testing.T) {
	t.Parallel()
	o := newOldCopy(t)
	cache := port.NewMemoryCache(o.clock.Now, 0)
	d := metadata.NewDiscovery(http.DefaultClient, cache, o.clock.Now)
	found, err := d.Discover(t.Context(), o.issuer)
	if err != nil {
		t.Fatal(err)
	}
	raw, ok, err := cache.Get(t.Context(), "zitadel:metadata:"+string(o.issuer))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	var entry struct {
		Document json.RawMessage `json:"document"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		t.Fatal(err)
	}
	cached, err := metadata.Parse(entry.Document, o.issuer)
	if err != nil {
		t.Fatal(err)
	}
	want, err := found.Document()
	if err != nil {
		t.Fatal(err)
	}
	got, err := cached.Document()
	if err != nil || string(got) != string(want) {
		t.Fatal(string(got), err)
	}
}

func TestMapsTheStatus(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]failure.ZitadelErrorCode{
		http.StatusInternalServerError: failure.CodeServerUnavailable,
		http.StatusNotFound:            failure.CodeServerRefused,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		}))
		t.Cleanup(server.Close)
		d := metadata.NewDiscovery(server.Client(), port.NewMemoryCache(time.Now, 0), time.Now)
		if _, err := d.Discover(t.Context(), identifier.ZitadelIssuer(server.URL)); !errors.Is(err, want) {
			t.Error(status, err)
		}
	}
}

func TestAllowsHTTPOnlyOnLoopback(t *testing.T) {
	t.Parallel()
	if _, err := metadata.Parse([]byte(`{"issuer":"http://localhost:1","token_endpoint":"http://localhost:1/token"}`), "http://localhost:1"); err != nil {
		t.Error(err)
	}
	if _, err := metadata.Parse([]byte(`{"issuer":"http://a.example","token_endpoint":"http://a.example/token"}`), "http://a.example"); !errors.Is(err, failure.CodeServerRefused) {
		t.Error(err)
	}
}

func TestTakesHTTPOn(t *testing.T) {
	t.Parallel()
	for host, accepted := range map[string]bool{
		"localhost":     true,
		"127.0.0.1":     true,
		"[::1]":         true,
		"127.0.0.2":     false,
		"app.localhost": false,
	} {
		doc := fmt.Sprintf(`{"issuer":"http://%[1]s","token_endpoint":"http://%[1]s/token"}`, host)
		if _, err := metadata.Parse([]byte(doc), identifier.ZitadelIssuer("http://"+host)); (err == nil) != accepted {
			t.Error(host, err)
		}
	}
}
