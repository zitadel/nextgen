// Package cphttp carries the calls a cell makes to the platform over HTTP
// (ADR 103 §3, §7): on the platform, [PlatformHandler] serves /_cp/v1, the
// join unsigned and every other call behind [Verified], which checks the
// call's signed assertion; on a cell, [Client] asks /_cp/v1/authorize as a
// [cell.PlatformAuthority], [Join] enrolls the cell, [RotateKey] adds a newer
// key and [NewSignedClient] signs what it sends.
//
// The wire is JSON of the internal/cell types. A refusal is 401 with the
// error envelope's code; any other failure is the platform's fault, which the
// client never turns into a refusal (internal/AGENTS.md, Errors): it is
// platform.unavailable, 503 with Retry-After. [Handler] alone serves
// /_cp/v1/authorize unsigned, for tests. A platform's built-in cell asks it
// through [InMemoryTransport], signed as a remote cell asks.
//
// A [Client] made [WithCache] keeps the platform's answers as ADR 103 §6
// says (cache.go), and its calls for the claim, a project's summary and
// deletion and the events of platform people (calls.go) are what the cell's
// outbox sends.
package cphttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// maxBody bounds what either side reads of the other's body.
const maxBody = 1 << 20

// codeRefused is the error code of the platform's "no".
const codeRefused = "auth.unauthenticated"

// errorBody is the envelope of a failed question.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Details are the refusal's details, for a refusal that has some the
	// cell passes on (a claim's 409 names the team that holds the project).
	Details json.RawMessage `json:"details,omitempty"`
}

// Handler serves POST /_cp/v1/authorize with authority's answers.
func Handler(authority cell.PlatformAuthority) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+cell.PathAuthorize, authorizeHandler{authority: authority})
	return mux
}

type authorizeHandler struct {
	authority cell.PlatformAuthority
}

func (h authorizeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req cell.AuthorizeRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || req.Credential == "" {
		writeError(w, http.StatusBadRequest, "req.invalid", "the question is not an authorize request")
		return
	}
	if req.Endpoint != cell.EndpointAPI && req.Endpoint != cell.EndpointMCP {
		writeError(w, http.StatusBadRequest, "req.invalid", "the endpoint is neither api nor mcp")
		return
	}
	answer, err := h.authority.Authorize(r.Context(), req)
	switch {
	case errors.Is(err, cell.ErrRefused):
		writeError(w, http.StatusUnauthorized, codeRefused, "the platform refused the credential")
		return
	case err != nil:
		status, code := http.StatusInternalServerError, domain.ErrInternal(nil).Code
		if e, ok := errors.AsType[domain.Error](err); ok && e.Code == domain.ErrUnavailable().Code {
			status, code = http.StatusServiceUnavailable, e.Code
		}
		writeError(w, status, code, "the platform could not answer")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(answer)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorBody{Code: code, Message: message})
}

// Client asks a platform at baseURL over HTTP.
type Client struct {
	baseURL string
	http    *http.Client
	// timeout bounds every question to the platform (ADR 103 §6: 800 ms).
	timeout time.Duration
	// now is the clock the cache reads; time.Now by default.
	now func() time.Time
	// cache keeps answers; nil asks the platform every time.
	cache *answerCache
	// state is the platform's last answer about the cell itself.
	state cellState
}

// Option configures a [Client].
type Option func(*Client)

// WithCache keeps the platform's answers as ADR 103 §6 says: an answer for
// [AnswerFor], a refusal for [RefusalFor], an error never; and, for a read
// ([cell.IsReadOnly]) the platform cannot answer, an answer at most
// [StaleFor] old.
func WithCache() Option {
	return func(c *Client) { c.cache = newAnswerCache() }
}

// WithClock sets the clock the cache reads, for tests.
func WithClock(now func() time.Time) Option {
	return func(c *Client) { c.now = now }
}

// WithTimeout sets how long a question may take; [AskWithin] by default.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.timeout = d }
}

// NewClient asks the platform at baseURL (scheme and host, no path) with
// httpClient, http.DefaultClient when nil. A cell passes a
// [NewSignedClient].
func NewClient(baseURL string, httpClient *http.Client, opts ...Option) *Client {
	if httpClient == nil {
		//egress:allow operator-configured platform URL a cell asks, not user-injectable (ADR 061, ADR 103)
		httpClient = http.DefaultClient
	}
	c := &Client{baseURL: strings.TrimSuffix(baseURL, "/"), http: httpClient, timeout: AskWithin, now: time.Now}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

var _ cell.PlatformAuthority = (*Client)(nil)

// Authorize implements [cell.PlatformAuthority]. Only a 401 is a refusal
// (cell.ErrRefused); a platform that does not answer within the timeout, or
// answers anything else, is unavailable (domain.ErrPlatformUnavailable, 503),
// never a refusal. With [WithCache] it answers from the cache first.
func (c *Client) Authorize(ctx context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	if c.cache == nil {
		return c.ask(ctx, req)
	}
	return c.cachedAuthorize(ctx, req)
}

// ask asks the platform once.
func (c *Client) ask(ctx context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	status, raw, err := c.send(ctx, cell.PathAuthorize, req)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		var answer cell.Answer
		if err := json.Unmarshal(raw, &answer); err != nil {
			return nil, unavailable(fmt.Errorf("decode the answer: %w", err))
		}
		return &answer, nil
	case http.StatusUnauthorized:
		var e errorBody
		if json.Unmarshal(raw, &e) == nil && e.Code == codeRefused {
			return nil, fmt.Errorf("%w (%s)", cell.ErrRefused, e.Message)
		}
	}
	return nil, unavailable(fmt.Errorf("the platform answered %d", status))
}

// send posts v as JSON to path and reads the answer. A platform that cannot
// be reached, or whose answer cannot be read, is unavailable.
func (c *Client) send(ctx context.Context, path string, v any) (int, []byte, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return 0, nil, domain.ErrInternal(err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, domain.ErrInternal(err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return 0, nil, unavailable(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, unavailable(err)
	}
	return resp.StatusCode, raw, nil
}

// unavailable is a platform that could not answer.
func unavailable(err error) error {
	return domain.ErrPlatformUnavailable().WithParent(fmt.Errorf("cphttp: ask the platform: %w", err))
}

// forwardedHeaders are the headers of a client's request [Client.Forward]
// sends on: what the platform's API reads of a request served with a
// bearer. Cookies, the CSRF token and every X-Zitadel-* header stay behind.
var forwardedHeaders = []string{
	"Authorization", "Content-Type", "Accept", "Accept-Language", "Idempotency-Key", "User-Agent",
	"Traceparent", "Tracestate",
}

// Forward sends r, an API request of the platform's that the cell took for
// a secret only it can open, to the platform at r's path and query, with
// body (r's, read) and vouch, the cell's [cell.Vouch] as the
// [cell.VouchHeader] carries it, both signed by the cell's assertion (ADR
// 103 §5). The answer is the platform's, for the caller to copy back and
// close. A platform that cannot be reached is unavailable (503).
func (c *Client) Forward(ctx context.Context, r *http.Request, body []byte, vouch string) (*http.Response, error) {
	out, err := http.NewRequestWithContext(ctx, r.Method, c.baseURL+r.URL.RequestURI(), bytes.NewReader(body))
	if err != nil {
		return nil, domain.ErrInternal(err)
	}
	for _, name := range forwardedHeaders {
		for _, v := range r.Header.Values(name) {
			out.Header.Add(name, v)
		}
	}
	out.Header.Set(cell.VouchHeader, vouch)
	resp, err := c.http.Do(out)
	if err != nil {
		return nil, unavailable(err)
	}
	return resp, nil
}
