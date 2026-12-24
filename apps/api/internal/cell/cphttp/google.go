package cphttp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// PlatformAuthGoogle is the cell.platform_auth (NEXTGEN_CELL_PLATFORM_AUTH)
// of a cell on Google Cloud Run whose platform is a Cloud Run service that
// only lets in callers it trusts: every request to the platform carries a
// Google ID token of the cell's service account, for the platform's URL.
const PlatformAuthGoogle = "google"

// ServerlessAuthorizationHeader is where Cloud Run takes the caller's ID
// token when Authorization carries the application's own credential. Cloud
// Run checks the token and removes the header, so the platform never sees
// it; Authorization and the cell's assertion pass through as sent.
const ServerlessAuthorizationHeader = "X-Serverless-Authorization"

// PlatformTransport is what a cell sends its requests to the platform at
// platformURL through, for auth (cell.platform_auth): base itself for none,
// with a Google ID token for PlatformAuthGoogle. It sits under the cell's
// assertion (NewSignedClient), which signs the method, path and body, not
// this header.
func PlatformTransport(auth, platformURL string, base http.RoundTripper) (http.RoundTripper, error) {
	switch auth {
	case "":
		return base, nil
	case PlatformAuthGoogle:
		return NewGoogleIDTokenTransport(platformURL, base), nil
	}
	return nil, fmt.Errorf("cell.platform_auth (NEXTGEN_CELL_PLATFORM_AUTH) %q is not supported: leave it empty, or %q", auth, PlatformAuthGoogle)
}

// metadataHost is the metadata server's host on Google Cloud, which
// GCE_METADATA_HOST replaces, as in Google's own client libraries.
const metadataHost = "metadata.google.internal"

// idTokenTimeout bounds one request for an ID token. It is no caller's
// deadline: several callers wait for the same request, each until its own.
const idTokenTimeout = 10 * time.Second

// idTokenEarly is how long before its expiry an ID token is replaced.
const idTokenEarly = 5 * time.Minute

// GoogleIDTokenTransport sets ServerlessAuthorizationHeader on every
// request: a Google ID token for Audience, from the metadata server of the
// instance it runs on, kept until shortly before it expires.
type GoogleIDTokenTransport struct {
	Audience string
	// Base sends the requests; http.DefaultTransport when nil.
	Base http.RoundTripper
	// Metadata is the metadata server's base URL; from GCE_METADATA_HOST,
	// else Google's, when empty.
	Metadata string
	// Now is the clock; time.Now when nil.
	Now func() time.Time

	// refresh is the one request to the metadata server under way, which
	// every caller without a good token waits for.
	refresh singleflight.Group
	mu      sync.Mutex
	token   string
	expires time.Time
}

// NewGoogleIDTokenTransport is a GoogleIDTokenTransport for audience,
// which Cloud Run takes as the called service's URL.
func NewGoogleIDTokenTransport(audience string, base http.RoundTripper) *GoogleIDTokenTransport {
	return &GoogleIDTokenTransport{Audience: strings.TrimSuffix(audience, "/"), Base: base}
}

// RoundTrip sends req with an ID token, leaving req itself unchanged.
func (t *GoogleIDTokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	token, err := t.idToken(req.Context())
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	out := req.Clone(req.Context())
	out.Header.Set(ServerlessAuthorizationHeader, "Bearer "+token)
	return t.base().RoundTrip(out)
}

func (t *GoogleIDTokenTransport) base() http.RoundTripper {
	if t.Base != nil {
		return t.Base
	}
	//egress:allow operator-configured platform URL a cell calls, not user-injectable (ADR 061, ADR 103)
	return http.DefaultTransport
}

func (t *GoogleIDTokenTransport) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// idToken is the kept token while it is good for idTokenEarly more, else a
// new one from the metadata server. Callers share the request for a new one,
// and each stops waiting when its ctx ends; the request goes on for the
// others and for the next call.
func (t *GoogleIDTokenTransport) idToken(ctx context.Context) (string, error) {
	if token, ok := t.kept(); ok {
		return token, nil
	}
	refreshed := t.refresh.DoChan("", func() (any, error) {
		// Another caller's request may have ended since this one looked.
		if token, ok := t.kept(); ok {
			return token, nil
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), idTokenTimeout)
		defer cancel()
		token, expires, err := t.fetch(ctx)
		if err != nil {
			return "", err
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		t.token, t.expires = token, expires
		return token, nil
	})
	select {
	case result := <-refreshed:
		if result.Err != nil {
			return "", result.Err
		}
		return result.Val.(string), nil
	case <-ctx.Done():
		return "", fmt.Errorf("cphttp: an ID token for the platform: %w", context.Cause(ctx))
	}
}

// kept is the kept token, while it is good for idTokenEarly more.
func (t *GoogleIDTokenTransport) kept() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.token, t.token != "" && t.now().Add(idTokenEarly).Before(t.expires)
}

// fetch asks the metadata server for an ID token of the instance's service
// account for the audience, and reads its expiry from the token's claims,
// which the metadata server vouches for.
func (t *GoogleIDTokenTransport) fetch(ctx context.Context) (string, time.Time, error) {
	base := t.Metadata
	if base == "" {
		host := os.Getenv("GCE_METADATA_HOST")
		if host == "" {
			host = metadataHost
		}
		base = "http://" + host
	}
	q := url.Values{"audience": {t.Audience}, "format": {"full"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/computeMetadata/v1/instance/service-accounts/default/identity?"+q.Encode(), nil)
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	//egress:allow the instance's own metadata server, not user-injectable (ADR 061)
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("cphttp: an ID token for the platform: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<10))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("cphttp: an ID token for the platform: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return "", time.Time{}, fmt.Errorf("cphttp: the metadata server answered %d to an ID token for the platform: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	token := strings.TrimSpace(string(raw))
	expires, err := tokenExpiry(token)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("cphttp: the metadata server's ID token: %w", err)
	}
	return token, expires, nil
}

// tokenExpiry is a JWT's exp, read without checking its signature.
func tokenExpiry(token string) (time.Time, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}, errors.New("not a JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, fmt.Errorf("the payload: %w", err)
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp == 0 {
		return time.Time{}, errors.New("no exp")
	}
	return time.Unix(claims.Exp, 0), nil
}
