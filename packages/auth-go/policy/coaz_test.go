package policy_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authzen"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/testkit"
)

type fakePolicy struct {
	mu    sync.Mutex
	asked []authzen.ZitadelEvaluation
	allow bool
	err   error
}

func (p *fakePolicy) Evaluate(_ context.Context, q []authzen.ZitadelEvaluation) ([]permission.ZitadelAnswer, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.asked == nil {
		p.asked = q
	}
	out := make([]permission.ZitadelAnswer, len(q))
	for i := range out {
		out[i].Allowed = p.allow
	}
	return out, p.err
}

func TestCoaz(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	var spans recorded
	a, err := auth.New(issuer.Config(), spans.options()...)
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "billing", Version: "1"}, nil)
	schema := map[string]any{"type": "object"}
	mcp.AddTool(server, &mcp.Tool{Name: "refund", InputSchema: schema, Meta: policy.Create(policy.ZitadelPolicy{Coaz: []policy.ZitadelCoazEvaluation{{
		Action:   "can_refund",
		Resource: policy.ZitadelCoazResource{Type: "invoice", ID: "$params.arguments.invoice"},
		Context:  map[string]any{"note": "$$5", "agent": "$token.?nothing"},
	}}})}, tool)
	mcp.AddTool(server, &mcp.Tool{Name: "plain", InputSchema: schema}, tool)
	mcp.AddTool(server, &mcp.Tool{Name: "bad", InputSchema: schema, Meta: policy.Create(policy.ZitadelPolicy{Coaz: []policy.ZitadelCoazEvaluation{{
		Action: "x", Resource: policy.ZitadelCoazResource{Type: "t", ID: "$size(params)"},
	}}})}, tool)
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	engine := &fakePolicy{}
	address := identifier.ZitadelResourceURL(web.URL + "/mcp")
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
		policy.WithResourceURL(address), policy.WithDecider(engine),
		policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", endpoint)
	w := world{url: web.URL, api: web.URL + "/mcp", issuer: issuer}
	ada := issuer.Token(testkit.NewFakeUser("ada"), address)

	ask := func(body string, allow bool, fail error) (int, string) {
		engine.allow, engine.err, engine.asked = allow, fail, nil
		res, out := w.send(t, ada, body)
		return res.StatusCode, out
	}
	_, out := ask(call("refund", `"invoice":"$token.sub"`), true, nil)
	q := engine.asked[0]
	if !strings.Contains(out, "caller=ada") || q.Action != "can_refund" || q.Resource.ID != "$token.sub" ||
		q.Subject.ID != "ada" || q.Context["note"] != "$5" || len(q.Context) != 1 {
		t.Fatal(out, q)
	}
	for sent, id := range map[string]string{"1.0": "1", "1e3": "1000", "-0": "0", "7": "7"} {
		if ask(call("refund", `"invoice":`+sent), true, nil); len(engine.asked) != 1 || engine.asked[0].Resource.ID != id {
			t.Error("the ID of the number", sent, engine.asked)
		}
	}
	for _, id := range []string{"42", "-7", "9007199254740991"} {
		t.Run("authorizes the whole number "+id, func(t *testing.T) {
			if ask(call("refund", `"invoice":`+id), true, nil); len(engine.asked) != 1 || engine.asked[0].Resource.ID != id {
				t.Error(engine.asked)
			}
		})
	}
	for _, id := range []string{"1.5", "1e-7", "9007199254740992", "1e21", "1e30"} {
		t.Run("refuses the number "+id, func(t *testing.T) {
			if _, out := ask(call("refund", `"invoice":`+id), true, nil); !strings.Contains(out, "-32602") || engine.asked != nil {
				t.Error(out, engine.asked)
			}
		})
	}
	ask(`{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"notifications":{"toolsListChanged":true,"x":"$token.sub"}}}`, true, nil)
	if got, _ := json.Marshal(engine.asked[0].Context["notifications"]); string(got) != `{"toolsListChanged":true,"x":"$token.sub"}` {
		t.Error("the notifications of the question", string(got))
	}
	if ask(call("plain", ""), true, nil); engine.asked[0].Action != "tools/call" || engine.asked[0].Resource.ID != "plain" {
		t.Fatal(engine.asked)
	}
	if ask(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, true, nil); engine.asked[0].Resource.Type != "mcp_server" || engine.asked[0].Resource.ID != string(address) {
		t.Fatal(engine.asked)
	}
	for name, c := range map[string]struct {
		body string
		fail error
		code string
	}{
		"no":             {call("plain", ""), nil, "-32001"},
		"unknown method": {`{"jsonrpc":"2.0","id":1,"method":"things/do"}`, nil, "-32001"},
		"unfilled":       {call("refund", ""), nil, "-32602"},
		"pdp down":       {call("plain", ""), errors.New("down"), "-32603"},
	} {
		if status, out := ask(c.body, false, c.fail); status != 200 || !strings.Contains(out, c.code) || strings.Contains(out, "caller=") {
			t.Error(name, status, out)
		}
		// The refusal has status 200, and the span still says why.
		if got := spans.last(); name == "no" && got != failure.CodePermissionMissing {
			t.Error(name, got)
		}
	}
	if status, _ := ask(call("bad", ""), true, nil); status != 500 {
		t.Error("an expression outside the subset", status)
	}
	if _, out := ask(`{"jsonrpc":"2.0","id":1,"method":"ping"}`, false, nil); strings.Contains(out, "-32001") {
		t.Error("ping must not reach the decision point", out)
	}
}

func TestCoazVectors(t *testing.T) {
	t.Parallel()
	v := struct{ Token, Params map[string]any }{
		Token: map[string]any{
			"sub": "ada",
			"aud": []any{
				"x",
			},
		},
		Params: map[string]any{
			"name": "refund",
			"arguments": map[string]any{
				"invoiceId": "7",
				"amount":    2,
			},
		},
	}
	var cel authzen.ZitadelCELSubset
	type expression struct {
		Expression string
		Value      any
		Absent     bool
	}
	for i, c := range []expression{
		{
			Expression: "token.sub",
			Value:      "ada",
		},
		{
			Expression: "params.arguments.invoiceId",
			Value:      "7",
		},
		{
			Expression: "params.arguments.amount",
			Value:      2,
		},
		{
			Expression: "params.name",
			Value:      "refund",
		},
		{
			Expression: "'text'",
			Value:      "text",
		},
		{
			Expression: "12",
			Value:      12,
		},
		{
			Expression: "true",
			Value:      true,
		},
		{
			Expression: "token.?client_id",
			Absent:     true,
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			value, present, err := cel.Evaluate(c.Expression, v.Token, v.Params)
			got, _ := json.Marshal(value)
			want, _ := json.Marshal(c.Value)
			if err != nil || present == c.Absent || !c.Absent && string(got) != string(want) {
				t.Error(c.Expression, value, present, err)
			}
		})
	}
	for _, expression := range []string{
		"token.client_id",
		"size(token.sub)",
		"token.sub + 'a'",
		"other.x",
		"token",
		"params.arguments.invoiceId.more",
	} {
		t.Run(expression, func(t *testing.T) {
			if _, _, err := cel.Evaluate(expression, v.Token, v.Params); err == nil {
				t.Error(expression, "accepted")
			}
		})
	}
}

func TestCoazMappingVectors(t *testing.T) {
	t.Parallel()
	v := struct {
		Mapping    mcp.Meta
		Evaluation struct {
			Subject, Resource authzen.ZitadelEntity
			Action            struct{ Name string }
			Context           map[string]any
		}
	}{
		Mapping: mcp.Meta{
			"net.openid.authzen/coaz-mcp": map[string]any{
				"evaluation": map[string]any{
					"subject": map[string]any{
						"type": "identity",
						"id":   "$token.sub",
					},
					"action": map[string]any{
						"name": "can_refund",
					},
					"resource": map[string]any{
						"type": "invoice",
						"id":   "$params.arguments.invoiceId",
					},
					"context": map[string]any{
						"agent":   "$token.?nothing",
						"amount":  "$params.arguments.amount",
						"literal": "$$5",
					},
				},
			},
		},
		Evaluation: struct {
			Subject, Resource authzen.ZitadelEntity
			Action            struct{ Name string }
			Context           map[string]any
		}{
			Subject: authzen.ZitadelEntity{
				Type: "identity",
				ID:   "ada",
			},
			Action: struct{ Name string }{
				Name: "can_refund",
			},
			Resource: authzen.ZitadelEntity{
				Type: "invoice",
				ID:   "7",
			},
			Context: map[string]any{
				"amount":  2,
				"literal": "$5",
			},
		},
	}
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "billing", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "refund", InputSchema: map[string]any{"type": "object"}, Meta: v.Mapping}, tool)
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	engine := &fakePolicy{allow: true}
	address := identifier.ZitadelResourceURL(web.URL + "/mcp")
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
		policy.WithResourceURL(address), policy.WithDecider(engine),
		policy.WithStreamableHTTPOptions(&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/mcp", endpoint)
	w := world{url: web.URL, api: web.URL + "/mcp", issuer: issuer}
	res, body := w.send(t, issuer.Token(testkit.NewFakeUser("ada"), address), call("refund", `"invoiceId":"7","amount":2`))
	if res.StatusCode != http.StatusOK || len(engine.asked) != 1 {
		t.Fatal(res.StatusCode, body, engine.asked)
	}
	got := engine.asked[0]
	want, _ := json.Marshal(v.Evaluation.Context)
	context, _ := json.Marshal(got.Context)
	if got.Subject != v.Evaluation.Subject || got.Resource != v.Evaluation.Resource ||
		got.Action != v.Evaluation.Action.Name || string(context) != string(want) {
		t.Error(got)
	}
}

func TestNeedsATokenForAMappedToolWhenADecisionPointDecides(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, &recording{deny: map[string]bool{"tool/both": true}})
	if res, out := w.send(t, "", call("both", "")); res.StatusCode != http.StatusUnauthorized {
		t.Error(res.StatusCode, out)
	}
}

func TestAnonymousCallersDoNotListMappedTools(t *testing.T) {
	t.Parallel()
	w := guarded(t, true, &recording{deny: map[string]bool{"tool/both": true}})
	_, tools := w.send(t, "", rpc("tools/list", `{}`))
	for _, name := range []string{`"both"`, `"onlist"`, `"secret"`} {
		if strings.Contains(tools, `"name":`+name) {
			t.Error("listed without a token", name)
		}
	}
	if res, out := w.send(t, "", rpc("resources/list", `{}`)); res.StatusCode != http.StatusOK || strings.Contains(out, "mapped") {
		t.Error(res.StatusCode, out)
	}
}

func TestRefusesAMethodThatTheBindingDoesNotNameAndSkipsPings(t *testing.T) {
	t.Parallel()
	p := &recording{}
	w := guarded(t, true, p)
	token := w.token("ada")
	if _, out := w.send(t, token, rpc("other/thing", `{}`)); !strings.Contains(out, "-32001") {
		t.Error(out)
	}
	if _, out := w.send(t, token, rpc("ping", `{}`)); strings.Contains(out, "-32001") || len(p.seen) != 0 {
		t.Error(out, p.seen)
	}
}

func TestDeclaresAMappingWithTheCallerAsTheSubject(t *testing.T) {
	t.Parallel()
	meta := policy.Create(policy.ZitadelPolicy{Coaz: []policy.ZitadelCoazEvaluation{{
		Action: "read", Resource: policy.ZitadelCoazResource{Type: "doc", ID: "1"},
	}}})
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	coaz, _ := decoded["net.openid.authzen/coaz-mcp"].(map[string]any)
	evaluation, _ := coaz["evaluation"].(map[string]any)
	subject, _ := evaluation["subject"].(map[string]any)
	if subject["id"] != "$token.sub" {
		t.Fatal(string(raw))
	}
}

func TestSubscriptionsFollowTheMappings(t *testing.T) {
	t.Parallel()
	p := &recording{deny: map[string]bool{"doc/mapped": true}}
	w := guarded(t, true, p)
	listen := func(uris string) (*http.Response, string) {
		return w.send(t, w.token("low"), rpc("subscriptions/listen", `{"notifications":{"resourceSubscriptions":[`+uris+`]}}`))
	}
	if _, out := listen(`"file:///mapped"`); !strings.Contains(out, "permission_missing") {
		t.Error(out)
	}
	before := len(p.seen)
	many := strings.Repeat(`"file:///mapped",`, 100) + `"file:///mapped"`
	if res, out := listen(many); res.StatusCode != http.StatusBadRequest || len(p.seen) != before {
		t.Error(res.StatusCode, len(p.seen)-before, out)
	}
}

func TestNineteenSubscriptionsOfOneCallAreAsked(t *testing.T) {
	t.Parallel()
	p := &recording{deny: map[string]bool{"doc/mapped": true}}
	w := guarded(t, true, p)
	uris := strings.TrimSuffix(strings.Repeat(`"file:///mapped",`, 19), ",")
	w.send(t, w.token("low"), rpc("subscriptions/listen", `{"notifications":{"resourceSubscriptions":[`+uris+`]}}`))
	if len(p.seen) != 20 {
		t.Error(len(p.seen))
	}
}

func TestRefuses20SubscriptionsOfOneCallAndAsksNothing(t *testing.T) {
	t.Parallel()
	p := &recording{deny: map[string]bool{"doc/mapped": true}}
	w := guarded(t, true, p)
	uris := strings.TrimSuffix(strings.Repeat(`"file:///mapped",`, 20), ",")
	res, out := w.send(t, w.token("low"), rpc("subscriptions/listen", `{"notifications":{"resourceSubscriptions":[`+uris+`]}}`))
	if res.StatusCode != http.StatusBadRequest || len(p.seen) != 0 {
		t.Error(res.StatusCode, len(p.seen), out)
	}
}
