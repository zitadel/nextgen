package policy_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/telemetry"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authzen"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/testkit"
)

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
	// stateful says that the server keeps sessions.
	stateful bool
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

func (w world) send(t *testing.T, token, body string) (*http.Response, string) {
	t.Helper()
	return w.do(t, http.MethodPost, token, body, nil)
}

func call(name, arguments string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":{` + arguments + `}}}`
}

func TestGate(t *testing.T) {
	t.Parallel()
	w := serve(t)
	ada := w.issuer.Token(testkit.NewFakeUser("ada", testkit.WithTeam("acme")), identifier.ZitadelResourceURL(w.api))
	boss := w.issuer.Token(testkit.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin"), testkit.WithRole("owner"), testkit.WithMFA(), testkit.WithScope("todos:delete")), identifier.ZitadelResourceURL(w.api))
	lead := w.issuer.Token(testkit.NewFakeUser("lead", testkit.WithTeam("acme"), testkit.WithRole("owner")), identifier.ZitadelResourceURL(w.api))
	for name, c := range map[string]struct {
		token, body string
		status      int
		says        string
	}{
		"list without a token":   {"", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, 200, "open"},
		"public without a token": {"", call("open", ""), 200, "caller=anonymous"},
		"no token":               {"", call("plain", ""), 401, "resource_metadata"},
		"token":                  {ada, call("plain", ""), 200, "caller=ada"},
		"bad token":              {ada + "x", call("open", ""), 401, "invalid_token"},
		"no role":                {ada, call("admin", ""), 403, ""},
		"role":                   {boss, call("admin", ""), 200, "caller=boss"},
		"one of two roles":       {lead, call("admin", ""), 403, ""},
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
		"service token":          {w.issuer.ServiceToken("s", identifier.ZitadelResourceURL(w.api)), call("plain", ""), 403, ""},
		"other audience":         {w.issuer.Token(testkit.NewFakeUser("ada"), identifier.ZitadelResourceURL("https://other.example/mcp")), call("plain", ""), 401, ""},
		"tools/run":              {ada, rpc("tools/run", `{"name":"plain"}`), 403, ""},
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
	res, err := testClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusMisdirectedRequest {
		t.Fatal(res.StatusCode)
	}
	// Only the default port can be left out, so another port is another host.
	r, _ = http.NewRequest(http.MethodPost, w.api, strings.NewReader(`{}`))
	r.Host = "127.0.0.1:1"
	other, err := testClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = other.Body.Close()
	if other.StatusCode != http.StatusMisdirectedRequest {
		t.Error("another port", other.StatusCode)
	}
}

func TestServesItsMetadataWithTheScopesOfTheRules(t *testing.T) {
	t.Parallel()
	w := serve(t)
	res, err := http.Get(w.url + "/.well-known/oauth-protected-resource/mcp")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var metadata struct {
		ScopesSupported []string `json:"scopes_supported"`
	}
	if err := json.NewDecoder(res.Body).Decode(&metadata); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(metadata.ScopesSupported, []string{"todos:delete"}) {
		t.Error(metadata.ScopesSupported)
	}
}

func TestServesItsAddressToTheHostWithItsStatus(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		address, host string
		status        int
	}{
		{"https://mcp.example.com/mcp", "mcp.example.com:443", http.StatusOK},
		{"https://mcp.example.com:443/mcp", "mcp.example.com", http.StatusOK},
		{"https://mcp.example.com/mcp", "mcp.example.com:80", http.StatusMisdirectedRequest},
		{"https://mcp.example.com/mcp", "mcp.example.com:8443", http.StatusMisdirectedRequest},
	} {
		t.Run(c.address+" "+c.host, func(t *testing.T) {
			t.Parallel()
			a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
			if err != nil {
				t.Fatal(err)
			}
			factory := func(*http.Request) *mcp.Server {
				return mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
			}
			endpoint, err := policy.Serve(a, factory,
				policy.WithResourceURL(identifier.ZitadelResourceURL(c.address)),
				policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodPost, "http://localhost/mcp", strings.NewReader(rpc("tools/list", `{}`)))
			r.Host = c.host
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept", "application/json, text/event-stream")
			rec := httptest.NewRecorder()
			endpoint.ServeHTTP(rec, r)
			if rec.Code != c.status {
				t.Error(rec.Code, rec.Body.String())
			}
		})
	}
}

func TestRefusesToStartWithAWrongField(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, _ := auth.New(issuer.Config())
	factory := func(*http.Request) *mcp.Server { return nil }
	for name, opts := range map[string][]policy.ZitadelPolicyOption{
		"no address":  nil,
		"plain http":  {policy.WithResourceURL("http://mcp.example.com/mcp")},
		"small limit": {policy.WithResourceURL("https://mcp.example.com/mcp"), policy.WithBodyLimit(1)},
		"origins":     {policy.WithResourceURL("https://mcp.example.com/mcp"), policy.WithConsentOrigins("not an origin")},
	} {
		if _, err := policy.Serve(a, factory, opts...); err == nil {
			t.Error(name)
		}
	}
}

func TestKeepsTheRulesWhenALaterRequestAsksForAnotherServer(t *testing.T) {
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
	strict := build(policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}}))
	open := build(policy.Create(policy.ZitadelPolicy{Public: true}))
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	address := identifier.ZitadelResourceURL(web.URL + "/mcp")
	endpoint, err := policy.Serve(a, func(r *http.Request) *mcp.Server {
		if r.Header.Get("X-Open") != "" {
			return open
		}
		return strict
	}, policy.WithResourceURL(address))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", endpoint)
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
		res, err := testClient.Do(r)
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

var testTransport = &http.Transport{}

var testClient = &http.Client{Transport: testTransport}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return testTransport.RoundTrip(r)
}

func TestAnswersACallThroughAStatefulTransport(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "do", InputSchema: map[string]any{"type": "object"},
		Meta: policy.Create(policy.ZitadelPolicy{Scopes: []string{"todos:do"}})}, tool)
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	address := identifier.ZitadelResourceURL(web.URL + "/mcp")
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server }, policy.WithResourceURL(address))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", endpoint)
	mux.Handle("/.well-known/", endpoint)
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
	v := struct {
		Rules              map[string]map[string]any
		Resources, Prompts map[string]map[string]any
		ResourceTemplates  map[string]map[string]any
		Callers            map[string]struct {
			Team          identifier.ZitadelTeamID
			Roles, Scopes []string
			MFA           bool
		}
		// MalformedRules sets up the server; the check records each one.
		MalformedRules []any
	}{
		Rules: map[string]map[string]any{
			"open": {
				"public": true,
			},
			"plain": nil,
			"admin": {
				"roles": []any{
					"admin",
					"owner",
				},
			},
			"scoped": {
				"scopes": []any{
					"todos:delete",
				},
			},
			"strong": {
				"login": map[string]any{
					"mfa": true,
				},
			},
			"team": {
				"team": map[string]any{
					"argument": "team_id",
				},
			},
			"broken": {
				"public": "yes",
			},
		},
		Callers: map[string]struct {
			Team          identifier.ZitadelTeamID
			Roles, Scopes []string
			MFA           bool
		}{
			"ada": {
				Team:   "acme",
				Roles:  []string{},
				Scopes: []string{},
				MFA:    false,
			},
			"boss": {
				Team: "acme",
				Roles: []string{
					"admin",
					"owner",
				},
				Scopes: []string{
					"todos:delete",
				},
				MFA: true,
			},
			"lead": {
				Team: "acme",
				Roles: []string{
					"owner",
				},
				Scopes: []string{},
				MFA:    false,
			},
		},
		MalformedRules: []any{
			map[string]any{
				"rols": []any{
					"a",
				},
			},
			map[string]any{
				"public": "false",
			},
			map[string]any{
				"roles": []any{
					"",
				},
			},
			map[string]any{
				"login": map[string]any{
					"maxAgeSeconds": 0,
				},
			},
			map[string]any{
				"callers": []any{},
			},
			map[string]any{
				"callers": []any{
					"robot",
				},
			},
			map[string]any{
				"public": true,
				"roles": []any{
					"a",
				},
			},
			"public",
			nil,
		},
		Resources: map[string]map[string]any{
			"doc://secret": {
				"roles": []any{
					"owner",
				},
			},
			"todo://secret": {
				"roles": []any{
					"owner",
				},
			},
		},
		Prompts: map[string]map[string]any{
			"audit": {
				"roles": []any{
					"owner",
				},
			},
		},
		ResourceTemplates: map[string]map[string]any{
			"doc://{+path}": {},
			"todo://item/{id}": {
				"roles": []any{
					"owner",
				},
			},
		},
	}
	rules := map[string]mcp.Meta{}
	for name, rule := range v.Rules {
		var meta mcp.Meta
		if rule != nil {
			meta = mcp.Meta{policy.AccessKey: rule}
		}
		rules[name] = meta
	}
	for i, rule := range v.MalformedRules {
		rules[fmt.Sprintf("malformed%d", i)] = mcp.Meta{policy.AccessKey: rule}
	}
	w := serveRules(t, rules, func(server *mcp.Server) {
		for uri, rule := range v.Resources {
			server.AddResource(&mcp.Resource{Name: "r", URI: uri, Meta: mcp.Meta{policy.AccessKey: rule}},
				func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
					return &mcp.ReadResourceResult{}, nil
				})
		}
		for uri, rule := range v.ResourceTemplates {
			server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "t", URITemplate: uri, Meta: mcp.Meta{policy.AccessKey: rule}},
				func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
					return &mcp.ReadResourceResult{}, nil
				})
		}
		for name, rule := range v.Prompts {
			server.AddPrompt(&mcp.Prompt{Name: name, Meta: mcp.Meta{policy.AccessKey: rule}},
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
	type mcpCase struct {
		Name, Request, Contains, Caller string
		RequestBase64                   []byte
		Body                            json.RawMessage
		Status                          int
	}
	for _, c := range []mcpCase{
		{
			Name:     "list without a token",
			Status:   200,
			Body:     json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`),
			Contains: "open",
		},
		{
			Name:   "public without a token",
			Status: 200,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"open","arguments":{}}}`),
		},
		{
			Name:     "no token",
			Status:   401,
			Body:     json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"plain","arguments":{}}}`),
			Contains: "resource_metadata",
		},
		{
			Name:   "unknown tool without a token",
			Status: 401,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope","arguments":{}}}`),
		},
		{
			Name:   "token",
			Caller: "ada",
			Status: 200,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"plain","arguments":{}}}`),
		},
		{
			Name:   "no role",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"admin","arguments":{}}}`),
		},
		{
			Name:   "role",
			Caller: "boss",
			Status: 200,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"admin","arguments":{}}}`),
		},
		{
			Name:   "one of two roles",
			Caller: "lead",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"admin","arguments":{}}}`),
		},
		{
			Name:     "no scope",
			Caller:   "ada",
			Status:   403,
			Body:     json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"scoped","arguments":{}}}`),
			Contains: "insufficient_scope",
		},
		{
			Name:   "scope",
			Caller: "boss",
			Status: 200,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"scoped","arguments":{}}}`),
		},
		{
			Name:     "weak login",
			Caller:   "ada",
			Status:   401,
			Body:     json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"strong","arguments":{}}}`),
			Contains: "insufficient_user_authentication",
		},
		{
			Name:   "strong login",
			Caller: "boss",
			Status: 200,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"strong","arguments":{}}}`),
		},
		{
			Name:   "own team",
			Caller: "ada",
			Status: 200,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"team","arguments":{"team_id":"acme"}}}`),
		},
		{
			Name:   "other team",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"team","arguments":{"team_id":"evil"}}}`),
		},
		{
			Name:   "unknown tool",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope","arguments":{}}}`),
		},
		{
			Name:   "unknown resource subscription",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"notifications":{"resourceSubscriptions":["todo://x"]}}}`),
		},
		{
			Name:   "unknown completion reference",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"completion/complete","params":{"ref":{"type":"ref/other"}}}`),
		},
		{
			Name:   "subscribe to unknown resource",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/subscribe","params":{"uri":"todo://x"}}`),
		},
		{
			Name:   "broken rule",
			Caller: "ada",
			Status: 500,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"broken","arguments":{}}}`),
		},
		{
			Name:    "repeated key",
			Caller:  "boss",
			Status:  400,
			Request: "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\",\"method\":\"tools/call\"}",
		},
		{
			Name:    "key in another case",
			Caller:  "boss",
			Status:  400,
			Request: "{\"jsonrpc\":\"2.0\",\"id\":1,\"Method\":\"tools/call\"}",
		},
		{
			Name:    "name in another case",
			Caller:  "boss",
			Status:  400,
			Request: "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"NAME\":\"admin\"}}",
		},
		{
			Name:    "batch",
			Caller:  "boss",
			Status:  400,
			Request: "[{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}]",
		},
		{
			Name:   "resources/subscribe on a protected resource",
			Caller: "ada",
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/subscribe","params":{"uri":"todo://secret"}}`),
			Status: 403,
		},
		{
			Name:   "resources/unsubscribe on a protected resource",
			Caller: "ada",
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/unsubscribe","params":{"uri":"todo://secret"}}`),
			Status: 403,
		},
		{
			Name:   "resources/read on a protected resource",
			Caller: "ada",
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"todo://secret"}}`),
			Status: 403,
		},
		{
			Name:   "completion on a protected prompt",
			Caller: "ada",
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"completion/complete","params":{"ref":{"type":"ref/prompt","name":"audit"},"argument":{"name":"a","value":""}}}`),
			Status: 403,
		},
		{
			Name:   "protected prompt",
			Caller: "ada",
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"audit"}}`),
			Status: 403,
		},
		{
			Name:   "protected prompt with the role",
			Caller: "boss",
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"audit"}}`),
			Status: 200,
		},
		{
			Name:          "invalid UTF-8",
			Caller:        "boss",
			RequestBase64: []byte("\x7b\x22\x6a\x73\x6f\x6e\x72\x70\x63\x22\x3a\x22\x32\x2e\x30\x22\x2c\x22\x69\x64\x22\x3a\x31\x2c\x22\x6d\x65\x74\x68\x6f\x64\x22\x3a\x22\x74\x6f\x6f\x6c\x73\x2f\x63\x61\x6c\x6c\x22\x2c\x22\x70\x61\x72\x61\x6d\x73\x22\x3a\x7b\x22\x6e\x61\x6d\x65\x22\x3a\x22\x61\x64\x6d\xff\x69\x6e\x22\x7d\x7d"),
			Status:        400,
		},
		{
			Name:   "completion on a protected resource template",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"completion/complete","params":{"ref":{"type":"ref/resource","uri":"todo://item/{id}"},"argument":{"name":"id","value":"1"}}}`),
		},
		{
			Name:   "read of a protected resource template",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"todo://item/7"}}`),
		},
		{
			Name:   "a template serves another address",
			Caller: "ada",
			Status: 200,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc://public"}}`),
		},
		{
			Name:   "the static resource with the role",
			Caller: "boss",
			Status: 200,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc://secret"}}`),
		},
		{
			Name:   "another spelling of a static resource: doc://secret/",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc://secret/"}}`),
		},
		{
			Name:   "another spelling of a static resource: doc://secret?x=1",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc://secret?x=1"}}`),
		},
		{
			Name:   "another spelling of a static resource: doc://./secret",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc://./secret"}}`),
		},
		{
			Name:   "another spelling of a static resource: doc://../secret",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc://../secret"}}`),
		},
		{
			Name:   "another spelling of a static resource: doc:///secret",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc:///secret"}}`),
		},
		{
			Name:   "another spelling of a static resource: doc:/secret",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc:/secret"}}`),
		},
		{
			Name:   "another spelling of a static resource: doc:secret",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc:secret"}}`),
		},
		{
			Name:   "another spelling of a static resource: doc://%2E/secret",
			Caller: "ada",
			Status: 403,
			Body:   json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"doc://%2E/secret"}}`),
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			token, known := tokens[c.Caller]
			if !known {
				t.Fatal("unknown caller", c.Caller)
			}
			body := c.Request
			if body == "" {
				body = string(c.Body)
			}
			if c.RequestBase64 != nil {
				body = string(c.RequestBase64)
			}
			res, out := w.send(t, token, body)
			if res.StatusCode != c.Status || !strings.Contains(out+res.Header.Get("WWW-Authenticate"), c.Contains) {
				t.Error(c.Name, res.StatusCode, res.Header.Get("WWW-Authenticate"), out)
			}
		})
	}
	for i, rule := range v.MalformedRules {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if res, out := w.send(t, tokens["boss"], call(fmt.Sprintf("malformed%d", i), "")); res.StatusCode != http.StatusInternalServerError {
				t.Error(rule, res.StatusCode, out)
			}
		})
	}
}

func TestTheRulesAreReadOnceAndAgainAfterAChange(t *testing.T) {
	t.Parallel()
	t.Run("unknown names do not read the lists each time", func(t *testing.T) {
		var lists atomic.Int32
		w := serveRules(t, map[string]mcp.Meta{"plain": nil}, func(s *mcp.Server) {
			s.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
				return func(ctx context.Context, method string, r mcp.Request) (mcp.Result, error) {
					if method == "tools/list" {
						lists.Add(1)
					}
					return next(ctx, method, r)
				}
			})
		})
		start := time.Now()
		for range 20 {
			w.send(t, "", call("nope", ""))
		}
		// One read at first, and one more for each interval.
		if got, most := lists.Load(), 2+int32(time.Since(start)/time.Second); got > most {
			t.Error("lists", got)
		}
	})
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
		Meta: policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}})}, tool)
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
		"strong": policy.Create(policy.ZitadelPolicy{Login: policy.ZitadelLoginRule{MFA: true}}),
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

type recording struct {
	mu   sync.Mutex
	deny map[string]bool
	seen []authzen.ZitadelEvaluation
}

func (p *recording) Evaluate(_ context.Context, questions []authzen.ZitadelEvaluation) ([]permission.ZitadelAnswer, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seen = append(p.seen, questions...)
	out := make([]permission.ZitadelAnswer, len(questions))
	for i, q := range questions {
		out[i].Allowed = !p.deny[q.Resource.Type+"/"+q.Resource.ID]
	}
	return out, nil
}

// guarded serves one server with tools, a resource, a template and a mapping.
// Without an engine the server has no mappings, which need one.
func guarded(t *testing.T, stateless bool, engine policy.ZitadelCoazEvaluator, opts ...policy.ZitadelPolicyOption) world {
	t.Helper()
	w, _ := guardedServer(t, stateless, engine, opts...)
	return w
}

// guardedServer is guarded that also gives the server.
func guardedServer(t *testing.T, stateless bool, engine policy.ZitadelCoazEvaluator, opts ...policy.ZitadelPolicyOption) (world, *mcp.Server) {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, &mcp.ServerOptions{
		SubscribeHandler:   func(context.Context, *mcp.SubscribeRequest) error { return nil },
		UnsubscribeHandler: func(context.Context, *mcp.UnsubscribeRequest) error { return nil },
	})
	for name, meta := range map[string]mcp.Meta{
		"open":   policy.Create(policy.ZitadelPolicy{Public: true}),
		"plain":  nil,
		"secret": policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}}),
		"both": joined(policy.Create(policy.ZitadelPolicy{Public: true}), policy.Create(policy.ZitadelPolicy{Coaz: []policy.ZitadelCoazEvaluation{{
			Action: "use", Resource: policy.ZitadelCoazResource{Type: "tool", ID: "both"},
		}}})),
		"onlist": policy.Create(policy.ZitadelPolicy{Coaz: []policy.ZitadelCoazEvaluation{{
			Action: "use", Resource: policy.ZitadelCoazResource{Type: "list", ID: "$params.arguments.listId"},
		}}}),
	} {
		if engine == nil && meta[policy.CoazKey] != nil {
			meta = maps.Clone(meta)
			delete(meta, policy.CoazKey)
		}
		mcp.AddTool(server, &mcp.Tool{Name: name, Meta: meta, InputSchema: map[string]any{
			"type": "object", "properties": map[string]any{"listId": map[string]any{"type": "string"}},
		}}, tool)
	}
	read := func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{Text: "content"}}}, nil
	}
	if engine != nil {
		server.AddResource(&mcp.Resource{Name: "s", URI: "file:///mapped", Meta: policy.Create(policy.ZitadelPolicy{Coaz: []policy.ZitadelCoazEvaluation{{
			Action: "read", Resource: policy.ZitadelCoazResource{Type: "doc", ID: "mapped"},
		}}})}, read)
	}
	server.AddResource(&mcp.Resource{Name: "a", URI: "file:///docs/admin", Meta: policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}})}, read)
	for _, address := range []string{"file:///docs/top secret", "file:///docs/caf\u00e9", "file:///docs/a%20b"} {
		server.AddResource(&mcp.Resource{Name: address, URI: address, Meta: policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}})}, read)
	}
	server.AddResource(&mcp.Resource{Name: "v", URI: "doc://secret", Meta: policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}})}, read)
	server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "d", URITemplate: "doc://{+path}"}, read)
	server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "t", URITemplate: "file:///docs/{+name}"}, read)
	server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "i", URITemplate: "file:///items/{name}"}, read)
	server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "n", URITemplate: "note://{id}"}, read)
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	all := append([]policy.ZitadelPolicyOption{
		policy.WithResourceURL(identifier.ZitadelResourceURL(web.URL + "/mcp")),
		policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: stateless, JSONResponse: true}),
	}, opts...)
	if engine != nil {
		all = append(all, policy.WithDecider(engine))
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server }, all...)
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", endpoint)
	mux.Handle("/.well-known/", endpoint)
	return world{url: web.URL, api: web.URL + "/mcp", issuer: issuer, stateful: !stateless}, server
}

func (w world) token(user string, opts ...testkit.ZitadelFakeUserOption) string {
	return w.issuer.Token(testkit.NewFakeUser(identifier.ZitadelUserID(user), opts...), identifier.ZitadelResourceURL(w.api))
}

// do sends one request with its own method and headers.
func (w world) do(t *testing.T, method, token, body string, header map[string]string) (*http.Response, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, method, w.api, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range header {
		r.Header.Set(name, value)
	}
	res, err := testClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res, string(out)
}

var initialize = rpc("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}`)

func rpc(method, params string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":` + params + `}`
}

func TestTheNamedEntryIsTheOneThatIsChecked(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, &recording{})
	for name, c := range map[string]struct {
		token, body string
		status      int
	}{
		"ref names a public tool": {"", rpc("tools/call", `{"name":"secret","ref":{"name":"open"}}`), 401},
		"ref names a free tool":   {w.token("low"), rpc("tools/call", `{"name":"secret","ref":{"name":"plain"}}`), 403},
		"argument in other case":  {w.token("low"), rpc("tools/call", `{"name":"onlist","arguments":{"ListId":"work"}}`), 400},
	} {
		if res, out := w.send(t, c.token, c.body); res.StatusCode != c.status {
			t.Error(name, res.StatusCode, out)
		}
	}
}

// batches counts the requests to the policy.
type batches struct {
	recording
	sizes []int
}

func (b *batches) Evaluate(ctx context.Context, q []authzen.ZitadelEvaluation) ([]permission.ZitadelAnswer, error) {
	b.sizes = append(b.sizes, len(q))
	return b.recording.Evaluate(ctx, q)
}

// Every message is a request of its own to the policy.
func oneRequestForEachMessage(t *testing.T) {
	t.Helper()
	engine := &batches{}
	w := guarded(t, true, engine)
	w.send(t, w.token("low"), rpc("subscriptions/listen", `{"notifications":{"resourceSubscriptions":["note://a","note://b"]}}`))
	if !slices.Equal(engine.sizes, []int{1, 1, 1}) {
		t.Error(engine.sizes)
	}
}

// An entry is under every rule that names it, and a refusal says what helps.
func everyRule(t *testing.T) {
	t.Helper()
	w := serveRules(t, map[string]mcp.Meta{
		"scoped": policy.Create(policy.ZitadelPolicy{Scopes: []string{"todos:delete"}}),
	}, func(server *mcp.Server) {
		read := func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{Text: "content"}}}, nil
		}
		server.AddResource(&mcp.Resource{Name: "one", URI: "doc://a/one", Meta: policy.Scopes("one")}, read)
		server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "wide", URITemplate: "doc://{+path}"}, read)
		server.AddResource(&mcp.Resource{Name: "hidden", URI: "doc://b/x"}, read)
		server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "admins", URITemplate: "doc://b/{name}",
			Meta: policy.Roles("admin")}, read)
		server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "narrow", URITemplate: "doc://a/{name}",
			Meta: policy.Scopes("narrow")}, read)
	})
	user := func(scopes ...testkit.ZitadelFakeUserOption) string {
		return w.issuer.Token(testkit.NewFakeUser("ada", scopes...), identifier.ZitadelResourceURL(w.api))
	}
	read := func(token, uri string) int {
		res, _ := w.send(t, token, rpc("resources/read", `{"uri":"`+uri+`"}`))
		return res.StatusCode
	}
	// Two templates and the resource itself all have to pass.
	for uri, scopes := range map[string][]testkit.ZitadelFakeUserOption{
		"doc://a/two": {testkit.WithScope("narrow")},
		"doc://a/one": {testkit.WithScope("one"), testkit.WithScope("narrow")},
	} {
		if got := read(user(), uri); got != http.StatusForbidden {
			t.Error("without the scopes", uri, got)
		}
		if got := read(user(scopes...), uri); got != http.StatusOK {
			t.Error("with the scopes", uri, got)
		}
	}
	if _, out := w.send(t, user(), rpc("resources/list", `{}`)); strings.Contains(out, "doc://b/x") {
		t.Error("a resource under the rule of a template", out)
	}
	res, _ := w.send(t, user(), call("scoped", ""))
	if got := res.Header.Get("WWW-Authenticate"); !strings.Contains(got, `scope="todos:delete"`) {
		t.Error("the scopes of the challenge", got)
	}
	if res, out := w.send(t, user(), rpc("things/do", `{"name":"scoped"}`)); res.StatusCode != http.StatusForbidden {
		t.Error("an unknown method that names an entry", res.StatusCode, out)
	}
	// A service has no login, so a login rule refuses it for good.
	strong := guardedEntries(t, map[string]mcp.Meta{
		"strong": policy.Create(policy.ZitadelPolicy{Login: policy.ZitadelLoginRule{MFA: true}}),
	}, policy.WithCallers(dialect.UserKind(), dialect.ServiceKind()))
	service := strong.issuer.ServiceToken("bot", identifier.ZitadelResourceURL(strong.api))
	if res, out := strong.send(t, service, call("strong", "")); res.StatusCode != http.StatusForbidden {
		t.Error("a service at a login rule", res.StatusCode, out)
	}
	if _, out := strong.send(t, service, rpc("tools/list", `{}`)); strings.Contains(out, `"strong"`) {
		t.Error("listed for a service", out)
	}
}

func TestARoleRuleNeedsAnActiveTeam(t *testing.T) {
	t.Parallel()
	t.Run("every rule of an entry", everyRule)
	t.Run("one request for each message", oneRequestForEachMessage)
}

func TestRefusesARoleRuleWhenTheCallerHasNoActiveTeam(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, nil)
	if res, out := w.send(t, w.token("low", testkit.WithRole("admin")), call("secret", "")); res.StatusCode != http.StatusForbidden {
		t.Error(res.StatusCode, out)
	}
}

func TestAppliesEveryRuleOfBothFormsOfAURI(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, nil)
	low := w.token("low")
	for _, uri := range []string{"file:///docs/a/b", "file:///docs/my%20file", "note://AbC123", "file:///items/a"} {
		if res, out := w.send(t, low, rpc("resources/read", `{"uri":"`+uri+`"}`)); !strings.Contains(out, "content") {
			t.Error(uri, res.StatusCode, out)
		}
	}
	// A simple expression covers one segment without a query or fragment.
	for _, uri := range []string{"file:///items/a?x", "file:///items/a#x", "file:///items/a/b"} {
		if res, out := w.send(t, low, rpc("resources/read", `{"uri":"`+uri+`"}`)); res.StatusCode != http.StatusForbidden {
			t.Error(uri, res.StatusCode, out)
		}
	}
}

func TestRefusesAURIThatIsNotWrittenAsItIsServed(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, nil)
	low := w.token("low")
	for _, uri := range []string{
		"file:///docs/a/../secret", "file:///docs/%2e%2e/secret", "file:///docs/a%2Fb", "file:///docs/%61",
		"file:///docs//a", "file:///docs/a#x", "FILE:///docs/a", `file:///docs/a\\b`,
	} {
		if res, out := w.send(t, low, rpc("resources/read", `{"uri":"`+uri+`"}`)); res.StatusCode != http.StatusForbidden {
			t.Error(uri, res.StatusCode, out)
		}
	}
}

// A broader template must not serve what a policy of a single resource protects.
func TestATemplateDoesNotBypassTheRuleOfAResource(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, nil)
	low, boss := w.token("low"), w.token("boss", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	read := func(token, uri string) int {
		res, _ := w.send(t, token, rpc("resources/read", `{"uri":"`+uri+`"}`))
		return res.StatusCode
	}
	if got := read(boss, "file:///docs/admin"); got != 200 {
		t.Error(got)
	}
	for _, uri := range []string{"file:///docs/admin", "file:///docs/admin?x=1", "file:///docs/admin?", "file:///docs/admin/",
		"file:///docs/admin/?x", "file:///docs//admin", "file:///docs/admin//", "file:///docs/top%20secret",
		"file:///docs/top secret", "file:///docs/caf%C3%A9", "file:///docs/caf%c3%a9", "file:///docs/caf\u00e9",
		"file:///docs/a b", "doc://secret/", "doc://./secret", "doc://../secret", "doc:///secret", "doc:/secret",
		"doc:secret", "doc://%2E/secret", "doc://%2e%2e/secret", "file:/docs/admin", "file://docs/admin"} {
		if got := read(low, uri); got != http.StatusForbidden {
			t.Error(uri, got)
		}
	}
}

// A mapping asks for a policy engine. Without one the entry is not served.
func TestAMappingNeedsAPolicyEngine(t *testing.T) {
	t.Parallel()
	w := serveRules(t, map[string]mcp.Meta{"refund": policy.Create(policy.ZitadelPolicy{Coaz: []policy.ZitadelCoazEvaluation{{
		Action: "can_refund", Resource: policy.ZitadelCoazResource{Type: "invoice", ID: "1"},
	}}}), "plain": nil})
	token := w.issuer.Token(testkit.NewFakeUser("ada"), identifier.ZitadelResourceURL(w.api))
	if res, out := w.send(t, token, call("refund", "")); res.StatusCode != http.StatusInternalServerError || strings.Contains(out, "caller=") {
		t.Error(res.StatusCode, out)
	}
	if _, out := w.send(t, token, rpc("tools/list", `{}`)); strings.Contains(out, "refund") || !strings.Contains(out, "plain") {
		t.Error(out)
	}
}

func TestAnotherSiteIsRefused(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, nil, policy.WithAllowedOrigins("https://app.example.com"))
	low := w.token("low")
	list := rpc("tools/list", `{}`)
	for origin, status := range map[string]int{
		"https://evil.example": 403, "null": 403, "https://app.example.com": 200, w.url: 200,
	} {
		if res, out := w.do(t, http.MethodPost, low, list, map[string]string{"Origin": origin}); res.StatusCode != status {
			t.Error(origin, res.StatusCode, out)
		}
	}
	preflight := map[string]string{"Origin": "https://app.example.com", "Access-Control-Request-Method": "POST"}
	res, _ := w.do(t, http.MethodOptions, "", "", preflight)
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Access-Control-Allow-Origin") != "https://app.example.com" ||
		!strings.Contains(res.Header.Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Error(res.StatusCode, res.Header)
	}
	preflight["Access-Control-Request-Headers"] = "authorization, mcp-param-region, x-other"
	res, _ = w.do(t, http.MethodOptions, "", "", preflight)
	allowed := res.Header.Get("Access-Control-Allow-Headers")
	for _, name := range []string{"Authorization", "Content-Type", "Accept", "DPoP", "Last-Event-ID", "Mcp-Session-Id",
		"Mcp-Protocol-Version", "Mcp-Method", "Mcp-Name", "mcp-param-region"} {
		if !strings.Contains(allowed, name) {
			t.Error("not allowed", name, allowed)
		}
	}
	if strings.Contains(allowed, "x-other") {
		t.Error(allowed)
	}
	document := w
	document.api = w.url + "/.well-known/oauth-protected-resource/mcp"
	if res, _ := document.do(t, http.MethodOptions, "", "", preflight); res.StatusCode != http.StatusNoContent ||
		res.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Error(res.StatusCode, res.Header)
	}
	preflight["Origin"] = "https://evil.example"
	if res, _ := w.do(t, http.MethodOptions, "", "", preflight); res.StatusCode != http.StatusForbidden {
		t.Error(res.StatusCode)
	}
}

func TestTheChallengeNamesTheScopes(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, nil, policy.WithScopes("todos:read"))
	for name, token := range map[string]string{"no token": "", "bad token": "x.y.z"} {
		res, _ := w.send(t, token, call("plain", ""))
		if challenge := res.Header.Get("WWW-Authenticate"); res.StatusCode != 401 || !strings.Contains(challenge, `scope="todos:read"`) {
			t.Error(name, res.StatusCode, challenge)
		}
	}
}

func TestASessionBelongsToOneCaller(t *testing.T) {
	t.Parallel()
	w := guarded(t, false, nil)
	alice, bob := w.token("alice"), w.token("bob")
	open := func(token string) map[string]string {
		res, out := w.send(t, token, initialize)
		id := res.Header.Get("Mcp-Session-Id")
		if id == "" {
			t.Fatal(res.StatusCode, out)
		}
		header := map[string]string{"Mcp-Session-Id": id}
		w.do(t, http.MethodPost, token, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, header)
		return header
	}
	type request struct {
		method, token, body string
		status              int
	}
	expect := func(name string, session map[string]string, requests ...request) {
		for i, c := range requests {
			if res, out := w.do(t, c.method, c.token, c.body, session); res.StatusCode != c.status {
				t.Error(name, i, res.StatusCode, out)
			}
		}
	}
	list := rpc("tools/list", `{}`)
	cancel := `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`
	// The first token claims a session that was opened without one.
	expect("opened without a token", open(""),
		request{http.MethodPost, "", list, 200},
		request{http.MethodPost, alice, call("plain", ""), 200},
		request{http.MethodPost, bob, call("plain", ""), 404},
		request{http.MethodGet, bob, "", 404},
		request{http.MethodDelete, bob, "", 404},
		request{http.MethodPost, "", list, 404},
		request{http.MethodPost, "", cancel, 404},
		request{http.MethodPost, "", call("plain", ""), 401},
		request{http.MethodPost, alice, call("plain", ""), 200})
	expect("opened by alice", open(alice),
		request{http.MethodPost, alice, call("plain", ""), 200},
		request{http.MethodPost, bob, call("plain", ""), 404},
		request{http.MethodGet, bob, "", 404},
		request{http.MethodDelete, bob, "", 404},
		request{http.MethodPost, "", list, 404},
		request{http.MethodPost, "", cancel, 404},
		request{http.MethodPost, "", call("plain", ""), 401},
		request{http.MethodPost, alice, call("plain", ""), 200})
}

func TestASessionBelongsToOneClientOfItsUser(t *testing.T) {
	t.Parallel()
	w := guarded(t, false, nil)
	token := func(client, id string) string {
		now := float64(time.Now().Unix())
		return w.issuer.Sign("at+jwt", jose.ZitadelClaims{
			"iss": w.issuer.URL, "aud": []any{w.api}, "sub": "ada", "client_id": client, "jti": id,
			"auth_time": now, "iat": now, "exp": now + 600,
		})
	}
	first, second, again := token("first", "1"), token("second", "2"), token("first", "3")
	for _, opener := range []string{"", first} {
		res, out := w.send(t, opener, initialize)
		id := res.Header.Get("Mcp-Session-Id")
		if id == "" {
			t.Fatal(res.StatusCode, out)
		}
		header := map[string]string{"Mcp-Session-Id": id}
		w.do(t, http.MethodPost, opener, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, header)
		for _, step := range []struct {
			token  string
			status int
		}{{first, http.StatusOK}, {second, http.StatusNotFound}, {again, http.StatusOK}} {
			res, out := w.do(t, http.MethodPost, step.token, call("plain", ""), header)
			if res.StatusCode != step.status {
				t.Error(opener != "", res.StatusCode, out)
			}
		}
	}
}

func TestSessionsWithoutATokenAreBounded(t *testing.T) {
	t.Parallel()
	w, server := guardedServer(t, false, nil)
	open := func() string {
		t.Helper()
		res, out := w.send(t, "", initialize)
		if res.StatusCode != http.StatusOK {
			t.Fatal(res.Status, out)
		}
		return res.Header.Get("Mcp-Session-Id")
	}
	list := func(session string) int {
		t.Helper()
		res, _ := w.do(t, http.MethodPost, "", rpc("tools/list", `{}`), map[string]string{"Mcp-Session-Id": session})
		return res.StatusCode
	}
	first, second := open(), open()
	// The second one is now the one that was used longest ago.
	if list(first) != http.StatusOK {
		t.Fatal("the first session")
	}
	for range 999 {
		open()
	}
	if got := list(second); got != http.StatusNotFound {
		t.Error("the oldest session", got)
	}
	if got := list(first); got != http.StatusOK {
		t.Error("a session that was used", got)
	}
	// The SDK forgets the dropped session too.
	held := func() (n int) {
		for range server.Sessions() {
			n++
		}
		return n
	}
	for end := time.Now().Add(5 * time.Second); held() > 1000; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("sessions of the SDK", held())
		}
	}
}

// endpointVectors are the shared cases about lists, sessions and addresses.
type endpointVectors struct {
	Callers map[string]struct {
		Team          identifier.ZitadelTeamID
		Roles, Scopes []string
	}
	Visibility struct {
		Entries map[string]map[string]any
	}
	Policy struct {
		Entries map[string]struct {
			Rule   map[string]any
			Mapped bool
		}
	}
	URIs struct {
		Resources map[string]map[string]any
		// Templates set up the server, they are not cases.
		Templates []string
	}
	NoAnonymousListing struct {
		Method string
		Status int
	}
}

type sessionCase struct {
	Name, Opener string
	Requests     []struct {
		Caller, Method string
		Status         int
	}
}

type streamCase struct {
	Opener, Caller, Method string
	Status                 int
}

type addressCase struct {
	Resource, Host, Origin string
	Allowed                []string
	Status                 int
}

type uriCase struct {
	Caller, URI string
	Status      int
}

func loadEndpointVectors(t *testing.T) endpointVectors {
	t.Helper()
	v := endpointVectors{
		Callers: map[string]struct {
			Team          identifier.ZitadelTeamID
			Roles, Scopes []string
		}{
			"ada": {
				Team:   "acme",
				Roles:  []string{},
				Scopes: []string{},
			},
			"boss": {
				Team: "acme",
				Roles: []string{
					"admin",
				},
				Scopes: []string{
					"todos:delete",
				},
			},
		},
		Visibility: struct {
			Entries map[string]map[string]any
		}{
			Entries: map[string]map[string]any{
				"open": {
					"public": true,
				},
				"plain": nil,
				"admin": {
					"roles": []any{
						"admin",
					},
				},
				"admin_shown": {
					"roles": []any{
						"admin",
					},
					"visibleToEveryone": true,
				},
				"admin_hidden": {
					"roles": []any{
						"admin",
					},
					"visibleToEveryone": false,
				},
				"team_shown": {
					"team": map[string]any{
						"required": true,
					},
					"visibleToEveryone": true,
				},
				"scoped": {
					"scopes": []any{
						"todos:delete",
					},
				},
				"plain_shown": {
					"visibleToEveryone": true,
				},
			},
		},
		Policy: struct {
			Entries map[string]struct {
				Rule   map[string]any
				Mapped bool
			}
		}{
			Entries: map[string]struct {
				Rule   map[string]any
				Mapped bool
			}{
				"open": {
					Rule: map[string]any{
						"public": true,
					},
				},
				"plain": {},
				"mapped": {
					Mapped: true,
				},
				"public_mapped": {
					Rule: map[string]any{
						"public": true,
					},
					Mapped: true,
				},
				"mapped_shown": {
					Rule: map[string]any{
						"visibleToEveryone": true,
					},
					Mapped: true,
				},
				"admin": {
					Rule: map[string]any{
						"roles": []any{
							"admin",
						},
					},
				},
				"admin_shown": {
					Rule: map[string]any{
						"roles": []any{
							"admin",
						},
						"visibleToEveryone": true,
					},
				},
				"plain_hidden": {
					Rule: map[string]any{
						"visibleToEveryone": false,
					},
				},
			},
		},
		URIs: struct {
			Resources map[string]map[string]any

			Templates []string
		}{
			Resources: map[string]map[string]any{
				"https://tools.example/secret": {
					"roles": []any{
						"admin",
					},
				},
				"note://vault/secret": {
					"roles": []any{
						"admin",
					},
				},
				"file:///docs/admin": {
					"roles": []any{
						"admin",
					},
				},
				"http://tools.example/plain": {
					"roles": []any{
						"admin",
					},
				},
				"https://[::1]/secret": {
					"roles": []any{
						"admin",
					},
				},
				"doc://list": nil,
			},
			Templates: []string{
				"doc://{+path}",
				"https://{+rest}",
				"http://{+rest}",
				"note://{+rest}",
				"file://{+rest}",
			},
		},
		NoAnonymousListing: struct {
			Method string
			Status int
		}{
			Method: "tools/list",
			Status: 401,
		},
	}
	return v
}

// token is the token of a caller of the vectors. The empty name is nobody.
func token(t *testing.T, tokens map[string]string, caller string) string {
	t.Helper()
	found, known := tokens[caller]
	if !known {
		t.Fatal("unknown caller", caller)
	}
	return found
}

func (v endpointVectors) tokens(w world) map[string]string {
	tokens := map[string]string{"": ""}
	for name, c := range v.Callers {
		options := []testkit.ZitadelFakeUserOption{testkit.WithTeam(c.Team)}
		for _, role := range c.Roles {
			options = append(options, testkit.WithRole(identifier.ZitadelRole(role)))
		}
		for _, scope := range c.Scopes {
			options = append(options, testkit.WithScope(identifier.ZitadelScope(scope)))
		}
		tokens[name] = w.issuer.Token(testkit.NewFakeUser(identifier.ZitadelUserID(name), options...), identifier.ZitadelResourceURL(w.api))
	}
	return tokens
}

func TestSharedSessionVectors(t *testing.T) {
	t.Parallel()
	v := loadEndpointVectors(t)
	for _, c := range []sessionCase{
		{
			Name: "the first token claims a session without one",
			Requests: []struct {
				Caller, Method string
				Status         int
			}{
				{
					Method: "tools/list",
					Status: 200,
				},
				{
					Caller: "ada",
					Method: "tools/call",
					Status: 200,
				},
				{
					Caller: "ada",
					Method: "tools/list",
					Status: 200,
				},
				{
					Caller: "boss",
					Method: "tools/list",
					Status: 404,
				},
				{
					Method: "tools/list",
					Status: 404,
				},
				{
					Method: "tools/call",
					Status: 401,
				},
				{
					Caller: "ada",
					Method: "tools/call",
					Status: 200,
				},
			},
		},
		{
			Name:   "a session opened with a token",
			Opener: "ada",
			Requests: []struct {
				Caller, Method string
				Status         int
			}{
				{
					Caller: "boss",
					Method: "tools/list",
					Status: 404,
				},
				{
					Method: "tools/list",
					Status: 404,
				},
				{
					Method: "tools/call",
					Status: 401,
				},
				{
					Caller: "ada",
					Method: "tools/list",
					Status: 200,
				},
			},
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			w := guarded(t, false, nil)
			tokens := v.tokens(w)
			res, out := w.send(t, token(t, tokens, c.Opener), initialize)
			id := res.Header.Get("Mcp-Session-Id")
			if id == "" {
				t.Fatal(c.Name, res.StatusCode, out)
			}
			header := map[string]string{"Mcp-Session-Id": id}
			w.do(t, http.MethodPost, token(t, tokens, c.Opener), `{"jsonrpc":"2.0","method":"notifications/initialized"}`, header)
			for i, r := range c.Requests {
				body := rpc("tools/list", `{}`)
				if r.Method == "tools/call" {
					body = call("plain", "")
				}
				if res, out := w.do(t, http.MethodPost, token(t, tokens, r.Caller), body, header); res.StatusCode != r.Status {
					t.Error(c.Name, i, res.StatusCode, out)
				}
			}
		})
	}
}

func TestSharedURIVectors(t *testing.T) {
	t.Parallel()
	v := loadEndpointVectors(t)
	w := serveRules(t, nil, func(server *mcp.Server) {
		read := func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{Text: "content"}}}, nil
		}
		for uri, rule := range v.URIs.Resources {
			var meta mcp.Meta
			if rule != nil {
				meta = mcp.Meta{policy.AccessKey: rule}
			}
			server.AddResource(&mcp.Resource{Name: uri, URI: uri, Meta: meta}, read)
		}
		for _, template := range v.URIs.Templates {
			server.AddResourceTemplate(&mcp.ResourceTemplate{Name: template, URITemplate: template}, read)
		}
	})
	tokens := v.tokens(w)
	for i, c := range []uriCase{
		{
			Caller: "ada",
			URI:    "doc://a%20b",
			Status: 200,
		},
		{
			Caller: "ada",
			URI:    "doc://a%3Ab",
			Status: 200,
		},
		{
			Caller: "ada",
			URI:    "doc://list",
			Status: 200,
		},
		{
			Caller: "ada",
			URI:    "doc://list?page=2",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://tools.example/other",
			Status: 200,
		},
		{
			Caller: "boss",
			URI:    "https://tools.example/secret",
			Status: 200,
		},
		{
			Caller: "ada",
			URI:    "https://tools.example/secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://tools.example./secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://u@tools.example/secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://tools.example:443/secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://u@tools.example.:443/secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://tools.example:/secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://tools.example:0443/secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "file://u@/docs/admin",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://u:pw@tools.example/secret/",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "http://tools.example:80/plain",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://[::1]:443/secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "https://tools.example:8443/secret",
			Status: 200,
		},
		{
			Caller: "ada",
			URI:    "https://tools.example.org/secret",
			Status: 200,
		},
		{
			Caller: "ada",
			URI:    "note://vault./secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "note://u@vault/secret",
			Status: 403,
		},
		{
			Caller: "ada",
			URI:    "note://vault/other",
			Status: 200,
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			res, out := w.send(t, token(t, tokens, c.Caller), rpc("resources/read", `{"uri":"`+c.URI+`"}`))
			if res.StatusCode != c.Status || c.Status == http.StatusOK && !strings.Contains(out, `"result"`) {
				t.Error(c.Caller, c.URI, res.StatusCode, out)
			}
		})
	}
}

func TestSharedAddressVectors(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
	for i, c := range []addressCase{
		{
			Resource: "https://tools.example.com:443/mcp",
			Allowed:  []string{},
			Host:     "tools.example.com",
			Origin:   "https://tools.example.com",
			Status:   204,
		},
		{
			Resource: "https://tools.example.com/mcp",
			Allowed:  []string{},
			Host:     "tools.example.com:443",
			Origin:   "https://tools.example.com:443",
			Status:   204,
		},
		{
			Resource: "http://localhost:80/mcp",
			Allowed:  []string{},
			Host:     "localhost",
			Origin:   "http://localhost",
			Status:   204,
		},
		{
			Resource: "https://tools.example.com/mcp",
			Allowed: []string{
				"https://app.example.com:443",
			},
			Host:   "tools.example.com",
			Origin: "https://app.example.com",
			Status: 204,
		},
		{
			Resource: "https://tools.example.com/mcp",
			Allowed: []string{
				"http://app.example.com",
			},
			Host:   "tools.example.com",
			Origin: "http://app.example.com:80",
			Status: 204,
		},
		{
			Resource: "https://tools.example.com/mcp",
			Allowed: []string{
				"https://app.example.com:8443",
			},
			Host:   "tools.example.com",
			Origin: "https://app.example.com",
			Status: 403,
		},
		{
			Resource: "https://tools.example.com:443/mcp",
			Allowed:  []string{},
			Host:     "other.example.com",
			Origin:   "https://tools.example.com",
			Status:   421,
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
				policy.WithResourceURL(identifier.ZitadelResourceURL(c.Resource)), policy.WithAllowedOrigins(c.Allowed...))
			if err != nil {
				t.Fatal(c.Resource, err)
			}
			r := httptest.NewRequest(http.MethodOptions, c.Resource, nil)
			r.Host = c.Host
			r.Header.Set("Origin", c.Origin)
			r.Header.Set("Access-Control-Request-Method", http.MethodPost)
			w := httptest.NewRecorder()
			endpoint.ServeHTTP(w, r)
			if w.Code != c.Status {
				t.Error(c.Resource, c.Allowed, c.Host, c.Origin, w.Code)
			}
		})
	}
}

// lazyLogin is a client that has no token until the server asks for one.
type lazyLogin struct {
	token    string
	loggedIn bool
}

func (l *lazyLogin) TokenSource(context.Context) (oauth2.TokenSource, error) {
	if !l.loggedIn {
		return nil, nil
	}
	return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: l.token}), nil
}

func (l *lazyLogin) Authorize(_ context.Context, _ *http.Request, res *http.Response) error {
	l.loggedIn = true
	return res.Body.Close()
}

func TestAClientThatLogsInAfterConnectingKeepsItsSession(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "plain", InputSchema: map[string]any{"type": "object"}}, tool)
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(func() { web.CloseClientConnections(); web.Close() })
	address := identifier.ZitadelResourceURL(web.URL + "/mcp")
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server }, policy.WithResourceURL(address))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", endpoint)
	handler := &lazyLogin{token: issuer.Token(testkit.NewFakeUser("ada"), address)}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "1"}, nil).Connect(ctx,
		&mcp.StreamableClientTransport{Endpoint: web.URL + "/mcp", OAuthHandler: handler}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	if _, err := session.ListTools(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "plain"}); err != nil {
		t.Fatal(err)
	}
}

func TestSharedNoAnonymousListingVectors(t *testing.T) {
	t.Parallel()
	want := loadEndpointVectors(t).NoAnonymousListing
	for _, engine := range []policy.ZitadelCoazEvaluator{nil, &recording{}} {
		w := guarded(t, true, engine, policy.WithAnonymousListing(false))
		if res, out := w.send(t, "", rpc(want.Method, `{}`)); res.StatusCode != want.Status {
			t.Error(engine != nil, res.StatusCode, out)
		}
	}
}

// A GET reads the stream of a session and a DELETE ends it. Neither needs a
// token for a session that was opened without one.
func TestACallerWithoutATokenReadsAndEndsItsSession(t *testing.T) {
	t.Parallel()
	v := loadEndpointVectors(t)
	for i, c := range []streamCase{
		{
			Method: "GET",
			Status: 200,
		},
		{
			Method: "DELETE",
			Status: 204,
		},
		{
			Opener: "ada",
			Method: "GET",
			Status: 404,
		},
		{
			Opener: "ada",
			Method: "DELETE",
			Status: 404,
		},
		{
			Opener: "ada",
			Caller: "boss",
			Method: "DELETE",
			Status: 404,
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			w := guarded(t, false, nil)
			tokens := v.tokens(w)
			res, out := w.send(t, token(t, tokens, c.Opener), initialize)
			id := res.Header.Get("Mcp-Session-Id")
			if id == "" {
				t.Fatal(res.StatusCode, out)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			r, err := http.NewRequestWithContext(ctx, c.Method, w.api, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Header.Set("Accept", "text/event-stream")
			r.Header.Set("Mcp-Session-Id", id)
			if bearer := token(t, tokens, c.Caller); bearer != "" {
				r.Header.Set("Authorization", "Bearer "+bearer)
			}
			// The answer of a stream stays open, so only its head is read.
			answer, err := testClient.Do(r)
			if err != nil {
				t.Fatal(c.Opener, c.Caller, c.Method, err)
			}
			if answer.StatusCode != c.Status {
				t.Error(c.Opener, c.Caller, c.Method, answer.StatusCode)
			}
			cancel()
			_ = answer.Body.Close()
		})
	}
}

func TestAClaimedSessionClosesItsAnonymousStream(t *testing.T) {
	t.Parallel()
	w := guarded(t, false, nil)
	res, out := w.send(t, "", initialize)
	id := res.Header.Get("Mcp-Session-Id")
	if id == "" {
		t.Fatal(res.StatusCode, out)
	}
	header := map[string]string{"Mcp-Session-Id": id}
	w.do(t, http.MethodPost, "", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, header)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	open := func(token string) *http.Response {
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, w.api, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Accept", "text/event-stream")
		r.Header.Set("Mcp-Session-Id", id)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		answer, err := testClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = answer.Body.Close() })
		return answer
	}
	anonymous := open("")
	if anonymous.StatusCode != http.StatusOK {
		t.Fatal(anonymous.Status)
	}
	ada := w.token("ada")
	if res, out := w.do(t, http.MethodPost, ada, call("plain", ""), header); res.StatusCode != http.StatusOK {
		t.Fatal(res.Status, out)
	}
	// The stream ends, so reading it comes to its end before the deadline.
	if _, err := io.Copy(io.Discard, anonymous.Body); err != nil {
		t.Fatal("the stream stayed open", err)
	}
	// Its place is free for the owner.
	if owned := open(ada); owned.StatusCode != http.StatusOK {
		t.Error(owned.Status)
	}
}

// dpopEndpoint serves one tool that needs DPoP, one plain tool and one public tool.
type dpopEndpoint struct {
	url, api      string
	sender        *proof.ZitadelDPoPSender
	bound, bearer string
}

func serveDPoP(t *testing.T, rules map[string]mcp.Meta, opts []proof.ZitadelDPoPOption, endpoint ...policy.ZitadelPolicyOption) (dpopEndpoint, error) {
	t.Helper()
	clock := testkit.NewFixedClock(time.Now())
	issuer := testkit.NewFakeIssuer(t, clock)
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(private, jose.ES256, "")
	if err != nil {
		t.Fatal(err)
	}
	sender, err := proof.NewDPoPSender(signer, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "billing", Version: "1"}, nil)
	for name, rule := range rules {
		mcp.AddTool(server, &mcp.Tool{Name: name, Meta: rule, InputSchema: map[string]any{"type": "object"}}, tool)
	}
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	api := web.URL + "/mcp"
	all := []policy.ZitadelPolicyOption{
		policy.WithResourceURL(identifier.ZitadelResourceURL(api)),
		policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}),
	}
	if opts != nil {
		checker, err := proof.NewDPoPChecker(proof.NewReplayGuard(port.NewMemoryCache(time.Now, 100)), time.Now, opts...)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, policy.WithProofs(checker))
	}
	g, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server }, append(all, endpoint...)...)
	if err != nil {
		return dpopEndpoint{}, err
	}
	mux.Handle("/mcp", g)
	mux.Handle("/.well-known/", g)
	now := time.Now().Unix()
	bound := issuer.Sign("at+jwt", jose.ZitadelClaims{
		"iss": issuer.URL, "aud": api, "sub": "ada", "auth_time": float64(now), "jti": "b", "exp": float64(now + 600),
		"cnf": map[string]any{"jkt": string(sender.Thumbprint())},
	})
	return dpopEndpoint{url: web.URL, api: api, sender: sender, bound: bound,
		bearer: issuer.Token(testkit.NewFakeUser("bob"), identifier.ZitadelResourceURL(api))}, nil
}

func (g dpopEndpoint) call(t *testing.T, scheme, token, name string) (int, string) {
	t.Helper()
	r, err := http.NewRequest(http.MethodPost, g.api, strings.NewReader(call(name, "")))
	if err != nil {
		t.Fatal(err)
	}
	if scheme == "DPoP" {
		access, _ := credential.NewAccessToken(token)
		if r, err = g.sender.Prove(r, &access, ""); err != nil {
			t.Fatal(err)
		}
	} else if token != "" {
		r.Header.Set("Authorization", scheme+" "+token)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	res, err := testClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, strings.Join(res.Header.Values("WWW-Authenticate"), "\n") + "\n" + string(body)
}

func dpopRules() map[string]mcp.Meta {
	return map[string]mcp.Meta{
		"pay":   policy.Create(policy.ZitadelPolicy{Proof: policy.ProofDPoP(), Scopes: []string{"pay"}}),
		"proof": policy.Create(policy.ZitadelPolicy{Proof: policy.ProofDPoP()}),
		"plain": nil,
		"open":  policy.Create(policy.ZitadelPolicy{Public: true}),
	}
}

func TestAToolThatNeedsDPoP(t *testing.T) {
	t.Parallel()
	g, err := serveDPoP(t, dpopRules(), []proof.ZitadelDPoPOption{proof.WithAllowBearer()})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		scheme, token, tool string
		status              int
		says, not           string
	}{
		"a proven call":          {"DPoP", g.bound, "proof", 200, "caller=ada", ""},
		"a plain tool":           {"DPoP", g.bound, "plain", 200, "caller=ada", ""},
		"bearer on a plain tool": {"Bearer", g.bearer, "plain", 200, "caller=bob", ""},
		"a public tool":          {"", "", "open", 200, "caller=anonymous", ""},
		"a bearer token":         {"Bearer", g.bearer, "proof", 401, `DPoP error="invalid_token"`, "Bearer"},
		"no token":               {"", "", "proof", 401, "DPoP resource_metadata=", "Bearer"},
		"a stolen token":         {"Bearer", g.bound, "open", 401, `Bearer error="invalid_token"`, "caller="},
		"a missing scope":        {"DPoP", g.bound, "pay", 403, `DPoP error="insufficient_scope", scope="pay"`, "Bearer"},
		"no token, plain tool":   {"", "", "plain", 401, "Bearer resource_metadata=", ""},
	} {
		status, says := g.call(t, c.scheme, c.token, c.tool)
		if status != c.status || !strings.Contains(says, c.says) || (c.not != "" && strings.Contains(says, c.not)) {
			t.Error(name, status, says)
		}
	}
}

func TestAnswers429ToAUserWithTooManyUnexpiredProofs(t *testing.T) {
	t.Parallel()
	g, err := serveDPoP(t, dpopRules(), []proof.ZitadelDPoPOption{proof.WithAllowBearer(), proof.WithMaxProofsPerUser(1)})
	if err != nil {
		t.Fatal(err)
	}
	g.call(t, "DPoP", g.bound, "plain")
	status, says := g.call(t, "DPoP", g.bound, "plain")
	if status != http.StatusTooManyRequests || strings.Contains(says, "resource_metadata=") {
		t.Error(status, says)
	}
}

func TestAGateWithoutBearerTokens(t *testing.T) {
	t.Parallel()
	strict := []proof.ZitadelDPoPOption{}
	if _, err := serveDPoP(t, dpopRules(), strict); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal("anonymous listing", err)
	}
	g, err := serveDPoP(t, dpopRules(), strict, policy.WithAnonymousListing(false))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		scheme, token, tool string
		status              int
		says                string
	}{
		"a proven call":  {"DPoP", g.bound, "plain", 200, "caller=ada"},
		"a public rule":  {"DPoP", g.bound, "open", 500, ""},
		"a bearer token": {"Bearer", g.bearer, "plain", 401, `DPoP error="invalid_token"`},
		"no token":       {"", "", "open", 401, "DPoP resource_metadata="},
	} {
		status, says := g.call(t, c.scheme, c.token, c.tool)
		if status != c.status || !strings.Contains(says, c.says) || strings.Contains(says, "Bearer ") {
			t.Error(name, status, says)
		}
	}
	res, err := http.Get(g.url + "/.well-known/oauth-protected-resource/mcp")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), `"dpop_bound_access_tokens_required":true`) {
		t.Error(string(body))
	}
}

func TestADPoPRuleNeedsAChecker(t *testing.T) {
	t.Parallel()
	g, err := serveDPoP(t, dpopRules(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if status, says := g.call(t, "Bearer", g.bearer, "proof"); status != 500 {
		t.Fatal(status, says)
	}
}

// stubDecider answers no question. Only the configuration is tested.
type stubDecider struct{}

func (stubDecider) Evaluate(context.Context, []authzen.ZitadelEvaluation) ([]permission.ZitadelAnswer, error) {
	return nil, nil
}

func TestDecisionOptions(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	factory := func(*http.Request) *mcp.Server { return nil }
	address := policy.WithResourceURL("https://mcp.example.com/mcp")
	if _, err := policy.MCP(a, factory, address, policy.WithDecider(stubDecider{}), policy.WithAuthZen("https://pdp.example.com")); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("both a decider and an AuthZEN address", err)
	}
	if _, err := policy.MCP(a, factory, address, policy.WithAuthZen("")); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("an empty AuthZEN address", err)
	}
	if _, err := policy.MCP(a, factory, address, policy.WithAuthZen("https://pdp.example.com")); err != nil {
		t.Error("an AuthZEN address alone", err)
	}
	if _, err := policy.Serve(a, factory, address, policy.WithDecider(stubDecider{})); err != nil {
		t.Error("a decider alone", err)
	}
}
