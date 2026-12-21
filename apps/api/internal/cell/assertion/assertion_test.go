package assertion_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/assertion"
)

// memoryStore knows one cell and its keys, and remembers jtis.
type memoryStore struct {
	mu     sync.Mutex
	cellID string
	keys   map[string]ed25519.PublicKey
	jtis   map[string]time.Time
}

func (s *memoryStore) PublicKey(_ context.Context, cellID, keyID string, _ time.Time) (ed25519.PublicKey, error) {
	key, ok := s.keys[keyID]
	if cellID != s.cellID || !ok {
		return nil, assertion.ErrUnknownKey
	}
	return key, nil
}

func (s *memoryStore) UseJTI(_ context.Context, cellID, jti string, expiresAt, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if expires, seen := s.jtis[cellID+"/"+jti]; seen && now.Before(expires) {
		return false, nil
	}
	s.jtis[cellID+"/"+jti] = expiresAt
	return true, nil
}

func newKey(t *testing.T) assertion.Key {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return assertion.Key{ID: "kid-" + rand.Text()[:8], Private: private}
}

const target = "/_cp/v1/authorize"

func TestVerify(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)
	key := newKey(t)
	body := []byte(`{"credential":"zpat_x"}`)
	setup := func() (*assertion.Verifier, *memoryStore) {
		store := &memoryStore{cellID: "us1", keys: map[string]ed25519.PublicKey{key.ID: key.Private.Public().(ed25519.PublicKey)}, jtis: map[string]time.Time{}}
		return &assertion.Verifier{Store: store, Now: func() time.Time { return now }}, store
	}
	claims := func() assertion.Claims {
		return assertion.Claims{
			Issuer: "us1", Audience: assertion.Audience, IssuedAt: now.Unix(), Expiry: now.Add(30 * time.Second).Unix(),
			ID: "jti-" + rand.Text(), Method: http.MethodPost, Path: target, BodySHA256: assertion.BodyHash(body),
		}
	}
	signed := func(t *testing.T, k assertion.Key, c assertion.Claims) string {
		t.Helper()
		s, err := assertion.SignClaims(k, c)
		require.NoError(t, err)
		return s
	}

	t.Run("a cell's signed call is accepted, once", func(t *testing.T) {
		t.Parallel()
		v, _ := setup()
		s, err := assertion.Sign(key, "us1", http.MethodPost, target, body, now)
		require.NoError(t, err)
		verified, err := v.Verify(t.Context(), s, http.MethodPost, target, body)
		require.NoError(t, err)
		assert.Equal(t, "us1", verified.CellID)
		assert.Equal(t, key.ID, verified.KeyID)

		_, err = v.Verify(t.Context(), s, http.MethodPost, target, body)
		assert.ErrorIs(t, err, assertion.ErrRefused, "a replayed jti is refused")
	})

	t.Run("a vouch is the one the assertion signs", func(t *testing.T) {
		t.Parallel()
		v, _ := setup()
		sign := func(vouch string) string {
			s, err := assertion.SignVouched(key, "us1", http.MethodGet, target, nil, vouch, now)
			require.NoError(t, err)
			return s
		}
		_, err := v.VerifyVouched(t.Context(), sign("eyJh"), http.MethodGet, target, nil, "eyJi")
		assert.ErrorIs(t, err, assertion.ErrRefused, "another vouch")
		_, err = v.VerifyVouched(t.Context(), sign(""), http.MethodGet, target, nil, "eyJh")
		assert.ErrorIs(t, err, assertion.ErrRefused, "a vouch the assertion does not sign")
		_, err = v.Verify(t.Context(), sign("eyJh"), http.MethodGet, target, nil)
		assert.ErrorIs(t, err, assertion.ErrRefused, "a signed vouch the request lost")
		verified, err := v.VerifyVouched(t.Context(), sign("eyJh"), http.MethodGet, target, nil, "eyJh")
		require.NoError(t, err)
		assert.Equal(t, "us1", verified.CellID)
	})

	refusals := []struct {
		name   string
		sign   func(t *testing.T) string
		method string
		target string
		body   []byte
	}{
		{name: "no assertion", sign: func(*testing.T) string { return "" }},
		{name: "not a JWS", sign: func(*testing.T) string { return "not.a.jws" }},
		{name: "changed body", sign: func(t *testing.T) string { return signed(t, key, claims()) }, body: []byte(`{"credential":"zpat_y"}`)},
		{name: "changed path", sign: func(t *testing.T) string { return signed(t, key, claims()) }, target: "/_cp/v1/events"},
		{name: "changed method", sign: func(t *testing.T) string { return signed(t, key, claims()) }, method: http.MethodPut},
		{name: "wrong audience", sign: func(t *testing.T) string {
			c := claims()
			c.Audience = "us1"
			return signed(t, key, c)
		}},
		{name: "expired, past the skew", sign: func(t *testing.T) string {
			c := claims()
			c.IssuedAt, c.Expiry = now.Add(-90*time.Second).Unix(), now.Add(-31*time.Second).Unix()
			return signed(t, key, c)
		}},
		{name: "lives longer than 60 s", sign: func(t *testing.T) string {
			c := claims()
			c.Expiry = now.Add(61 * time.Second).Unix()
			return signed(t, key, c)
		}},
		{name: "issued in the future, past the skew", sign: func(t *testing.T) string {
			c := claims()
			c.IssuedAt, c.Expiry = now.Add(31*time.Second).Unix(), now.Add(60*time.Second).Unix()
			return signed(t, key, c)
		}},
		{name: "no jti", sign: func(t *testing.T) string {
			c := claims()
			c.ID = ""
			return signed(t, key, c)
		}},
		{name: "unknown key", sign: func(t *testing.T) string { return signed(t, newKey(t), claims()) }},
		{name: "known kid, another key's signature", sign: func(t *testing.T) string {
			other := newKey(t)
			other.ID = key.ID
			return signed(t, other, claims())
		}},
		{name: "another cell", sign: func(t *testing.T) string {
			c := claims()
			c.Issuer = "eu2"
			return signed(t, key, c)
		}},
	}
	for _, tc := range refusals {
		t.Run("refused: "+tc.name, func(t *testing.T) {
			t.Parallel()
			v, _ := setup()
			method, path, b := http.MethodPost, target, body
			if tc.method != "" {
				method = tc.method
			}
			if tc.target != "" {
				path = tc.target
			}
			if tc.body != nil {
				b = tc.body
			}
			_, err := v.Verify(t.Context(), tc.sign(t), method, path, b)
			assert.ErrorIs(t, err, assertion.ErrRefused)
		})
	}

	t.Run("within the skew is accepted", func(t *testing.T) {
		t.Parallel()
		v, _ := setup()
		c := claims()
		c.IssuedAt, c.Expiry = now.Add(-80*time.Second).Unix(), now.Add(-20*time.Second).Unix()
		_, err := v.Verify(t.Context(), signed(t, key, c), http.MethodPost, target, body)
		assert.NoError(t, err)
	})
}

func TestTransportSignsWhatItSends(t *testing.T) {
	t.Parallel()
	key := newKey(t)
	store := &memoryStore{cellID: "us1", keys: map[string]ed25519.PublicKey{key.ID: key.Private.Public().(ed25519.PublicKey)}, jtis: map[string]time.Time{}}
	verifier := &assertion.Verifier{Store: store}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, err := verifier.Verify(r.Context(), r.Header.Get(cell.AssertionHeader), r.Method, assertion.Target(r.URL), body)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	client := &http.Client{Transport: &assertion.Transport{CellID: "us1", Keys: staticKey(key), Base: server.Client().Transport}}
	for _, path := range []string{"/_cp/v1/authorize", "/_cp/v1/events?batch=1"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+path, strings.NewReader(`{"a":1}`))
		require.NoError(t, err)
		resp, err := client.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusNoContent, resp.StatusCode, path)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/_cp/v1/authorize", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode, "a request without a body is signed too")
}

type staticKey assertion.Key

func (k staticKey) SigningKey(context.Context) (assertion.Key, error) { return assertion.Key(k), nil }
