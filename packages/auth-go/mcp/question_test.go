package mcpauth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/jose"
	mcpauth "go.zitadel.com/auth/mcp"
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

func TestAskURL(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	gate, err := mcpauth.Serve(a, func(*http.Request) *mcp.Server { return nil }, mcpauth.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	q := mcpauth.ZitadelURLQuestion{Path: "/connect/google", Message: "Connect."}
	ctx := context.Background()
	first, err := gate.AskURL(ctx, toolCall(t, "ada", `{"a":1,"b":2}`), q)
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
	if _, err := gate.URLAnswer(page(testkit.NewFakeUser("eve"))); !errors.Is(err, failure.CodePermissionMissing) {
		t.Fatal("another user", err)
	}
	answer, err := gate.URLAnswer(page(testkit.NewFakeUser("ada")))
	if err != nil {
		t.Fatal(err)
	}
	if err := answer.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	if other, _ := gate.AskURL(ctx, toolCall(t, "ada", `{"a":2}`), q); other.Answered {
		t.Fatal("other arguments")
	}
	if again, err := gate.AskURL(ctx, toolCall(t, "ada", `{"b":2, "a":1}`), q); err != nil || !again.Answered {
		t.Fatal("the answer is missing", err)
	}
	if third, _ := gate.AskURL(ctx, toolCall(t, "ada", `{"a":1,"b":2}`), q); third.Answered {
		t.Fatal("an answer counts once")
	}
	for _, path := range []string{"https://evil.com/x", "//evil.com", `/\evil.com`, "x"} {
		if _, err := gate.AskURL(ctx, toolCall(t, "ada", `{}`), mcpauth.ZitadelURLQuestion{Path: path, Message: "m"}); err == nil {
			t.Error(path)
		}
	}
}
