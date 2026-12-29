package policy_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/testkit"
)

func toolCall(t *testing.T, user, arguments string) *mcp.CallToolRequest {
	t.Helper()
	p, err := dialect.NewV4().Principal(jose.ZitadelClaims{"sub": user}, credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	return &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{Name: "connect", Arguments: []byte(arguments)},
		Extra:  &mcp.RequestExtra{TokenInfo: &sdkauth.TokenInfo{Extra: map[string]any{"zitadel.principal": p}}},
	}
}

func TestAnAnswerOfAnotherIssuerDoesNotAnswer(t *testing.T) {
	t.Parallel()
	cache := port.NewMemoryCache(time.Now, 0)
	first, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config(), auth.WithCache(cache))
	if err != nil {
		t.Fatal(err)
	}
	second, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config(), auth.WithCache(cache))
	if err != nil {
		t.Fatal(err)
	}
	serve := func(a *auth.ZitadelAuth) *policy.ZitadelMCPEndpoint {
		endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
		if err != nil {
			t.Fatal(err)
		}
		return endpoint
	}
	endpoint, other := serve(first), serve(second)
	q := policy.ZitadelURLQuestion{Path: "/connect/google", Message: "Connect."}
	ctx := context.Background()
	asked, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{"a":1}`), q)
	if err != nil || asked.Answered {
		t.Fatal(err)
	}
	link := asked.Result().InputRequests["url"].(*mcp.ElicitParams).URL
	r := httptest.NewRequest(http.MethodGet, link, nil)
	answer, err := endpoint.URLAnswer(r.WithContext(testkit.NewFakeUser("ada").Context(r.Context())))
	if err != nil {
		t.Fatal(err)
	}
	if err := answer.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	if again, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{"a":1}`), q); err != nil || !again.Answered {
		t.Fatal("the answer is missing", err)
	}
	if got, _ := other.AskURL(ctx, toolCall(t, "ada", `{"a":1}`), q); got.Answered {
		t.Fatal("an answer of another issuer counted")
	}
}

func TestAskURLRefusesAChangedLinkAndAnOldQuestion(t *testing.T) {
	t.Parallel()
	clock := testkit.NewFixedClock(time.Now())
	a, err := auth.New(testkit.NewFakeIssuer(t, clock).Config(), auth.WithClock(clock.Now))
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	q := policy.ZitadelURLQuestion{Path: "/connect/google", Message: "Connect."}
	asked, err := endpoint.AskURL(context.Background(), toolCall(t, "ada", `{}`), q)
	if err != nil || asked.Answered {
		t.Fatal(err)
	}
	link := asked.Result().InputRequests["url"].(*mcp.ElicitParams).URL
	open := func(address string) error {
		r := httptest.NewRequest(http.MethodGet, address, nil)
		_, err := endpoint.URLAnswer(r.WithContext(testkit.NewFakeUser("ada").Context(r.Context())))
		return err
	}
	if err := open(link + "x"); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Fatal("a changed link", err)
	}
	clock.Advance(601 * time.Second)
	if err := open(link); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Fatal("an old question", err)
	}
}

func TestAskURL(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	q := policy.ZitadelURLQuestion{Path: "/connect/google", Message: "Connect."}
	ctx := context.Background()
	first, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{"a":1,"b":2}`), q)
	if err != nil || first.Answered {
		t.Fatal(err)
	}
	link := first.Result().InputRequests["url"].(*mcp.ElicitParams).URL
	u, _ := url.Parse(link)
	if u.Host != "mcp.example.com" || u.Path != "/connect/google" {
		t.Fatal(link)
	}
	page := func(user testkit.ZitadelFakeUser) *http.Request {
		r := httptest.NewRequest(http.MethodGet, link, nil)
		return r.WithContext(user.Context(r.Context()))
	}
	if _, err := endpoint.URLAnswer(page(testkit.NewFakeUser("eve"))); !errors.Is(err, failure.CodePermissionMissing) {
		t.Fatal("another user", err)
	}
	answer, err := endpoint.URLAnswer(page(testkit.NewFakeUser("ada")))
	if err != nil {
		t.Fatal(err)
	}
	if err := answer.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	if other, _ := endpoint.AskURL(ctx, toolCall(t, "ada", `{"a":2}`), q); other.Answered {
		t.Fatal("other arguments")
	}
	if again, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{"b":2, "a":1}`), q); err != nil || !again.Answered {
		t.Fatal("the answer is missing", err)
	}
	if third, _ := endpoint.AskURL(ctx, toolCall(t, "ada", `{"a":1,"b":2}`), q); third.Answered {
		t.Fatal("an answer counts once")
	}
	for _, path := range []string{"https://evil.com/x", "//evil.com", `/\evil.com`, "x"} {
		if _, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{}`), policy.ZitadelURLQuestion{Path: path, Message: "m"}); err == nil {
			t.Error(path)
		}
	}
	for _, bad := range []policy.ZitadelURLQuestion{
		{Path: "/connect/google", Message: ""},
		{Path: "/connect/google", Message: "m", TTL: 3601 * time.Second},
	} {
		if _, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{}`), bad); err == nil {
			t.Error(bad)
		}
	}
}

func TestAskConsent(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil },
		policy.WithResourceURL("https://mcp.example.com/mcp"), policy.WithConsentOrigins("https://consent.example.com"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil },
		policy.WithResourceURL("https://mcp.example.com/mcp"), policy.WithConsentOrigins("https://consent.example.com/path")); err == nil {
		t.Fatal("a consent origin with a path is accepted")
	}
	if _, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil },
		policy.WithResourceURL("https://mcp.example.com/mcp"), policy.WithConsentOrigins("http://consent.example.com")); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal("a consent origin that is not https is accepted", err)
	}
	urlMode := mcp.Meta{mcp.MetaKeyClientCapabilities: map[string]any{"elicitation": map[string]any{"url": map[string]any{}}}}
	consent := func(link string) *failure.ZitadelAuthError {
		e := failure.New(failure.CodeServerRefused)
		e.ConsentURL, _ = url.Parse(link)
		return e
	}
	call := func(meta mcp.Meta) *mcp.CallToolRequest {
		req := toolCall(t, "ada", `{"a":1}`)
		req.Params.Meta = meta
		return req
	}
	ctx := context.Background()
	state, err := endpoint.AskConsent(ctx, call(urlMode), consent("https://consent.example.com/consent?id=1"))
	if err != nil || state.Answered {
		t.Fatal(err)
	}
	elicit, ok := state.Result().InputRequests["url"].(*mcp.ElicitParams)
	if !ok || elicit.Mode != "url" || elicit.URL != "https://consent.example.com/consent?id=1" {
		t.Fatal("the consent link is not offered in URL mode", state.Result())
	}
	for name, link := range map[string]string{
		"another origin":    "https://evil.example.com/consent",
		"plain http":        "http://consent.example.com/consent",
		"user and password": "https://user:secret@consent.example.com/consent",
	} {
		if _, err := endpoint.AskConsent(ctx, call(urlMode), consent(link)); !errors.Is(err, failure.CodeServerRefused) {
			t.Error(name, err)
		}
	}
	text, err := endpoint.AskConsent(ctx, call(nil), consent("https://consent.example.com/consent"))
	if err != nil || !text.Result().IsError {
		t.Fatal("a client without URL mode gets an error text", err)
	}
	if got := text.Result().Content[0].(*mcp.TextContent).Text; strings.Contains(got, "consent.example.com") {
		t.Error("the text holds the link", got)
	}
	plain := failure.New(failure.CodeServerRefused)
	if _, err := endpoint.AskConsent(ctx, call(urlMode), plain); !errors.Is(err, plain) {
		t.Fatal("an error without a consent link is not returned", err)
	}
	anonymous := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "connect", Meta: urlMode}}
	if _, err := endpoint.AskConsent(ctx, anonymous, consent("https://consent.example.com/consent")); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal("a call without a caller", err)
	}
}
