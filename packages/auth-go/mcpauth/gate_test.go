package mcpauth_test

import (
	"context"
	"encoding/json"
	"fmt"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/vectors"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/telemetry"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/mcpauth"
	"go.zitadel.com/auth/testkit"
)

type nothing struct{}

func tool(_ context.Context, req *mcp.CallToolRequest, _ nothing) (*mcp.CallToolResult, any, error) {
	p, ok := mcpauth.CallerFrom(req)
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
		"open":   mcpauth.Rule(mcpauth.ZitadelAccess{Public: true}),
		"plain":  nil,
		"admin":  mcpauth.Rule(mcpauth.ZitadelAccess{Roles: []string{"admin", "owner"}}),
		"scoped": mcpauth.Rule(mcpauth.ZitadelAccess{Scopes: []string{"todos:delete"}}),
		"strong": mcpauth.Rule(mcpauth.ZitadelAccess{Login: mcpauth.ZitadelLoginRule{MFA: true}}),
		"team":   mcpauth.Rule(mcpauth.ZitadelAccess{Team: mcpauth.ZitadelTeamRule{Argument: "team_id"}}),
		"broken": {mcpauth.AccessKey: map[string]any{"public": "yes"}},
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
	gate, err := mcpauth.Serve(a, func(*http.Request) *mcp.Server { return server },
		mcpauth.WithResourceURL(identifier.ZitadelResourceURL(web.URL+"/mcp")),
		mcpauth.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", gate)
	mux.Handle("/.well-known/", gate)
	return world{url: web.URL, api: web.URL + "/mcp", issuer: issuer}
}

func (w world) send(t *testing.T, token, body string) (*http.Response, string) {
	t.Helper()
	r, _ := http.NewRequest(http.MethodPost, w.api, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res, string(out)
}

func call(name, arguments string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":{` + arguments + `}}}`
}

func TestGate(t *testing.T) {
	t.Parallel()
	w := serve(t)
	ada := w.issuer.Token(testkit.NewFakeUser("ada", testkit.WithTeam("acme")), identifier.ZitadelResourceURL(w.api))
	boss := w.issuer.Token(testkit.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("owner"), testkit.WithMFA(), testkit.WithScope("todos:delete")), identifier.ZitadelResourceURL(w.api))
	for name, c := range map[string]struct {
		token, body string
		status      int
		says        string
	}{
		"list without a token":   {"", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, 200, "admin"},
		"public without a token": {"", call("open", ""), 200, "caller=anonymous"},
		"no token":               {"", call("plain", ""), 401, "resource_metadata"},
		"token":                  {ada, call("plain", ""), 200, "caller=ada"},
		"bad token":              {ada + "x", call("open", ""), 401, "invalid_token"},
		"no role":                {ada, call("admin", ""), 403, ""},
		"role":                   {boss, call("admin", ""), 200, "caller=boss"},
		"no scope":               {ada, call("scoped", ""), 403, "insufficient_scope"},
		"scope":                  {boss, call("scoped", ""), 200, "caller=boss"},
		"weak login":             {ada, call("strong", ""), 401, "insufficient_user_authentication"},
		"strong login":           {boss, call("strong", ""), 200, "caller=boss"},
		"own team":               {ada, call("team", `"team_id":"acme"`), 200, "caller=ada"},
		"other team":             {ada, call("team", `"team_id":"evil"`), 403, ""},
		"unknown tool":           {ada, call("nope", ""), 403, ""},
		"broken rule":            {ada, call("broken", ""), 500, ""},
		"repeated key":           {boss, `{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/call"}`, 400, ""},
		"too large":              {ada, `{"method":"` + strings.Repeat("a", 2<<20) + `"}`, 413, ""},
	} {
		res, body := w.send(t, c.token, c.body)
		if res.StatusCode != c.status || !strings.Contains(body+res.Header.Get("WWW-Authenticate"), c.says) {
			t.Error(name, res.StatusCode, res.Header.Get("WWW-Authenticate"), body)
		}
	}
}

func TestDiscoveryDocumentsAndHosts(t *testing.T) {
	t.Parallel()
	w := serve(t)
	for path, says := range map[string]string{
		"/.well-known/oauth-protected-resource/mcp": "authorization_servers",
		"/.well-known/oauth-authorization-server":   "token_endpoint",
	} {
		res, err := http.Get(w.url + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(string(body), says) {
			t.Error(path, res.StatusCode, string(body))
		}
	}
	r, _ := http.NewRequest(http.MethodPost, w.api, strings.NewReader(`{}`))
	r.Host = "evil.example.com"
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusMisdirectedRequest {
		t.Fatal(res.StatusCode)
	}
}

func TestConfiguration(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, _ := auth.New(issuer.Config())
	factory := func(*http.Request) *mcp.Server { return nil }
	for name, opts := range map[string][]mcpauth.ZitadelGateOption{
		"no address":  nil,
		"plain http":  {mcpauth.WithResourceURL("http://mcp.example.com/mcp")},
		"small limit": {mcpauth.WithResourceURL("https://mcp.example.com/mcp"), mcpauth.WithBodyLimit(1)},
	} {
		if _, err := mcpauth.Serve(a, factory, opts...); err == nil {
			t.Error(name)
		}
	}
}

func TestASessionKeepsTheRulesOfItsServer(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	build := func(rule mcp.Meta) *mcp.Server {
		s := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
		mcp.AddTool(s, &mcp.Tool{Name: "do", Meta: rule, InputSchema: map[string]any{"type": "object"}}, tool)
		return s
	}
	strict := build(mcpauth.Rule(mcpauth.ZitadelAccess{Roles: []string{"admin"}}))
	open := build(mcpauth.Rule(mcpauth.ZitadelAccess{Public: true}))
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	address := identifier.ZitadelResourceURL(web.URL + "/mcp")
	gate, err := mcpauth.Serve(a, func(r *http.Request) *mcp.Server {
		if r.Header.Get("X-Open") != "" {
			return open
		}
		return strict
	}, mcpauth.WithResourceURL(address))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", gate)
	token := issuer.Token(testkit.NewFakeUser("ada"), address)
	send := func(session, body string, open bool) *http.Response {
		r, _ := http.NewRequest(http.MethodPost, web.URL+"/mcp", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer "+token)
		if session != "" {
			r.Header.Set("Mcp-Session-Id", session)
			r.Header.Set("Mcp-Protocol-Version", "2025-06-18")
		}
		if open {
			r.Header.Set("X-Open", "1")
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res
	}
	opened := send("", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`, false)
	session := opened.Header.Get("Mcp-Session-Id")
	if session == "" {
		t.Fatal("no session", opened.StatusCode)
	}
	if res := send(session, call("do", ""), true); res.StatusCode != http.StatusForbidden {
		t.Fatal("the rules of another server applied", res.StatusCode)
	}
	if res := send("unknown", call("do", ""), true); res.StatusCode != http.StatusNotFound {
		t.Fatal(res.StatusCode)
	}
}

func TestSubscriptionsAndCallersWithoutAToken(t *testing.T) {
	t.Parallel()
	w := serve(t)
	ada := w.issuer.Token(testkit.NewFakeUser("ada"), identifier.ZitadelResourceURL(w.api))
	listen := `{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"notifications":{"resourceSubscriptions":["todo://secret"]}}}`
	if res, _ := w.send(t, ada, listen); res.StatusCode != http.StatusForbidden {
		t.Fatal(res.StatusCode)
	}
	for _, name := range []string{"nope", "broken", "admin"} {
		if res, _ := w.send(t, "", call(name, "")); res.StatusCode != http.StatusUnauthorized {
			t.Error(name, res.StatusCode)
		}
	}
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func TestAStatefulSessionWorksWithTheSDKClient(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "do", InputSchema: map[string]any{"type": "object"},
		Meta: mcpauth.Rule(mcpauth.ZitadelAccess{Scopes: []string{"todos:do"}})}, tool)
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	address := identifier.ZitadelResourceURL(web.URL + "/mcp")
	gate, err := mcpauth.Serve(a, func(*http.Request) *mcp.Server { return server }, mcpauth.WithResourceURL(address))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", gate)
	mux.Handle("/.well-known/", gate)
	token := issuer.Token(testkit.NewFakeUser("ada", testkit.WithScope("todos:do")), address)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "1"}, nil).Connect(ctx,
		&mcp.StreamableClientTransport{Endpoint: web.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer(token)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	if _, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "do"}); err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(web.URL + "/.well-known/oauth-protected-resource/mcp")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if !strings.Contains(string(body), "todos:do") {
		t.Fatal(string(body))
	}
}

func TestMCPVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		Rules              map[string]map[string]any
		Resources, Prompts map[string]map[string]any
		ResourceTemplates  map[string]map[string]any
		Callers            map[string]struct {
			Team          identifier.ZitadelTeamID
			Roles, Scopes []string
			MFA           bool
		}
		MalformedRules []any
		Cases          []struct {
			Name, Request, Contains, Caller string
			RequestBase64                   []byte
			Body                            json.RawMessage
			Status                          int
		}
	}
	vectors.Load(t, "mcp.json", &v)
	rules := map[string]mcp.Meta{}
	for name, rule := range v.Rules {
		var meta mcp.Meta
		if rule != nil {
			meta = mcp.Meta{mcpauth.AccessKey: rule}
		}
		rules[name] = meta
	}
	for i, rule := range v.MalformedRules {
		rules[fmt.Sprintf("malformed%d", i)] = mcp.Meta{mcpauth.AccessKey: rule}
	}
	w := serveRules(t, rules, func(server *mcp.Server) {
		for uri, rule := range v.Resources {
			server.AddResource(&mcp.Resource{Name: "r", URI: uri, Meta: mcp.Meta{mcpauth.AccessKey: rule}},
				func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
					return &mcp.ReadResourceResult{}, nil
				})
		}
		for uri, rule := range v.ResourceTemplates {
			server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "t", URITemplate: uri, Meta: mcp.Meta{mcpauth.AccessKey: rule}},
				func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
					return &mcp.ReadResourceResult{}, nil
				})
		}
		for name, rule := range v.Prompts {
			server.AddPrompt(&mcp.Prompt{Name: name, Meta: mcp.Meta{mcpauth.AccessKey: rule}},
				func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
					return &mcp.GetPromptResult{}, nil
				})
		}
	})
	tokens := map[string]string{"": ""}
	for name, c := range v.Callers {
		options := []testkit.ZitadelFakeUserOption{testkit.WithTeam(c.Team)}
		for _, role := range c.Roles {
			options = append(options, testkit.WithRole(identifier.ZitadelRole(role)))
		}
		for _, scope := range c.Scopes {
			options = append(options, testkit.WithScope(identifier.ZitadelScope(scope)))
		}
		if c.MFA {
			options = append(options, testkit.WithMFA())
		}
		tokens[name] = w.issuer.Token(testkit.NewFakeUser(identifier.ZitadelUserID(name), options...), identifier.ZitadelResourceURL(w.api))
	}
	for _, c := range v.Cases {
		body := c.Request
		if body == "" {
			body = string(c.Body)
		}
		if c.RequestBase64 != nil {
			body = string(c.RequestBase64)
		}
		res, out := w.send(t, tokens[c.Caller], body)
		if res.StatusCode != c.Status || !strings.Contains(out+res.Header.Get("WWW-Authenticate"), c.Contains) {
			t.Error(c.Name, res.StatusCode, res.Header.Get("WWW-Authenticate"), out)
		}
	}
	for i := range v.MalformedRules {
		if res, out := w.send(t, tokens["boss"], call(fmt.Sprintf("malformed%d", i), "")); res.StatusCode != http.StatusInternalServerError {
			t.Error(v.MalformedRules[i], res.StatusCode, out)
		}
	}
}

func TestTheRulesAreReadOnceAndAgainAfterAChange(t *testing.T) {
	t.Parallel()
	var reads atomic.Int32
	var server *mcp.Server
	w := serveRules(t, map[string]mcp.Meta{"plain": nil}, func(s *mcp.Server) {
		server = s
		s.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				if method == "tools/list" {
					reads.Add(1)
				}
				return next(ctx, method, req)
			}
		})
	})
	ada := w.issuer.Token(testkit.NewFakeUser("ada"), identifier.ZitadelResourceURL(w.api))
	for range 3 {
		if res, body := w.send(t, ada, call("plain", "")); res.StatusCode != http.StatusOK {
			t.Fatal(res.Status, body)
		}
	}
	if got := reads.Load(); got != 1 {
		t.Fatal("reads", got)
	}
	mcp.AddTool(server, &mcp.Tool{Name: "plain", InputSchema: map[string]any{"type": "object"},
		Meta: mcpauth.Rule(mcpauth.ZitadelAccess{Roles: []string{"admin"}})}, tool)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		res, _ := w.send(t, ada, call("plain", ""))
		if res.StatusCode == http.StatusForbidden {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the old rule stays", res.Status)
		}
	}
}

// recorded keeps the error codes of the spans of MCP calls.
type recorded struct {
	mu    sync.Mutex
	codes []failure.ZitadelErrorCode
}

func (r *recorded) options() []auth.ZitadelOption {
	return []auth.ZitadelOption{auth.WithDecorator(func(p auth.ZitadelParts) auth.ZitadelParts {
		p.Services.Observer = func(ctx context.Context, operation string) (context.Context, port.ZitadelOperationEnd) {
			return ctx, func(err error, _ ...telemetry.ZitadelAttribute) {
				if operation == telemetry.SpanMCPCall {
					r.mu.Lock()
					defer r.mu.Unlock()
					r.codes = append(r.codes, failure.CodeOf(err))
				}
			}
		}
		return p
	})}
}

func (r *recorded) last() failure.ZitadelErrorCode {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.codes) == 0 {
		return "nothing recorded"
	}
	return r.codes[len(r.codes)-1]
}

func TestASpanCarriesTheReasonOfARefusal(t *testing.T) {
	t.Parallel()
	var spans recorded
	w := serveWith(t, spans.options(), map[string]mcp.Meta{
		"strong": mcpauth.Rule(mcpauth.ZitadelAccess{Login: mcpauth.ZitadelLoginRule{MFA: true}}),
	})
	ada := w.issuer.Token(testkit.NewFakeUser("ada"), identifier.ZitadelResourceURL(w.api))
	for token, want := range map[string]failure.ZitadelErrorCode{
		ada:       failure.CodeAssuranceRequired,
		ada + "x": failure.CodeTokenInvalid,
		"":        failure.CodeLoginRequired,
	} {
		w.send(t, token, call("strong", ""))
		if got := spans.last(); got != want {
			t.Error(want, got)
		}
	}
}

func TestAnEntryOfANewKindIsFoundAfterTheFirstRead(t *testing.T) {
	t.Parallel()
	var server *mcp.Server
	w := serveRules(t, map[string]mcp.Meta{"plain": nil}, func(s *mcp.Server) { server = s })
	ada := w.issuer.Token(testkit.NewFakeUser("ada"), identifier.ZitadelResourceURL(w.api))
	if res, body := w.send(t, ada, call("plain", "")); res.StatusCode != http.StatusOK {
		t.Fatal(res.Status, body)
	}
	server.AddPrompt(&mcp.Prompt{Name: "late"}, func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{}, nil
	})
	res, body := w.send(t, ada, `{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"late"}}`)
	if res.StatusCode != http.StatusOK {
		t.Fatal(res.Status, body)
	}
}
