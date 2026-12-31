package policy_test

import (
	"context"
	"encoding/json"
	"fmt"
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

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/testkit"
)

func TestListsShowWhatTheCallerCanCall(t *testing.T) {
	t.Parallel()
	for _, w := range []world{guarded(t, true), guarded(t, false)} {
		lists(t, w)
	}
}

func lists(t *testing.T, w world) {
	t.Helper()
	for name, c := range map[string]struct {
		token        string
		shows, hides []string
	}{
		"no token": {"", []string{`"open"`, `"plain"`}, []string{`"secret"`}},
		"no role":  {w.token("low"), []string{`"open"`, `"plain"`}, []string{`"secret"`}},
		"role":     {w.token("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")), []string{`"secret"`}, nil},
	} {
		header := map[string]string{}
		if w.stateful {
			res, _ := w.send(t, c.token, initialize)
			header["Mcp-Session-Id"] = res.Header.Get("Mcp-Session-Id")
		}
		_, out := w.do(t, http.MethodPost, c.token, rpc("tools/list", `{}`), header)
		for _, s := range c.shows {
			if !strings.Contains(out, s) {
				t.Error(name, "misses", s, out)
			}
		}
		for _, s := range c.hides {
			if strings.Contains(out, s) {
				t.Error(name, "shows", s, out)
			}
		}
	}
}

// paged serves a new server with one entry on each page.
func paged(t *testing.T, more ...string) *policy.ZitadelMCPEndpoint {
	t.Helper()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, &mcp.ServerOptions{PageSize: 1})
	for name, meta := range map[string]mcp.Meta{
		"a_open":    policy.Create(policy.ZitadelPolicy{Public: true}),
		"b_payroll": policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}}),
		"c_open":    policy.Create(policy.ZitadelPolicy{Public: true}),
		"d_hidden":  policy.Create(policy.ZitadelPolicy{Scopes: []string{"todos:read"}}),
	} {
		mcp.AddTool(server, &mcp.Tool{Name: name, Meta: meta, InputSchema: map[string]any{"type": "object"}}, tool)
	}
	for _, name := range more {
		public := policy.Create(policy.ZitadelPolicy{Public: true})
		mcp.AddTool(server, &mcp.Tool{Name: name, Meta: public, InputSchema: map[string]any{"type": "object"}}, tool)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
		policy.WithResourceURL("http://localhost/mcp"),
		policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	if err != nil {
		t.Fatal(err)
	}
	return endpoint
}

func listOf(endpoint http.Handler) string { return post(endpoint, rpc("tools/list", `{}`)) }

func post(endpoint http.Handler, body string) string {
	r := httptest.NewRequest(http.MethodPost, "http://localhost/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	w := httptest.NewRecorder()
	endpoint.ServeHTTP(w, r)
	return w.Body.String()
}

// A cursor of the server names the last entry of its page, also a hidden one.
func TestReturnsEveryPageOfAListAsOneWithoutACursor(t *testing.T) {
	t.Parallel()
	out := listOf(paged(t))
	if !strings.Contains(out, "a_open") || !strings.Contains(out, "c_open") || strings.Contains(out, "nextCursor") ||
		strings.Contains(out, "payroll") || strings.Contains(out, "hidden") {
		t.Error(out)
	}
}

func TestTheFirstRequestsAreFilteredToo(t *testing.T) {
	t.Parallel()
	for range 200 {
		endpoint := paged(t)
		start := make(chan struct{})
		var wait sync.WaitGroup
		var leaked atomic.Bool
		for range 16 {
			wait.Go(func() {
				<-start
				if out := listOf(endpoint); strings.Contains(out, "payroll") || strings.Contains(out, "hidden") {
					leaked.Store(true)
				}
			})
		}
		close(start)
		wait.Wait()
		if leaked.Load() {
			t.Fatal("an unfiltered list")
		}
	}
}

// Four entries are on the first pages. 96 more make 100 pages, which is the most.
func TestAtMost100PagesAreRead(t *testing.T) {
	t.Parallel()
	for count, served := range map[int]bool{96: true, 97: false} {
		more := make([]string, count)
		for i := range more {
			more[i] = fmt.Sprintf("e%03d", i)
		}
		endpoint := paged(t, more...)
		if out := listOf(endpoint); strings.Contains(out, `"name":"a_open"`) != served {
			t.Error(count, "list", out)
		}
		// The policies are read from the same pages.
		if out := post(endpoint, call("a_open", "")); strings.Contains(out, "caller=anonymous") != served {
			t.Error(count, "call", out)
		}
	}
}

func visibilityWorlds(t *testing.T) (endpointVectors, map[bool]world) {
	t.Helper()
	v := loadEndpointVectors(t)
	entries := map[string]mcp.Meta{}
	for name, rule := range v.Visibility.Entries {
		entries[name] = ruleMeta(rule)
	}
	worlds := map[bool]world{}
	for _, everyone := range []bool{false, true} {
		worlds[everyone] = guardedEntries(t, entries, policy.WithVisibleToEveryone(everyone))
	}
	return v, worlds
}

func TestListsWithTheGateVisibleToEveryoneToCaller(t *testing.T) {
	t.Parallel()
	v, worlds := visibilityWorlds(t)
	type listCase struct {
		VisibleToEveryone bool
		Caller            string
		Names             []string
	}
	for i, c := range []listCase{
		{
			VisibleToEveryone: false,
			Names: []string{
				"admin_shown",
				"open",
				"plain",
				"plain_shown",
				"team_shown",
			},
		},
		{
			VisibleToEveryone: false,
			Caller:            "ada",
			Names: []string{
				"admin_shown",
				"open",
				"plain",
				"plain_shown",
				"scoped",
				"team_shown",
			},
		},
		{
			VisibleToEveryone: false,
			Caller:            "boss",
			Names: []string{
				"admin",
				"admin_hidden",
				"admin_shown",
				"open",
				"plain",
				"plain_shown",
				"scoped",
				"team_shown",
			},
		},
		{
			VisibleToEveryone: true,
			Names: []string{
				"admin",
				"admin_shown",
				"open",
				"plain",
				"plain_shown",
				"scoped",
				"team_shown",
			},
		},
		{
			VisibleToEveryone: true,
			Caller:            "ada",
			Names: []string{
				"admin",
				"admin_shown",
				"open",
				"plain",
				"plain_shown",
				"scoped",
				"team_shown",
			},
		},
		{
			VisibleToEveryone: true,
			Caller:            "boss",
			Names: []string{
				"admin",
				"admin_hidden",
				"admin_shown",
				"open",
				"plain",
				"plain_shown",
				"scoped",
				"team_shown",
			},
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			w := worlds[c.VisibleToEveryone]
			expectLists(t, w, token(t, v.tokens(w), c.Caller), c.Names)
		})
	}
}

func TestAnswersACallOfToolByCallerWithStatus(t *testing.T) {
	t.Parallel()
	v, worlds := visibilityWorlds(t)
	type callCase struct {
		Caller, Tool string
		Status       int
	}
	for i, c := range []callCase{
		{
			Tool:   "admin_shown",
			Status: 401,
		},
		{
			Tool:   "plain_shown",
			Status: 401,
		},
		{
			Caller: "ada",
			Tool:   "admin_shown",
			Status: 403,
		},
		{
			Caller: "ada",
			Tool:   "admin",
			Status: 403,
		},
		{
			Caller: "ada",
			Tool:   "plain_shown",
			Status: 200,
		},
		{
			Caller: "boss",
			Tool:   "admin_shown",
			Status: 200,
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			for everyone, w := range worlds {
				if res, out := w.send(t, token(t, v.tokens(w), c.Caller), call(c.Tool, "")); res.StatusCode != c.Status {
					t.Error(everyone, c.Caller, c.Tool, res.StatusCode, out)
				}
			}
		})
	}
}

func ruleMeta(rule map[string]any) mcp.Meta {
	if rule == nil {
		return mcp.Meta{}
	}
	return mcp.Meta{policy.AccessKey: rule}
}

// expectLists asks for every list and compares the names in it.
func expectLists(t *testing.T, w world, token string, want []string) {
	t.Helper()
	for method, field := range map[string]string{"tools/list": "tools", "prompts/list": "prompts",
		"resources/list": "resources", "resources/templates/list": "resourceTemplates"} {
		res, out := w.send(t, token, rpc(method, `{}`))
		var answer struct {
			Result map[string]json.RawMessage
		}
		var entries []struct{ Name string }
		if json.Unmarshal([]byte(out), &answer) != nil || json.Unmarshal(answer.Result[field], &entries) != nil {
			t.Fatal(method, res.StatusCode, out)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, want) {
			t.Error(method, names, "want", want)
		}
	}
}

// guardedEntries serves each entry as a tool, prompt, resource and template.
func guardedEntries(t *testing.T, entries map[string]mcp.Meta, opts ...policy.ZitadelPolicyOption) world {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
	for name, meta := range entries {
		mcp.AddTool(server, &mcp.Tool{Name: name, Meta: meta, InputSchema: map[string]any{"type": "object"}}, tool)
		server.AddPrompt(&mcp.Prompt{Name: name, Meta: meta},
			func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				return &mcp.GetPromptResult{}, nil
			})
		read := func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{}, nil
		}
		server.AddResource(&mcp.Resource{Name: name, URI: "item://" + name, Meta: meta}, read)
		server.AddResourceTemplate(&mcp.ResourceTemplate{Name: name, URITemplate: "item://" + name + "/{id}", Meta: meta}, read)
	}
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server }, append(opts,
		policy.WithResourceURL(identifier.ZitadelResourceURL(web.URL+"/mcp")),
		policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))...)
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", endpoint)
	return world{url: web.URL, api: web.URL + "/mcp", issuer: issuer}
}

func TestAnswersTheBrokenRuleWith500(t *testing.T) {
	t.Parallel()
	for i, rule := range []map[string]any{
		{
			"visibleToEveryone": "yes",
		},
		{
			"visibleToEveryone": nil,
		},
		{
			"public":            true,
			"visibleToEveryone": true,
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			w := serveRules(t, map[string]mcp.Meta{"malformed": {policy.AccessKey: rule}})
			ada := w.issuer.Token(testkit.NewFakeUser("ada"), identifier.ZitadelResourceURL(w.api))
			if res, out := w.send(t, ada, call("malformed", "")); res.StatusCode != http.StatusInternalServerError {
				t.Error(rule, res.StatusCode, out)
			}
		})
	}
}

func TestListsWithTheGateVisibleToEveryoneToACallerWithoutAToken(t *testing.T) {
	t.Parallel()
	v := loadEndpointVectors(t)
	entries := map[string]mcp.Meta{}
	for name, e := range v.Policy.Entries {
		entries[name] = ruleMeta(e.Rule)
	}
	type listCase struct {
		VisibleToEveryone bool
		Names             []string
	}
	type callCase struct {
		Name   string
		Status int
	}
	for i, c := range []listCase{
		{
			VisibleToEveryone: false,
			Names: []string{
				"admin_shown",
				"open",
				"plain",
			},
		},
		{
			VisibleToEveryone: true,
			Names: []string{
				"admin",
				"admin_shown",
				"open",
				"plain",
			},
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			w := guardedEntries(t, entries, policy.WithVisibleToEveryone(c.VisibleToEveryone))
			expectLists(t, w, "", c.Names)
			for _, answer := range []callCase{
				{
					Name:   "plain",
					Status: 401,
				},
				{
					Name:   "open",
					Status: 200,
				},
			} {
				t.Run(answer.Name, func(t *testing.T) {
					if res, out := w.send(t, "", call(answer.Name, "")); res.StatusCode != answer.Status {
						t.Error(answer.Name, res.StatusCode, out)
					}
				})
			}
		})
	}
}

func TestLeavesAnEntryWithABrokenRuleOutOfItsList(t *testing.T) {
	t.Parallel()
	w := guardedEntries(t, map[string]mcp.Meta{
		"open":   policy.Create(policy.ZitadelPolicy{Public: true}),
		"plain":  {},
		"broken": {policy.AccessKey: nil},
	}, policy.WithVisibleToEveryone(false))
	expectLists(t, w, "", []string{"open", "plain"})
}

func TestListsAResourceWithTheGateItsRuleAndItsTemplate(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	for i, c := range []struct {
		gate          bool
		own, template *bool
		shown         bool
	}{
		{gate: false, own: &yes, template: &yes, shown: true},
		{gate: false, own: &yes, template: &no, shown: false},
		{gate: false, own: &yes, shown: false},
		{gate: false, template: &yes, shown: false},
		{gate: false, shown: false},
		{gate: true, template: &no, shown: false},
		{gate: true, own: &no, shown: false},
		{gate: true, shown: true},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
			a, err := auth.New(issuer.Config())
			if err != nil {
				t.Fatal(err)
			}
			read := func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{}, nil
			}
			server := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
			server.AddResource(&mcp.Resource{Name: "one", URI: "note://one", Meta: ruledBy(c.own)}, read)
			server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "all", URITemplate: "note://{id}", Meta: ruledBy(c.template)}, read)
			mux := http.NewServeMux()
			web := httptest.NewServer(mux)
			t.Cleanup(web.Close)
			endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
				policy.WithResourceURL(identifier.ZitadelResourceURL(web.URL+"/mcp")),
				policy.WithVisibleToEveryone(c.gate),
				policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
			if err != nil {
				t.Fatal(err)
			}
			mux.Handle("/mcp", endpoint)
			w := world{url: web.URL, api: web.URL + "/mcp", issuer: issuer}
			if _, out := w.send(t, "", rpc("resources/list", `{}`)); strings.Contains(out, `"uri":"note://one"`) != c.shown {
				t.Error(out)
			}
		})
	}
}

func ruledBy(everyone *bool) mcp.Meta {
	return policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}, VisibleToEveryone: everyone})
}

func TestNeverLetsAMethodRunBecauseTheEntryIsVisible(t *testing.T) {
	t.Parallel()
	yes := true
	w := guardedEntries(t, map[string]mcp.Meta{
		"shown": policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}, VisibleToEveryone: &yes}),
	}, policy.WithVisibleToEveryone(true))
	for _, body := range []string{
		call("shown", ""),
		rpc("prompts/get", `{"name":"shown"}`),
		rpc("resources/read", `{"uri":"item://shown"}`),
	} {
		if res, out := w.send(t, "", body); res.StatusCode != http.StatusUnauthorized {
			t.Error(body, res.StatusCode, out)
		}
		if res, out := w.send(t, w.token("ada"), body); res.StatusCode != http.StatusForbidden {
			t.Error(body, res.StatusCode, out)
		}
	}
}

func TestDoesNotPassTheCursorOfAClientToTheServer(t *testing.T) {
	t.Parallel()
	endpoint := paged(t)
	out := post(endpoint, rpc("tools/list", `{"cursor":"1"}`))
	if !strings.Contains(out, "a_open") || !strings.Contains(out, "c_open") {
		t.Error(out)
	}
}

// keyed returns the key of every entry of one list field of an answer, sorted.
func keyed(t *testing.T, out, field, key string) []string {
	t.Helper()
	var answer struct {
		Result map[string]json.RawMessage
	}
	var entries []map[string]any
	if json.Unmarshal([]byte(out), &answer) != nil || json.Unmarshal(answer.Result[field], &entries) != nil {
		t.Fatal(out)
	}
	var names []string
	for _, entry := range entries {
		name, _ := entry[key].(string)
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// visibilityEntries serves a shown, a hidden and an unset entry, each with the role admin.
func visibilityEntries(t *testing.T, gate bool) world {
	t.Helper()
	yes, no := true, false
	return guardedEntries(t, map[string]mcp.Meta{
		"shown":  policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}, VisibleToEveryone: &yes}),
		"hidden": policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}, VisibleToEveryone: &no}),
		"unset":  policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}}),
	}, policy.WithVisibleToEveryone(gate))
}

// bypassEntries serves one entry for each kind of rule.
func bypassEntries(t *testing.T, gate bool) world {
	t.Helper()
	return guardedEntries(t, map[string]mcp.Meta{
		"plain":      {},
		"pub":        policy.Create(policy.ZitadelPolicy{Public: true}),
		"admin":      policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}}),
		"owner_team": policy.Create(policy.ZitadelPolicy{Team: policy.ZitadelTeamRule{Required: true}}),
		"scoped":     policy.Create(policy.ZitadelPolicy{Scopes: []string{"todos:delete"}}),
		"machine":    policy.Create(policy.ZitadelPolicy{Callers: []dialect.ZitadelPrincipalKind{dialect.ServiceKind()}}),
	}, policy.WithVisibleToEveryone(gate))
}

func TestListsNothingWithoutATokenWhenAnonymousListingIsOff(t *testing.T) {
	t.Parallel()
	w := guardedEntries(t, map[string]mcp.Meta{"open": policy.Create(policy.ZitadelPolicy{Public: true})},
		policy.WithAnonymousListing(false), policy.WithVisibleToEveryone(true))
	if res, out := w.send(t, "", rpc("tools/list", `{}`)); res.StatusCode != http.StatusUnauthorized {
		t.Error(res.StatusCode, out)
	}
}

func TestLetsOneEntryOfAListBeVisibleToEveryone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ method, field, key, shown string }{
		{"tools/list", "tools", "name", "shown"},
		{"prompts/list", "prompts", "name", "shown"},
		{"resources/list", "resources", "uri", "item://shown"},
		{"resources/templates/list", "resourceTemplates", "uriTemplate", "item://shown/{id}"},
	} {
		t.Run(c.method, func(t *testing.T) {
			t.Parallel()
			w := visibilityEntries(t, false)
			_, anonymous := w.send(t, "", rpc(c.method, `{}`))
			_, user := w.send(t, w.token("ada"), rpc(c.method, `{}`))
			for _, out := range []string{anonymous, user} {
				if got := keyed(t, out, c.field, c.key); !slices.Equal(got, []string{c.shown}) {
					t.Error(c.method, got)
				}
			}
		})
	}
}

func TestLetsOneEntryOfAListStayHiddenFromTheRest(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ method, field, key, hidden string }{
		{"tools/list", "tools", "name", "hidden"},
		{"prompts/list", "prompts", "name", "hidden"},
		{"resources/list", "resources", "uri", "item://hidden"},
		{"resources/templates/list", "resourceTemplates", "uriTemplate", "item://hidden/{id}"},
	} {
		t.Run(c.method, func(t *testing.T) {
			t.Parallel()
			w := visibilityEntries(t, true)
			_, out := w.send(t, "", rpc(c.method, `{}`))
			listed := keyed(t, out, c.field, c.key)
			if len(listed) != 2 || slices.Contains(listed, c.hidden) {
				t.Error(c.method, listed)
			}
		})
	}
}

func TestListsToACallerOnlyTheToolsThatItCanCall(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		user  string
		opts  []testkit.ZitadelFakeUserOption
		tools []string
	}{
		{"nobody", "", nil, []string{"plain", "pub"}},
		{"a user without roles", "ada", nil, []string{"plain", "pub", "scoped"}},
		{"an admin", "boss", []testkit.ZitadelFakeUserOption{testkit.WithTeam("acme"), testkit.WithRole("admin")},
			[]string{"admin", "owner_team", "plain", "pub", "scoped"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := bypassEntries(t, false)
			token := ""
			if c.user != "" {
				token = w.token(c.user, c.opts...)
			}
			_, out := w.send(t, token, rpc("tools/list", `{}`))
			if got := keyed(t, out, "tools", "name"); !slices.Equal(got, c.tools) {
				t.Error(c.name, got)
			}
		})
	}
}

func TestListsShowOnlyWhatTheDeciderOfTheApplicationAllows(t *testing.T) {
	t.Parallel()
	w := serveWith(t, []auth.ZitadelOption{auth.WithDecider(kindDecider{})}, roleAndScopeRules())
	boss := w.token("boss", testkit.WithTeam("acme"), testkit.WithRole("admin"), testkit.WithScope("todos:delete"))
	_, out := w.send(t, boss, rpc("tools/list", `{}`))
	if got := keyed(t, out, "tools", "name"); !slices.Equal(got, []string{"plain"}) {
		t.Error(got, out)
	}
}

func TestAListFailsWhenTheDeciderOfTheApplicationIsUnavailable(t *testing.T) {
	t.Parallel()
	w := serveWith(t, []auth.ZitadelOption{auth.WithDecider(kindDecider{err: failure.New(failure.CodeServerUnavailable)})}, roleAndScopeRules())
	boss := w.token("boss", testkit.WithTeam("acme"), testkit.WithRole("admin"), testkit.WithScope("todos:delete"))
	_, out := w.send(t, boss, rpc("tools/list", `{}`))
	if strings.Contains(out, `"plain"`) || !strings.Contains(out, `"error"`) {
		t.Error(out)
	}
}

func roleAndScopeRules() map[string]mcp.Meta {
	return map[string]mcp.Meta{
		"plain":  nil,
		"admin":  policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}}),
		"scoped": policy.Create(policy.ZitadelPolicy{Scopes: []string{"todos:delete"}}),
	}
}

func TestListsEveryToolByTheGate(t *testing.T) {
	t.Parallel()
	all := []string{"admin", "machine", "owner_team", "plain", "pub", "scoped"}
	for _, c := range []struct {
		name   string
		user   bool
		status int
	}{
		{"every tool by the gate", false, http.StatusUnauthorized},
		{"every tool by the gate, also to a user", true, http.StatusForbidden},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := bypassEntries(t, true)
			token := ""
			if c.user {
				token = w.token("ada")
			}
			_, out := w.send(t, token, rpc("tools/list", `{}`))
			if got := keyed(t, out, "tools", "name"); !slices.Equal(got, all) {
				t.Error(c.name, got)
			}
			if res, out := w.send(t, token, call("admin", "")); res.StatusCode != c.status {
				t.Error(c.name, res.StatusCode, out)
			}
		})
	}
}
