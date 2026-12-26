package mcpauth_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/mcpauth"
	"go.zitadel.com/auth/testkit"
)

func platform(t *testing.T, opts ...auth.ZitadelOption) (*mcpauth.ZitadelMCPClient, world) {
	t.Helper()
	w := serve(t)
	cfg := w.issuer.Config()
	cfg.RedirectURL = "http://localhost:9/callback"
	a, err := auth.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}
	client, err := mcpauth.NewClient(a)
	if err != nil {
		t.Fatal(err)
	}
	return client, w
}

var local = auth.WithAllowedPrivateHosts(netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128"))

// follow logs in at the fake issuer and returns the callback request.
func follow(t *testing.T, err error) *http.Request {
	t.Helper()
	failed, ok := errors.AsType[*auth.ZitadelAuthError](err)
	if !ok || failed.LoginURL == nil {
		t.Fatal(err)
	}
	stop := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := stop.Get(failed.LoginURL.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return httptest.NewRequest(http.MethodGet, res.Header.Get("Location"), nil)
}

func TestConnectLogsInAndCallsTheServer(t *testing.T) {
	t.Parallel()
	client, w := platform(t, local)
	_, err := client.Connect(t.Context(), w.api, "user-1")
	callback := follow(t, err)
	if _, err := client.Finish(callback, "user-2"); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Fatal("another owner", err)
	}
	// The attempt is used up, also for the right owner.
	if _, err := client.Finish(callback, "user-1"); err == nil {
		t.Fatal("twice")
	}
	_, err = client.Connect(t.Context(), w.api, "user-1")
	if _, err := client.Finish(follow(t, err), "user-1"); err != nil {
		t.Fatal(err)
	}
	httpClient, err := client.Connect(t.Context(), w.api, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "1"}, nil).
		Connect(ctx, &mcp.StreamableClientTransport{Endpoint: w.api, HTTPClient: httpClient}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "plain"})
	if err != nil || result.Content[0].(*mcp.TextContent).Text == "caller=anonymous" {
		t.Fatal(result, err)
	}
	if _, err := client.Connect(t.Context(), w.api, "user-3"); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal("the token of another owner", err)
	}
}

func TestConnectRefusesPrivateAndPlainAddresses(t *testing.T) {
	t.Parallel()
	client, w := platform(t)
	if _, err := client.Connect(t.Context(), w.api, "u"); !errors.Is(err, failure.CodeServerRefused) {
		t.Fatal("a loopback server", err)
	}
	for _, address := range []string{"http://mcp.example.com/x", "https://mcp.example.com/x#f", "ftp://x"} {
		if _, err := client.Connect(t.Context(), address, "u"); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(address, err)
		}
	}
	if _, err := client.Connect(t.Context(), "https://169.254.169.254/x", "u"); !errors.Is(err, failure.CodeServerRefused) {
		t.Error("metadata service", err)
	}
	if _, err := client.Connect(t.Context(), w.api, ""); err == nil {
		t.Error("no owner")
	}
}

func TestRenewalAndStepUps(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	cfg := issuer.Config()
	cfg.RedirectURL = "http://localhost:9/callback"
	var mu sync.Mutex
	status, challenge, rejected := 200, "", ""
	var address string
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		token := r.Header.Get("Authorization")
		switch {
		case strings.HasPrefix(r.URL.Path, "/.well-known/oauth-protected-resource"):
			_, _ = fmt.Fprintf(w, `{"resource":%q,"authorization_servers":[%q]}`, address, cfg.Issuer)
		case token == "":
			w.WriteHeader(401)
		case rejected == "once":
			rejected = token
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			w.WriteHeader(401)
		default:
			if status != 200 {
				w.Header().Set("WWW-Authenticate", challenge)
			}
			w.WriteHeader(status)
		}
	}))
	t.Cleanup(web.Close)
	address = web.URL + "/mcp"
	a, err := auth.New(cfg, local)
	if err != nil {
		t.Fatal(err)
	}
	client, err := mcpauth.NewClient(a)
	if err != nil {
		t.Fatal(err)
	}
	login := func(err error) {
		t.Helper()
		if _, err := client.Finish(follow(t, err), "u"); err != nil {
			t.Fatal(err)
		}
	}
	call := func() (int, error) {
		c, err := client.Connect(t.Context(), address, "u")
		if err != nil {
			return 0, err
		}
		res, err := c.Get(address)
		if err != nil {
			return 0, err
		}
		_ = res.Body.Close()
		return res.StatusCode, nil
	}
	set := func(s int, c, r string) {
		mu.Lock()
		defer mu.Unlock()
		status, challenge, rejected = s, c, r
	}
	_, err = client.Connect(t.Context(), address, "u")
	login(err)
	for range 3 {
		set(403, `Bearer error="insufficient_scope", scope="more"`, "")
		_, err := call()
		login(err)
		set(200, "", "")
		if code, err := call(); code != 200 {
			t.Fatal("after a step-up", code, err)
		}
	}
	set(200, "", "once")
	if code, err := call(); code != 200 || rejected == "once" {
		t.Fatal("renewed after invalid_token", code, err)
	}
	// A refused renewal starts a new login.
	issuer.EndLogins()
	set(200, "", "once")
	if _, err := call(); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal("after a refused renewal", err)
	}
}
