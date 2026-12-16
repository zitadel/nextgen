// Package cphttp carries the calls a cell makes to the platform over HTTP
// (ADR 103 §3, §7): on the platform, [PlatformHandler] serves /_cp/v1, the
// join unsigned and every other call behind [Verified], which checks the
// call's signed assertion; on a cell, [Client] asks /_cp/v1/authorize as a
// [cell.PlatformAuthority], [Join] enrolls the cell, [RotateKey] adds a newer
// key and [NewSignedClient] signs what it sends.
//
// The wire is JSON of the internal/cell types. A refusal is 401 with the
// error envelope's code; any other failure is the platform's fault, which the
// client never turns into a refusal (internal/AGENTS.md, Errors). [Handler]
// alone serves /_cp/v1/authorize unsigned, for tests and the in-memory
// transport. Caching and outage behaviour (ADR 103 §6) come later, in this
// package.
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
}

// NewClient asks the platform at baseURL (scheme and host, no path) with
// httpClient, http.DefaultClient when nil.
func NewClient(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		//egress:allow operator-configured platform URL a cell asks, not user-injectable (ADR 061, ADR 103)
		httpClient = http.DefaultClient
	}
	return &Client{baseURL: strings.TrimSuffix(baseURL, "/"), http: httpClient}
}

var _ cell.PlatformAuthority = (*Client)(nil)

// Authorize implements [cell.PlatformAuthority]. Only a 401 is a refusal
// (cell.ErrRefused); a platform that does not answer, or answers anything
// else, is unavailable (domain.ErrUnavailable, 503), never a refusal.
func (c *Client) Authorize(ctx context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, domain.ErrInternal(err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+cell.PathAuthorize, bytes.NewReader(body))
	if err != nil {
		return nil, domain.ErrInternal(err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, unavailable(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, unavailable(err)
	}
	switch resp.StatusCode {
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
	return nil, unavailable(fmt.Errorf("the platform answered %d", resp.StatusCode))
}

// unavailable is a platform that could not answer.
func unavailable(err error) error {
	return domain.ErrUnavailable().WithParent(fmt.Errorf("cphttp: ask the platform: %w", err))
}
