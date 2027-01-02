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
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/testkit"
)

var urlModeMeta = mcp.Meta{mcp.MetaKeyClientCapabilities: map[string]any{"elicitation": map[string]any{"url": map[string]any{}}}}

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

func callWithMeta(t *testing.T, meta mcp.Meta) *mcp.CallToolRequest {
	t.Helper()
	req := toolCall(t, "ada", `{"a":1}`)
	req.Params.Meta = meta
	return req
}

func consentError(link string) *failure.ZitadelAuthError {
	e := failure.New(failure.CodeServerRefused)
	e.ConsentURL, _ = url.Parse(link)
	return e
}

func TestKeepsTheAnswerOfOneIssuerFromAnsweringTheOther(t *testing.T) {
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

func TestAsksWithALinkAndTakesTheAnswerOfThatUserOnce(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	q := policy.ZitadelURLQuestion{Path: "/connect/google", Message: "Connect first."}
	ctx := context.Background()
	asked, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{}`), q)
	if err != nil || asked.Answered {
		t.Fatal(err)
	}
	link := asked.Result().InputRequests["url"].(*mcp.ElicitParams).URL
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "mcp.example.com" || u.Path != "/connect/google" || u.Query().Get("question") == "" {
		t.Fatal(link, err)
	}
	r := httptest.NewRequest(http.MethodGet, link, nil)
	answer, err := endpoint.URLAnswer(r.WithContext(testkit.NewFakeUser("ada").Context(r.Context())))
	if err != nil {
		t.Fatal(err)
	}
	if err := answer.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	if again, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{}`), q); err != nil || !again.Answered {
		t.Fatal("the answer is missing", err)
	}
	if third, _ := endpoint.AskURL(ctx, toolCall(t, "ada", `{}`), q); third.Answered {
		t.Fatal("an answer counts once")
	}
}

func TestAskURLKeepsTheArgumentsOfTheQuestion(t *testing.T) {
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
	r := httptest.NewRequest(http.MethodGet, link, nil)
	answer, err := endpoint.URLAnswer(r.WithContext(testkit.NewFakeUser("ada").Context(r.Context())))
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
}

func TestRefusesAnotherUserAChangedLinkAndAnOldQuestion(t *testing.T) {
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
	open := func(address string, user testkit.ZitadelFakeUser) error {
		r := httptest.NewRequest(http.MethodGet, address, nil)
		_, err := endpoint.URLAnswer(r.WithContext(user.Context(r.Context())))
		return err
	}
	if err := open(link, testkit.NewFakeUser("eve")); !errors.Is(err, failure.CodePermissionMissing) {
		t.Fatal("another user", err)
	}
	if err := open(link+"x", testkit.NewFakeUser("ada")); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Fatal("a changed link", err)
	}
	clock.Advance(601 * time.Second)
	if err := open(link, testkit.NewFakeUser("ada")); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Fatal("an old question", err)
	}
}

func TestRefusesQuestion(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, q := range []policy.ZitadelURLQuestion{
		{Path: "https://evil.example/x", Message: "Connect."},
		{Path: "//evil.example/x", Message: "Connect."},
		{Path: "/connect/google", Message: ""},
		{Path: "/connect/google", Message: "Connect.", TTL: 3601 * time.Second},
		{Path: "/\\evil.example", Message: "Connect."},
		{Path: "x", Message: "Connect."},
	} {
		if _, err := endpoint.AskURL(ctx, toolCall(t, "ada", `{}`), q); err == nil {
			t.Error(q)
		}
	}
}

func TestOffersTheConsentPageOfTheLoginServerAsALink(t *testing.T) {
	t.Parallel()
	cfg := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config()
	cfg.Issuer = identifier.ZitadelIssuer("https://id.example.com")
	a, err := auth.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	state, err := endpoint.AskConsent(context.Background(), callWithMeta(t, urlModeMeta), consentError("https://id.example.com/consent?r=1"))
	if err != nil || state.Answered {
		t.Fatal(err)
	}
	elicit, ok := state.Result().InputRequests["url"].(*mcp.ElicitParams)
	if !ok || elicit.Mode != "url" || elicit.URL != "https://id.example.com/consent?r=1" {
		t.Fatal("the consent link is not offered in URL mode", state.Result())
	}
}

func TestOffersALinkOnAListedConsentOrigin(t *testing.T) {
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
	state, err := endpoint.AskConsent(context.Background(), callWithMeta(t, urlModeMeta), consentError("https://consent.example.com/page"))
	if err != nil || state.Answered {
		t.Fatal(err)
	}
	elicit, ok := state.Result().InputRequests["url"].(*mcp.ElicitParams)
	if !ok || elicit.URL != "https://consent.example.com/page" {
		t.Fatal("the consent link on the listed origin is not offered", state.Result())
	}
}

func TestRefusesTheLink(t *testing.T) {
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
	for _, link := range []string{
		"https://other.example.com/consent",
		"http://consent.example.com/page",
		"https://user:pass@consent.example.com/page",
	} {
		if _, err := endpoint.AskConsent(context.Background(), callWithMeta(t, urlModeMeta), consentError(link)); !errors.Is(err, failure.CodeServerRefused) {
			t.Error(link, err)
		}
	}
}

func TestGivesTheTextWithoutALinkToAClientThatCannotOpenOne(t *testing.T) {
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
	text, err := endpoint.AskConsent(context.Background(), callWithMeta(t, nil), consentError("https://consent.example.com/page"))
	if err != nil || !text.Result().IsError {
		t.Fatal("a client without URL mode gets an error text", err)
	}
	if got := text.Result().Content[0].(*mcp.TextContent).Text; strings.Contains(got, "https://") {
		t.Error("the text holds the link", got)
	}
}

func TestRefusesAConsentOriginThatIsNotAnHTTPSOrigin(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil },
		policy.WithResourceURL("https://mcp.example.com/mcp"), policy.WithConsentOrigins("http://consent.example.com")); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal("a consent origin that is not https is accepted", err)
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
	ctx := context.Background()
	plain := failure.New(failure.CodeServerRefused)
	if _, err := endpoint.AskConsent(ctx, callWithMeta(t, urlModeMeta), plain); !errors.Is(err, plain) {
		t.Fatal("an error without a consent link is not returned", err)
	}
	anonymous := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "connect", Meta: urlModeMeta}}
	if _, err := endpoint.AskConsent(ctx, anonymous, consentError("https://consent.example.com/consent")); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal("a call without a caller", err)
	}
}
