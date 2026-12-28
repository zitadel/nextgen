package client_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/client"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/testkit"
)

// The fixture of the MCP server that the client calls, as in the policy tests.
type nothing struct{}

func tool(_ context.Context, req *mcp.CallToolRequest, _ nothing) (*mcp.CallToolResult, any, error) {
	p, ok := policy.CallerFrom(req)
	who := "anonymous"
	if ok {
		who = string(p.ID())
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "caller=" + who}}}, nil, nil
}

type world struct {
	url    string
	api    string
	issuer *testkit.ZitadelFakeIssuer
}

func serve(t *testing.T) world {
	t.Helper()
	return serveRules(t, map[string]mcp.Meta{
		"open":   policy.Create(policy.ZitadelPolicy{Public: true}),
		"plain":  nil,
		"admin":  policy.Create(policy.ZitadelPolicy{Roles: []string{"admin", "owner"}}),
		"scoped": policy.Create(policy.ZitadelPolicy{Scopes: []string{"todos:delete"}}),
		"strong": policy.Create(policy.ZitadelPolicy{Login: policy.ZitadelLoginRule{MFA: true}}),
		"team":   policy.Create(policy.ZitadelPolicy{Team: policy.ZitadelTeamRule{Argument: "team_id"}}),
		"broken": {policy.AccessKey: map[string]any{"public": "yes"}},
	})
}

func serveRules(t *testing.T, rules map[string]mcp.Meta, extra ...func(*mcp.Server)) world {
	t.Helper()
	return serveWith(t, nil, rules, extra...)
}

func serveWith(t *testing.T, opts []auth.ZitadelOption, rules map[string]mcp.Meta, extra ...func(*mcp.Server)) world {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "todos", Version: "1"}, nil)
	for name, rule := range rules {
		mcp.AddTool(server, &mcp.Tool{Name: name, Meta: rule, InputSchema: map[string]any{"type": "object"}}, tool)
	}
	for _, add := range extra {
		add(server)
	}
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
		policy.WithResourceURL(identifier.ZitadelResourceURL(web.URL+"/mcp")),
		policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", endpoint)
	mux.Handle("/.well-known/", endpoint)
	return world{url: web.URL, api: web.URL + "/mcp", issuer: issuer}
}

func platform(t *testing.T, opts ...auth.ZitadelOption) (*client.ZitadelMCPClient, world) {
	t.Helper()
	w := serve(t)
	cfg := w.issuer.Config()
	cfg.RedirectURL = "http://localhost:9/callback"
	a, err := auth.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}
	client, err := client.NewClient(a, client.WithAppClientServers(w.url))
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

// recording notes what the client stores and which locks it takes.
type recording struct {
	*client.ZitadelMemoryTokenStore
	locks *port.ZitadelMemoryLocker

	mu     sync.Mutex
	values []string
	locked int
}

func (r *recording) Put(ctx context.Context, key string, value []byte, life time.Duration) error {
	r.mu.Lock()
	r.values = append(r.values, string(value))
	r.mu.Unlock()
	return r.ZitadelMemoryTokenStore.Put(ctx, key, value, life)
}

func (r *recording) WithLock(ctx context.Context, key string, lease time.Duration, job func(context.Context) error) error {
	r.mu.Lock()
	r.locked++
	r.mu.Unlock()
	return r.locks.WithLock(ctx, key, lease, job)
}

// A store of the caller needs secrets and gets nothing in the clear, a new
// login is saved under the lock, and a refused login is named.
func storedValues(t *testing.T) {
	t.Helper()
	w := serve(t)
	cfg := w.issuer.Config()
	cfg.RedirectURL = "http://localhost:9/callback"
	kept := &recording{ZitadelMemoryTokenStore: client.NewMemoryTokenStore(), locks: port.NewMemoryLocker()}
	a, err := auth.New(cfg, local, auth.WithLocker(kept))
	if err != nil {
		t.Fatal(err)
	}
	bare := cfg
	bare.Secrets = nil
	unkeyed, err := auth.New(bare, local)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.NewClient(unkeyed, client.WithStore(kept)); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("a store of the caller without secrets", err)
	}
	if _, err := client.NewClient(unkeyed, client.WithStore(client.NewMemoryTokenStore())); err != nil {
		t.Error("the memory store without secrets", err)
	}
	connector, err := client.NewClient(a, client.WithAppClientServers(w.url), client.WithStore(kept))
	if err != nil {
		t.Fatal(err)
	}
	_, err = connector.Connect(t.Context(), w.api, "u")
	callback := follow(t, err)
	query := callback.URL.Query()
	query.Del("code")
	query.Set("error", "access_denied")
	refused := httptest.NewRequest(http.MethodGet, "/callback?"+query.Encode(), nil)
	if _, err := connector.Finish(refused, "u"); !errors.Is(err, failure.CodeLoginRefused) {
		t.Fatal("a refused login", err)
	}
	_, err = connector.Connect(t.Context(), w.api, "u")
	connected, err := connector.Finish(follow(t, err), "u")
	if err != nil {
		t.Fatal(err)
	}
	if kept.locked == 0 {
		t.Error("the login was saved without the lock")
	}
	for _, value := range kept.values {
		if strings.Contains(value, w.api) {
			t.Error("stored in the clear")
		}
	}
	res, err := connected.Get(w.url + "/other")
	if err == nil {
		_ = res.Body.Close()
	}
	if !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("outside the server address", err)
	}
	none, err := client.NewClient(a, client.WithAppClientServers(w.url), client.WithAllowedIssuers())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := none.Connect(t.Context(), w.api, "u"); !errors.Is(err, failure.CodeIssuerNotAllowed) {
		t.Error("an empty list of issuers", err)
	}
}

func TestConnectLogsInAndCallsTheServer(t *testing.T) {
	t.Parallel()
	t.Run("what is stored and sent", storedValues)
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

// asked returns the scopes of the login address.
func asked(t *testing.T, err error) string {
	t.Helper()
	failed, ok := errors.AsType[*auth.ZitadelAuthError](err)
	if !ok || failed.LoginURL == nil {
		t.Fatal(err)
	}
	return failed.LoginURL.Query().Get("scope")
}

// A server picks the scopes that it asks for, so it must not pick those of
// ZITADEL.
func serverScopes(t *testing.T) {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	cfg := issuer.Config()
	cfg.RedirectURL = "http://localhost:9/callback"
	const projects = "urn:zitadel:iam:org:project:id:zitadel:aud"
	var address string
	var stepUp bool
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/.well-known/oauth-protected-resource"):
			_, _ = fmt.Fprintf(w, `{"resource":%q,"authorization_servers":[%q],"scopes_supported":["read","x %s","URN:Zitadel:iam:user","team:other","idp:evil"]}`,
				address, cfg.Issuer, projects)
		case stepUp && r.Header.Get("Authorization") != "":
			w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="more `+projects+`"`)
			w.WriteHeader(403)
		case r.Header.Get("Authorization") == "":
			w.WriteHeader(401)
		}
	}))
	t.Cleanup(web.Close)
	address = web.URL + "/mcp"
	a, err := auth.New(cfg, local)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		options       []client.ZitadelClientOption
		first, second string
	}{
		"by default": {nil, "read x", "more read x"},
		"the app's list": {[]client.ZitadelClientOption{client.WithServerScopes("read", projects)},
			"read " + projects, "read " + projects},
		"none":             {[]client.ZitadelClientOption{client.WithServerScopes()}, "", ""},
		"the app asks too": {[]client.ZitadelClientOption{client.WithLoginScopes(projects)}, "read " + projects + " x", "more read " + projects + " x"},
	} {
		client, err := client.NewClient(a, append(c.options, client.WithAppClientServers(web.URL))...)
		if err != nil {
			t.Fatal(err)
		}
		stepUp = false
		_, err = client.Connect(t.Context(), address, "u")
		if got := asked(t, err); got != c.first {
			t.Error(name, got)
		}
		if _, err := client.Finish(follow(t, err), "u"); err != nil {
			t.Fatal(name, err)
		}
		stepUp = true
		connected, err := client.Connect(t.Context(), address, "u")
		if err != nil {
			t.Fatal(name, err)
		}
		res, err := connected.Get(address)
		if err == nil {
			_ = res.Body.Close()
		}
		if got := asked(t, errors.Unwrap(err)); got != c.second {
			t.Error(name, "step-up", got)
		}
	}
}

func TestRenewalAndStepUps(t *testing.T) {
	t.Parallel()
	t.Run("a server cannot ask for reserved scopes", serverScopes)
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
	client, err := client.NewClient(a, client.WithAppClientServers(web.URL))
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
	// A new login that the user never finishes counts too.
	for range 2 {
		set(403, `Bearer error="insufficient_scope", scope="more"`, "")
		if _, err := call(); !errors.Is(err, failure.CodeLoginRequired) {
			t.Fatal("step-up", err)
		}
	}
	if _, err := call(); !errors.Is(err, failure.CodePermissionMissing) {
		t.Fatal("abandoned step-ups", err)
	}
	// A refused renewal starts a new login.
	issuer.EndLogins()
	set(200, "", "once")
	if _, err := call(); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal("after a refused renewal", err)
	}
}

func TestTheTokenStaysBelowTheServerAddress(t *testing.T) {
	t.Parallel()
	server, _ := url.Parse("https://mcp.example.com/mcp")
	for path, covered := range map[string]bool{
		"/mcp": true, "/mcp/x": true, "/mcpx": false, "/mcp/../other": false, "/mcp/%2e%2e/other": false,
		"/mcp/x%2F..%2F..%2Fother": false, "/mcp/x%5c..": false, "/mcp/./x": false,
	} {
		address, err := url.Parse("https://mcp.example.com" + path)
		if err != nil {
			t.Fatal(err)
		}
		if client.Covers(server, address) != covered {
			t.Error(path)
		}
	}
}

func TestOnlyPublicAddressesAreDialed(t *testing.T) {
	t.Parallel()
	for i, address := range []netip.Addr{
		netip.MustParseAddr("0.0.0.0"),
		netip.MustParseAddr("0.1.2.3"),
		netip.MustParseAddr("10.0.0.1"),
		netip.MustParseAddr("100.64.0.1"),
		netip.MustParseAddr("100.100.100.200"),
		netip.MustParseAddr("127.0.0.1"),
		netip.MustParseAddr("169.254.169.254"),
		netip.MustParseAddr("172.16.0.1"),
		netip.MustParseAddr("192.0.0.192"),
		netip.MustParseAddr("192.0.2.1"),
		netip.MustParseAddr("192.88.99.1"),
		netip.MustParseAddr("192.168.1.1"),
		netip.MustParseAddr("198.18.0.1"),
		netip.MustParseAddr("198.19.255.1"),
		netip.MustParseAddr("198.51.100.1"),
		netip.MustParseAddr("203.0.113.1"),
		netip.MustParseAddr("224.0.0.1"),
		netip.MustParseAddr("240.0.0.1"),
		netip.MustParseAddr("255.255.255.255"),
		netip.MustParseAddr("::"),
		netip.MustParseAddr("::1"),
		netip.MustParseAddr("::127.0.0.1"),
		netip.MustParseAddr("::ffff:127.0.0.1"),
		netip.MustParseAddr("64:ff9b::a9fe:a9fe"),
		netip.MustParseAddr("64:ff9b:1::a00:1"),
		netip.MustParseAddr("100::1"),
		netip.MustParseAddr("2001::1"),
		netip.MustParseAddr("2001:db8::1"),
		netip.MustParseAddr("2002:7f00:1::"),
		netip.MustParseAddr("3fff::1"),
		netip.MustParseAddr("fc00::1"),
		netip.MustParseAddr("fd00::1"),
		netip.MustParseAddr("fe80::1"),
		netip.MustParseAddr("fec0::1"),
		netip.MustParseAddr("ff02::1"),
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if client.Public(address.Unmap()) {
				t.Error("public", address)
			}
		})
	}
	for i, address := range []netip.Addr{
		netip.MustParseAddr("1.1.1.1"),
		netip.MustParseAddr("8.8.8.8"),
		netip.MustParseAddr("100.128.0.1"),
		netip.MustParseAddr("193.0.0.1"),
		netip.MustParseAddr("2001:4860:4860::8888"),
		netip.MustParseAddr("2606:4700:4700::1111"),
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if !client.Public(address) {
				t.Error("private", address)
			}
		})
	}
	dial := client.GuardedTransport(nil).DialContext
	for _, address := range []string{
		"127.0.0.1:9", "[::1]:9", "169.254.169.254:80", "10.0.0.1:80", "100.100.100.200:80", "0.0.0.0:9",
		"[::ffff:127.0.0.1]:9", "[64:ff9b::a9fe:a9fe]:80", "[64:ff9b:1::a00:1]:80", "[2002:7f00:1::]:80",
		"[::127.0.0.1]:80", "198.18.0.1:80", "198.19.255.1:80", "192.0.0.192:80", "240.0.0.1:80", "[2001::1]:80",
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		connection, err := dial(ctx, "tcp", address)
		cancel()
		if connection != nil {
			_ = connection.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "not public") {
			t.Error(address, err)
		}
	}
}

// discovery answers the discovery of any MCP server, and sends the requests to
// the login server on.
type discovery struct{ issuer string }

func (d discovery) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasPrefix(d.issuer, r.URL.Scheme+"://"+r.URL.Host) {
		return http.DefaultTransport.RoundTrip(r)
	}
	w := httptest.NewRecorder()
	if path, ok := strings.CutPrefix(r.URL.Path, "/.well-known/oauth-protected-resource"); ok {
		_, _ = fmt.Fprintf(w, `{"resource":%q,"authorization_servers":[%q]}`, r.URL.Scheme+"://"+r.URL.Host+path, d.issuer)
	} else {
		w.WriteHeader(http.StatusUnauthorized)
	}
	return w.Result(), nil
}

func TestAppClientServerVectors(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	cfg := issuer.Config()
	cfg.RedirectURL = "http://localhost:9/callback"
	a, err := auth.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		Listed []string
		Server string
		Used   bool
	}
	for i, c := range []row{
		{
			Listed: []string{
				"https://mcp.example.com",
			},
			Server: "https://mcp.example.com/mcp",
			Used:   true,
		},
		{
			Listed: []string{
				"https://mcp.example.com/",
			},
			Server: "https://mcp.example.com/mcp",
			Used:   true,
		},
		{
			Listed: []string{
				"https://mcp.example.com:443",
			},
			Server: "https://mcp.example.com/mcp",
			Used:   true,
		},
		{
			Listed: []string{
				"https://MCP.example.com",
			},
			Server: "https://mcp.example.com/mcp",
			Used:   true,
		},
		{
			Listed: []string{
				"http://localhost:3000",
			},
			Server: "http://localhost:3000/mcp",
			Used:   true,
		},
		{
			Listed: []string{},
			Server: "https://mcp.example.com/mcp",
			Used:   false,
		},
		{
			Listed: []string{
				"https://mcp.example.com",
			},
			Server: "https://other.example.com/mcp",
			Used:   false,
		},
		{
			Listed: []string{
				"https://example.com",
			},
			Server: "https://mcp.example.com/mcp",
			Used:   false,
		},
		{
			Listed: []string{
				"https://mcp.example.com",
			},
			Server: "https://mcp.example.com.other.test/mcp",
			Used:   false,
		},
		{
			Listed: []string{
				"https://mcp.example.com",
			},
			Server: "https://mcp.example.com:8443/mcp",
			Used:   false,
		},
		{
			Listed: []string{
				"https://localhost:3000",
			},
			Server: "http://localhost:3000/mcp",
			Used:   false,
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			connector, err := client.NewClient(a, client.WithAppClientServers(c.Listed...))
			if err != nil {
				t.Fatal(err)
			}
			client.SetTransport(connector, discovery{issuer: string(cfg.Issuer)})
			_, err = connector.Connect(t.Context(), c.Server, "u")
			failed, ok := errors.AsType[*auth.ZitadelAuthError](err)
			if !ok {
				t.Fatal(err)
			}
			if !c.Used {
				if failed.LoginURL != nil || !errors.Is(err, failure.CodeServerRefused) {
					t.Fatal(err)
				}
				return
			}
			if failed.LoginURL == nil || failed.LoginURL.Query().Get("client_id") != string(cfg.ClientID) {
				t.Fatal(err)
			}
		})
	}
	for _, entry := range []string{
		"",
		"mcp.example.com",
		"http://mcp.example.com",
		"ftp://mcp.example.com",
		"https://mcp.example.com/mcp",
		"https://mcp.example.com?a=1",
		"https://mcp.example.com#a",
		"https://user@mcp.example.com",
		"https://*.example.com",
	} {
		t.Run(entry, func(t *testing.T) {
			_, err := client.NewClient(a, client.WithAppClientServers(entry))
			failed, ok := errors.AsType[*auth.ZitadelAuthError](err)
			if !ok || !errors.Is(err, failure.CodeConfigInvalid) || failed.Field != "appClientServers" {
				t.Fatal(err)
			}
		})
	}
}
