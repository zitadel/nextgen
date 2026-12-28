package grant_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"encoding/json"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
)

func client(t *testing.T, h http.HandlerFunc) (*grant.ZitadelTokenClient, port.ZitadelServices) {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	at := func(path string) *url.URL {
		u, _ := url.Parse(s.URL + path)
		return u
	}
	services := port.ZitadelServices{HTTPClient: s.Client()}.WithDefaults()
	source := func(context.Context) (metadata.ZitadelServerMetadata, error) {
		return metadata.ZitadelServerMetadata{Issuer: "https://id", TokenEndpoint: at("/token"), RevocationEndpoint: at("/revoke")}, nil
	}
	return grant.NewTokenClient(services, source, credential.NewPublicCredential(), "app"), services
}

func answer(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprint(w, body)
}

func TestSend(t *testing.T) {
	t.Parallel()
	c, _ := client(t, func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("client_id") != "app" || r.PostFormValue("grant_type") != "client_credentials" || r.PostFormValue("scope") != "a b" {
			answer(w, 400, `{"error":"invalid_request"}`)
			return
		}
		answer(w, 200, `{"access_token":"at","token_type":"bearer","expires_in":60,"scope":"a b"}`)
	})
	set, err := c.Send(t.Context(), grant.ZitadelServiceGrant{Scopes: []identifier.ZitadelScope{"a", "b"}})
	if err != nil || set.AccessToken.Reveal() != "at" || set.ExpiresAt.IsZero() || len(set.Scopes) != 2 {
		t.Fatal(set, err)
	}
}

func TestSendNeedsAClientID(t *testing.T) {
	t.Parallel()
	c := grant.NewTokenClient(port.ZitadelServices{}.WithDefaults(), func(context.Context) (metadata.ZitadelServerMetadata, error) {
		return metadata.ZitadelServerMetadata{}, errors.New("no server")
	}, credential.NewPublicCredential(), "")
	if _, err := c.Send(t.Context(), grant.ZitadelServiceGrant{}); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error(err)
	}
}

func TestSendRefusals(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]error{
		`{"access_token":"at","token_type":"DPoP"}`: failure.CodeTokenInvalid,
		`{"token_type":"Bearer"}`:                   failure.CodeTokenInvalid,
	} {
		c, _ := client(t, func(w http.ResponseWriter, _ *http.Request) { answer(w, 200, body) })
		if _, err := c.Send(t.Context(), grant.ZitadelServiceGrant{}); !errors.Is(err, want) {
			t.Error(body, err)
		}
	}
}

func TestRevoke(t *testing.T) {
	t.Parallel()
	c, _ := client(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/revoke" || r.PostFormValue("token") != "rt" {
			answer(w, 400, `{"error":"invalid_request"}`)
		}
	})
	token, _ := credential.NewRefreshToken("rt")
	if err := grant.NewRevocation(c).Revoke(t.Context(), token); err != nil {
		t.Fatal(err)
	}
}

func renewer(t *testing.T, h http.HandlerFunc) *grant.ZitadelTokenRenewer {
	t.Helper()
	c, services := client(t, h)
	secret, _ := credential.NewSecret(strings.Repeat("s", 32))
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	return grant.NewTokenRenewer(c, sealer, services)
}

func TestRenewOnceForParallelCallers(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	r := renewer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		answer(w, 200, `{"access_token":"new","token_type":"Bearer","refresh_token":"next"}`)
	})
	old, _ := credential.NewRefreshToken("old")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			set, err := r.Renew(context.Background(), grant.ZitadelRefreshGrant{RefreshToken: old})
			if err != nil || set.RefreshToken.Reveal() != "next" {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
}

func TestRenewRefused(t *testing.T) {
	t.Parallel()
	old, _ := credential.NewRefreshToken("old")
	for _, code := range []string{"invalid_grant", "invalid_request"} {
		r := renewer(t, func(w http.ResponseWriter, _ *http.Request) { answer(w, 400, `{"error":"`+code+`"}`) })
		if _, err := r.Renew(t.Context(), grant.ZitadelRefreshGrant{RefreshToken: old}); !errors.Is(err, failure.CodeRenewalRefused) {
			t.Error(code, err)
		}
	}
	r := renewer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	if _, err := r.Renew(t.Context(), grant.ZitadelRefreshGrant{RefreshToken: old}); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Error(err)
	}
}

func TestParameters(t *testing.T) {
	t.Parallel()
	v, err := grant.ZitadelCodeGrant{Code: "c", RedirectURL: "r", Verifier: "v"}.Parameters(t.Context())
	if err != nil || v.Get("code_verifier") != "v" || v.Has("resource") {
		t.Fatal(v)
	}
	if _, err := (grant.ZitadelRefreshGrant{}).Parameters(t.Context()); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, _ := jose.FromCryptoSigner(key, jose.ES256, "k")
	v, err = grant.ZitadelAssertionGrant{Signer: signer, Subject: "u", Audience: "https://id"}.Parameters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	token, _ := jose.Parse(v.Get("assertion"))
	if token.Claims.String("sub") != "u" || token.Claims.String("aud") != "https://id" {
		t.Fatal(token.Claims)
	}
	if _, err := (grant.ZitadelAssertionGrant{}).Parameters(t.Context()); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestRenewTwoAPIsWithOneUseRefreshTokens(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	valid, n := "r0", 0
	r := renewer(t, func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if req.PostFormValue("refresh_token") != valid {
			answer(w, 400, `{"error":"invalid_grant"}`)
			return
		}
		n++
		valid = fmt.Sprintf("r%d", n)
		answer(w, 200, fmt.Sprintf(`{"access_token":"%s","token_type":"Bearer","refresh_token":"%s"}`, req.PostFormValue("resource"), valid))
	})
	old, _ := credential.NewRefreshToken("r0")
	var wg sync.WaitGroup
	for i := range 20 {
		resource := identifier.ZitadelResourceURL([]string{"https://a", "https://b"}[i%2])
		wg.Go(func() {
			set, err := r.Renew(context.Background(), grant.ZitadelRefreshGrant{RefreshToken: old, Resource: resource})
			if err != nil || set.AccessToken.Reveal() != string(resource) {
				t.Error(resource, err)
			}
		})
	}
	wg.Wait()
	if n != 2 {
		t.Fatal(n)
	}
}

func TestRefreshVectors(t *testing.T) {
	t.Parallel()
	type refreshCase struct {
		Name   string
		Status int
		Body   json.RawMessage
		Error  failure.ZitadelErrorCode
	}
	old, _ := credential.NewRefreshToken("old")
	for _, c := range []refreshCase{
		{
			Name:   "renewed",
			Status: 200,
			Body:   json.RawMessage(`{"access_token":"new","token_type":"Bearer","expires_in":3600,"refresh_token":"r2"}`),
		},
		{
			Name:   "invalid grant",
			Status: 400,
			Body:   json.RawMessage(`{"error":"invalid_grant"}`),
			Error:  "renewal_refused",
		},
		{
			Name:   "invalid request",
			Status: 400,
			Body:   json.RawMessage(`{"error":"invalid_request"}`),
			Error:  "renewal_refused",
		},
		{
			Name:   "invalid client",
			Status: 401,
			Body:   json.RawMessage(`{"error":"invalid_client"}`),
			Error:  "server_refused",
		},
		{
			Name:   "server error",
			Status: 500,
			Body:   json.RawMessage(`{}`),
			Error:  "server_unavailable",
		},
		{
			Name:   "too many requests",
			Status: 429,
			Body:   json.RawMessage(`{}`),
			Error:  "server_unavailable",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			r := renewer(t, func(w http.ResponseWriter, _ *http.Request) { answer(w, c.Status, string(c.Body)) })
			_, err := r.Renew(t.Context(), grant.ZitadelRefreshGrant{RefreshToken: old})
			if c.Error == "" && err != nil || c.Error != "" && !errors.Is(err, c.Error) {
				t.Error(c.Name, err)
			}
		})
	}
}

func dpopClient(t *testing.T, algorithms []string, h http.HandlerFunc) *grant.ZitadelTokenClient {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	token, _ := url.Parse(s.URL + "/token")
	revoke, _ := url.Parse(s.URL + "/revoke")
	introspect, _ := url.Parse(s.URL + "/introspect")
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
	source := func(context.Context) (metadata.ZitadelServerMetadata, error) {
		return metadata.ZitadelServerMetadata{Issuer: "https://id", TokenEndpoint: token, RevocationEndpoint: revoke,
			IntrospectionEndpoint: introspect, DPoPSigningAlgValues: algorithms}, nil
	}
	client, err := credential.NewSignedCredential(signer)
	if err != nil {
		t.Fatal(err)
	}
	services := port.ZitadelServices{HTTPClient: s.Client()}.WithDefaults()
	return grant.NewTokenClient(services, source, client, "app").WithDPoP(sender)
}

func TestADPoPTokenRequest(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := dpopClient(t, []string{"ES256"}, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		signed, err := jose.Parse(r.Header.Get("DPoP"))
		if err != nil || signed.Claims.String("htm") != "POST" || !strings.HasSuffix(signed.Claims.String("htu"), "/token") ||
			signed.Claims["ath"] != nil {
			answer(w, 400, `{"error":"invalid_dpop_proof"}`)
			return
		}
		if signed.Claims.String("nonce") != "n-1" {
			w.Header().Set("DPoP-Nonce", "n-1")
			answer(w, 400, `{"error":"use_dpop_nonce"}`)
			return
		}
		answer(w, 200, `{"access_token":"at","token_type":"DPoP"}`)
	})
	for i, want := range []int32{2, 3} {
		set, err := c.Send(t.Context(), grant.ZitadelServiceGrant{})
		if err != nil || set.AccessToken.Reveal() != "at" || calls.Load() != want {
			t.Fatal(i, err, calls.Load())
		}
	}
	// Another credential keeps the binding.
	if _, err := c.WithCredential(credential.NewPublicCredential(), "other").Send(t.Context(), grant.ZitadelServiceGrant{}); err != nil {
		t.Fatal(err)
	}
}

var tokenCalls = []struct {
	path string
	call func(*testing.T, *grant.ZitadelTokenClient) error
}{
	{"introspect", func(t *testing.T, c *grant.ZitadelTokenClient) error {
		_, _, err := c.Introspect(t.Context(), mustToken(t))
		return err
	}},
	{"revoke", func(t *testing.T, c *grant.ZitadelTokenClient) error {
		return grant.NewRevocation(c).Revoke(t.Context(), mustToken(t))
	}},
}

type tokenRequest struct {
	proof     string
	assertion string
}

type tokenRequests struct {
	mu   sync.Mutex
	seen []tokenRequest
}

func (s *tokenRequests) add(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, tokenRequest{proof: r.Header.Get("DPoP"), assertion: r.PostFormValue("client_assertion")})
}

func (s *tokenRequests) all() []tokenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen)
}

func proofClaims(t *testing.T, value string) jose.ZitadelClaims {
	t.Helper()
	signed, err := jose.Parse(value)
	if err != nil {
		t.Fatal(err)
	}
	return signed.Claims
}

func TestADPoPIntrospectionAndRevocation(t *testing.T) {
	t.Parallel()
	for _, c := range tokenCalls {
		t.Run("sends a proof on "+c.path, func(t *testing.T) {
			t.Parallel()
			requests := &tokenRequests{}
			client := dpopClient(t, []string{"ES256"}, func(w http.ResponseWriter, r *http.Request) {
				requests.add(r)
				answer(w, 200, `{"active":true}`)
			})
			if err := c.call(t, client); err != nil {
				t.Fatal(err)
			}
			seen := requests.all()
			if len(seen) != 1 {
				t.Fatal(len(seen))
			}
			claims := proofClaims(t, seen[0].proof)
			if claims.String("htm") != "POST" || !strings.HasSuffix(claims.String("htu"), "/"+c.path) ||
				claims["ath"] != nil || claims["nonce"] != nil {
				t.Fatal(claims)
			}
		})
		t.Run("tries "+c.path+" once more with the nonce and a fresh client assertion", func(t *testing.T) {
			t.Parallel()
			requests := &tokenRequests{}
			client := dpopClient(t, []string{"ES256"}, func(w http.ResponseWriter, r *http.Request) {
				requests.add(r)
				signed, err := jose.Parse(r.Header.Get("DPoP"))
				if err != nil || signed.Claims.String("nonce") != "n-1" {
					w.Header().Set("DPoP-Nonce", "n-1")
					answer(w, 400, `{"error":"use_dpop_nonce"}`)
					return
				}
				answer(w, 200, `{"active":true}`)
			})
			if err := c.call(t, client); err != nil {
				t.Fatal(err)
			}
			seen := requests.all()
			if len(seen) != 2 || proofClaims(t, seen[1].proof).String("nonce") != "n-1" ||
				seen[1].assertion == seen[0].assertion {
				t.Fatal(seen)
			}
			if err := c.call(t, client); err != nil || len(requests.all()) != 3 {
				t.Fatal(err, len(requests.all()))
			}
		})
		t.Run("tries "+c.path+" only once more", func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			client := dpopClient(t, []string{"ES256"}, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("DPoP-Nonce", fmt.Sprintf("n-%d", calls.Add(1)))
				answer(w, 400, `{"error":"use_dpop_nonce"}`)
			})
			err := c.call(t, client)
			refused, ok := errors.AsType[*failure.ZitadelAuthError](err)
			if !ok || refused.ServerError != "use_dpop_nonce" || calls.Load() != 2 {
				t.Fatal(err, calls.Load())
			}
		})
		t.Run("asks on "+c.path+" a server that lists no algorithm", func(t *testing.T) {
			t.Parallel()
			requests := &tokenRequests{}
			client := dpopClient(t, nil, func(w http.ResponseWriter, r *http.Request) {
				requests.add(r)
				answer(w, 200, `{"active":true}`)
			})
			if err := c.call(t, client); err != nil {
				t.Fatal(err)
			}
			if seen := requests.all(); len(seen) != 1 || seen[0].proof == "" {
				t.Fatal(seen)
			}
		})
		t.Run("sends no proof on "+c.path+" without DPoP", func(t *testing.T) {
			t.Parallel()
			requests := &tokenRequests{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.add(r)
				answer(w, 200, `{"active":true}`)
			}))
			t.Cleanup(server.Close)
			address, err := url.Parse(server.URL + "/" + c.path)
			if err != nil {
				t.Fatal(err)
			}
			source := func(context.Context) (metadata.ZitadelServerMetadata, error) {
				return metadata.ZitadelServerMetadata{Issuer: "https://id", IntrospectionEndpoint: address,
					RevocationEndpoint: address}, nil
			}
			services := port.ZitadelServices{HTTPClient: server.Client()}.WithDefaults()
			client := grant.NewTokenClient(services, source, credential.NewPublicCredential(), "app")
			if err := c.call(t, client); err != nil {
				t.Fatal(err)
			}
			if seen := requests.all(); len(seen) != 1 || seen[0].proof != "" {
				t.Fatal(seen)
			}
		})
	}
}

func mustToken(t *testing.T) credential.ZitadelAccessToken {
	t.Helper()
	token, err := credential.NewAccessToken("at")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestADPoPClientNeverTakesABearerToken(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	bearer := func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		answer(w, 200, `{"access_token":"at","token_type":"Bearer"}`)
	}
	set, err := dpopClient(t, []string{"ES256"}, bearer).Send(t.Context(), grant.ZitadelServiceGrant{})
	if !errors.Is(err, failure.CodeProofInvalid) || !set.AccessToken.IsZero() {
		t.Fatal(err)
	}
	for _, algorithms := range [][]string{nil, {"EdDSA"}} {
		calls.Store(0)
		_, err := dpopClient(t, algorithms, bearer).Send(t.Context(), grant.ZitadelServiceGrant{})
		if !errors.Is(err, failure.CodeServerRefused) || calls.Load() != 0 {
			t.Error(algorithms, err, calls.Load())
		}
	}
	// A server that keeps asking for a nonce gets one retry.
	calls.Store(0)
	_, err = dpopClient(t, []string{"ES256"}, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("DPoP-Nonce", "n")
		answer(w, 400, `{"error":"use_dpop_nonce"}`)
	}).Send(t.Context(), grant.ZitadelServiceGrant{})
	if !errors.Is(err, failure.CodeServerRefused) || calls.Load() != 2 {
		t.Fatal(err, calls.Load())
	}
}

func TestSendReadsALifetimeAsNodeDoes(t *testing.T) {
	t.Parallel()
	named := func(d time.Duration) *time.Duration { return &d }
	for value, want := range map[string]*time.Duration{
		`60`: named(time.Minute), `"60"`: named(time.Minute), `" 60 "`: named(time.Minute),
		`0`: named(0), `"0"`: named(0), `""`: named(0), `null`: named(0), `false`: named(0), `true`: named(time.Second),
		`"soon"`: nil, `"NaN"`: nil, `"Inf"`: nil, `{}`: nil,
	} {
		c, services := client(t, func(w http.ResponseWriter, _ *http.Request) {
			answer(w, 200, `{"access_token":"at","token_type":"Bearer","expires_in":`+value+`}`)
		})
		before := services.Clock()
		set, err := c.Send(t.Context(), grant.ZitadelServiceGrant{})
		if err != nil {
			t.Fatal(value, err)
		}
		if want == nil {
			if !set.ExpiresAt.IsZero() {
				t.Error(value, set.ExpiresAt)
			}
		} else if set.ExpiresAt.Before(before.Add(*want)) || set.ExpiresAt.After(services.Clock().Add(*want)) {
			t.Error(value, set.ExpiresAt)
		}
	}
}
