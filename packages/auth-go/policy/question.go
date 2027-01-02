package policy

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/session"
)

const (
	questionPurpose = "mcp-question"
	questionDefault = 10 * time.Minute
	questionMaximum = time.Hour
)

// ZitadelURLQuestion sends the user to a page of the MCP server during a tool
// call.
type ZitadelURLQuestion struct {
	// Path is a path on the origin of the MCP server.
	Path    string
	Message string
	// TTL is how long the question stays open. The default is ten minutes.
	TTL time.Duration
}

// ZitadelURLQuestionState is the state of a question in one tool call.
type ZitadelURLQuestionState struct {
	Answered bool
	result   *mcp.CallToolResult
}

// Result is what the tool returns while the question has no answer.
func (s ZitadelURLQuestionState) Result() *mcp.CallToolResult { return s.result }

type question struct {
	Key     string `json:"key"`
	User    string `json:"user"`
	Expires int64  `json:"expires"`
}

func (g *ZitadelMCPEndpoint) questionSealer() (credential.ZitadelSealer, error) {
	return credential.NewSealer(g.auth.Config().Secrets)
}

// AskURL asks the user of the call to do something on a page. The question is
// bound to the user, the tool and its arguments, so the retry of the same call
// finds the answer. An answer counts once.
func (g *ZitadelMCPEndpoint) AskURL(ctx context.Context, req *mcp.CallToolRequest, q ZitadelURLQuestion) (ZitadelURLQuestionState, error) {
	var state ZitadelURLQuestionState
	caller, ok := CallerFrom(req)
	if !ok {
		return state, failure.New(failure.CodeLoginRequired)
	}
	if q.TTL == 0 {
		q.TTL = questionDefault
	}
	page, err := url.Parse(q.Path)
	if err != nil || q.Message == "" || q.TTL < 0 || q.TTL > questionMaximum ||
		!strings.HasPrefix(q.Path, "/") || strings.HasPrefix(q.Path, "//") || strings.Contains(q.Path, `\`) ||
		page.Scheme != "" || page.Host != "" {
		return state, fail.ConfigInvalid("question")
	}
	sealer, err := g.questionSealer()
	if err != nil {
		return state, err
	}
	// The order and spacing of the arguments must not matter.
	var arguments any
	if len(req.Params.Arguments) > 0 {
		if err := json.Unmarshal(req.Params.Arguments, &arguments); err != nil {
			return state, fail.ConfigInvalid("arguments")
		}
	}
	bound, err := json.Marshal([]any{string(g.auth.Config().Issuer), caller.ID(), req.Params.Name, arguments, q.Path})
	if err != nil {
		return state, err
	}
	sum := sha256.Sum256(bound)
	name := "zitadel:mcp:question:" + hex.EncodeToString(sum[:])
	cache := bridge.Internals(g.auth).Services.Cache
	answer, answered, err := cache.Get(ctx, name+":answered")
	if err != nil {
		return state, err
	}
	if answered {
		// Only one of two retries at the same time uses the answer.
		once, err := cache.AddIfAbsent(ctx, name+":used:"+string(answer), questionMaximum)
		if err != nil {
			return state, err
		}
		if once {
			state.Answered = true
			return state, nil
		}
	}
	expires := bridge.Internals(g.auth).Services.Clock().Add(q.TTL)
	raw, err := json.Marshal(question{Key: name, User: string(caller.ID()), Expires: expires.Unix()})
	if err != nil {
		return state, err
	}
	sealed, err := sealer.Seal(questionPurpose, raw)
	if err != nil {
		return state, err
	}
	page.Scheme, page.Host = g.address.Scheme, g.address.Host
	query := page.Query()
	query.Set("question", sealed)
	page.RawQuery = query.Encode()
	id := hex.EncodeToString(sum[:16])
	state.result = &mcp.CallToolResult{
		InputRequests: mcp.InputRequestMap{"url": &mcp.ElicitParams{Mode: "url", Message: q.Message, URL: page.String(), ElicitationID: id}},
		RequestState:  id,
	}
	return state, nil
}

// AskConsent asks the user of the call to give consent on the page that the
// consent_required error names. The link must be https on the origin of the login
// server or on an origin of WithConsentOrigins, and it is never fetched. A client
// without URL mode gets the text without the link. Retrying the call after consent
// works. The consent page of the login server must check that it is the same user.
// An error without a consent link is returned as it is.
func (g *ZitadelMCPEndpoint) AskConsent(ctx context.Context, req *mcp.CallToolRequest, err error) (ZitadelURLQuestionState, error) {
	var state ZitadelURLQuestionState
	var authErr *failure.ZitadelAuthError
	if !errors.As(err, &authErr) || authErr.ConsentURL == nil {
		return state, err
	}
	caller, ok := CallerFrom(req)
	if !ok {
		return state, failure.New(failure.CodeLoginRequired)
	}
	link := authErr.ConsentURL
	if origin := consentOrigin(link); origin == "" || !slices.Contains(g.consentOrigins(), origin) {
		return state, failure.New(failure.CodeServerRefused)
	}
	if !opensURL(req) {
		state.result = &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: "Give consent in your browser, then try again."}},
			IsError: true,
		}
		return state, nil
	}
	var arguments any
	if len(req.Params.Arguments) > 0 {
		if err := json.Unmarshal(req.Params.Arguments, &arguments); err != nil {
			return state, fail.ConfigInvalid("arguments")
		}
	}
	bound, err := json.Marshal([]any{string(g.auth.Config().Issuer), string(caller.ID()), req.Params.Name, arguments, link.String()})
	if err != nil {
		return state, err
	}
	sum := sha256.Sum256(bound)
	state.result = &mcp.CallToolResult{
		InputRequests: mcp.InputRequestMap{"url": &mcp.ElicitParams{Mode: "url", Message: "Give consent to continue, then try again.", URL: link.String(), ElicitationID: hex.EncodeToString(sum[:16])}},
		RequestState:  hex.EncodeToString(sum[:16]),
	}
	return state, nil
}

// opensURL says whether the client of the call can open a link in URL mode.
func opensURL(req *mcp.CallToolRequest) bool {
	caps := req.ClientCapabilities()
	return caps != nil && caps.Elicitation != nil && caps.Elicitation.URL != nil
}

// consentOrigin is the origin of an https address without credentials, or "".
// The default port is left out, as in the origin of a browser.
func consentOrigin(u *url.URL) string {
	if u == nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return "https://" + strings.TrimSuffix(strings.ToLower(u.Host), ":443")
}

// consentOrigins are the origins whose consent pages AskConsent may link to.
func (g *ZitadelMCPEndpoint) consentOrigins() []string {
	issuer, _ := url.Parse(string(g.auth.Config().Issuer))
	return append([]string{consentOrigin(issuer)}, g.options.consentOrigins...)
}

// ZitadelURLAnswer is a question that its own user opened.
type ZitadelURLAnswer struct {
	endpoint *ZitadelMCPEndpoint
	q        question
}

// Complete marks the question as done.
func (a ZitadelURLAnswer) Complete(ctx context.Context) error {
	life := time.Unix(a.q.Expires, 0).Sub(bridge.Internals(a.endpoint.auth).Services.Clock())
	if life <= 0 {
		return failure.New(failure.CodeCallbackInvalid)
	}
	return bridge.Internals(a.endpoint.auth).Services.Cache.Put(ctx, a.q.Key+":answered", []byte(rand.Text()), life)
}

// URLAnswer reads the question of the page request. The request must carry the
// web session of the user who was asked, so mount the page behind the login
// guard.
func (g *ZitadelMCPEndpoint) URLAnswer(r *http.Request) (ZitadelURLAnswer, error) {
	invalid := failure.New(failure.CodeCallbackInvalid)
	sealer, err := g.questionSealer()
	if err != nil {
		return ZitadelURLAnswer{}, err
	}
	raw, err := sealer.Open(questionPurpose, r.URL.Query().Get("question"))
	if err != nil {
		return ZitadelURLAnswer{}, invalid
	}
	var q question
	if json.Unmarshal(raw, &q) != nil || bridge.Internals(g.auth).Services.Clock().Unix() >= q.Expires {
		return ZitadelURLAnswer{}, invalid
	}
	s, ok := session.From(r.Context())
	if !ok {
		return ZitadelURLAnswer{}, failure.New(failure.CodeLoginRequired)
	}
	if string(s.UserID) != q.User {
		return ZitadelURLAnswer{}, failure.New(failure.CodePermissionMissing)
	}
	return ZitadelURLAnswer{endpoint: g, q: q}, nil
}
