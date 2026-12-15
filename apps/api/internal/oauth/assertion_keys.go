package oauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"golang.org/x/sync/singleflight"
)

// IssuerKeys finds the public keys of the issuers of identity assertions
// that Cross App Access connections trust. The caller has checked that the issuer is trusted: nothing is
// fetched for any other.
type IssuerKeys interface {
	// Key is the issuer's signing key keyID, for alg. An issuer that does
	// not publish it, or publishes no usable keys, is an
	// [*IssuerKeysError] that is not Unavailable.
	Key(ctx context.Context, issuer, keyID string, alg jose.SignatureAlgorithm) (*jose.JSONWebKey, error)
}

// IssuerKeysError is why an issuer's keys could not be had. Unavailable
// says the issuer did not answer, which the client may try again later;
// otherwise what it answered is no use.
type IssuerKeysError struct {
	Unavailable bool
	cause       error
}

func (e *IssuerKeysError) Error() string { return "the issuer's keys: " + e.cause.Error() }
func (e *IssuerKeysError) Unwrap() error { return e.cause }

func issuerUnavailable(format string, args ...any) error {
	return &IssuerKeysError{Unavailable: true, cause: fmt.Errorf(format, args...)}
}

func issuerKeysInvalid(format string, args ...any) error {
	return &IssuerKeysError{cause: fmt.Errorf(format, args...)}
}

const (
	// issuerKeysTTL is how long an issuer's keys are used before they are
	// fetched again.
	issuerKeysTTL = 5 * time.Minute
	// issuerKeysRefetch is how soon after a fetch a key the issuer did not
	// publish has its keys fetched again, so a made-up kid costs the issuer
	// one request in that time at most.
	issuerKeysRefetch = 30 * time.Second
	// MaxIssuerDocumentBytes bounds the discovery document and the key set.
	MaxIssuerDocumentBytes = 64 << 10
	// minRSAKeyBits is the smallest RSA key an assertion is checked with.
	minRSAKeyBits = 2048
)

// NewIssuerKeys returns an [IssuerKeys] that reads an issuer's discovery
// document, `<issuer>/.well-known/openid-configuration`, and the key set
// its jwks_uri names, with client. The document must name the issuer it
// was fetched for; nothing else in it is read, and no key or URL an
// assertion carries is used. Keys are held for a while, and fetched again
// sooner for a kid the issuer did not publish.
func NewIssuerKeys(client *http.Client) IssuerKeys {
	return &issuerKeys{client: client, sets: map[string]issuerKeySet{}, failed: map[string]issuerKeysFailure{}, now: time.Now}
}

type issuerKeys struct {
	client *http.Client
	now    func() time.Time

	// fetches makes concurrent misses for one issuer share one fetch.
	fetches singleflight.Group

	mu   sync.Mutex
	sets map[string]issuerKeySet
	// failed holds why the last fetch of an issuer's keys failed, for
	// issuerKeysRefetch, so requests naming an issuer that does not answer
	// do not each fetch again.
	failed map[string]issuerKeysFailure
}

type issuerKeysFailure struct {
	err error
	at  time.Time
}

type issuerKeySet struct {
	keys      []jose.JSONWebKey
	fetchedAt time.Time
}

func (s issuerKeySet) find(keyID string, alg jose.SignatureAlgorithm) *jose.JSONWebKey {
	for i := range s.keys {
		if s.keys[i].KeyID == keyID && keyFits(s.keys[i], alg) {
			return &s.keys[i]
		}
	}
	return nil
}

// Key implements [IssuerKeys].
func (k *issuerKeys) Key(ctx context.Context, issuer, keyID string, alg jose.SignatureAlgorithm) (*jose.JSONWebKey, error) {
	if keyID == "" {
		return nil, issuerKeysInvalid("the assertion names no key")
	}
	now := k.now()
	k.mu.Lock()
	cached, ok := k.sets[issuer]
	failure, failed := k.failed[issuer]
	k.mu.Unlock()
	if failed && now.Sub(failure.at) < issuerKeysRefetch {
		if key := cached.find(keyID, alg); ok && key != nil && now.Sub(cached.fetchedAt) < issuerKeysTTL {
			return key, nil
		}
		return nil, failure.err
	}
	if ok {
		if key := cached.find(keyID, alg); key != nil && now.Sub(cached.fetchedAt) < issuerKeysTTL {
			return key, nil
		}
		if now.Sub(cached.fetchedAt) < issuerKeysRefetch {
			return nil, issuerKeysInvalid("the issuer publishes no key %.100q for %s", keyID, alg)
		}
	}
	result, err, _ := k.fetches.Do(issuer, func() (any, error) {
		// The fetch outlives a caller that gives up, so the others waiting
		// on it still get its answer.
		keys, err := k.fetch(context.WithoutCancel(ctx), issuer)
		k.mu.Lock()
		defer k.mu.Unlock()
		if err != nil {
			k.failed[issuer] = issuerKeysFailure{err: err, at: now}
			return nil, err
		}
		delete(k.failed, issuer)
		fetched := issuerKeySet{keys: keys, fetchedAt: now}
		k.sets[issuer] = fetched
		return fetched, nil
	})
	if err != nil {
		return nil, err
	}
	fetched := result.(issuerKeySet)
	if key := fetched.find(keyID, alg); key != nil {
		return key, nil
	}
	return nil, issuerKeysInvalid("the issuer publishes no key %.100q for %s", keyID, alg)
}

// fetch reads the issuer's discovery document and the keys it names.
func (k *issuerKeys) fetch(ctx context.Context, issuer string) ([]jose.JSONWebKey, error) {
	var discovery struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := k.get(ctx, strings.TrimSuffix(issuer, "/")+"/.well-known/openid-configuration", &discovery); err != nil {
		return nil, err
	}
	// The document is the issuer's only when it names the issuer it was
	// fetched for (OpenID Connect Discovery 1.0 §4.3), compared whole.
	if discovery.Issuer != issuer {
		return nil, issuerKeysInvalid("the discovery document names another issuer")
	}
	jwksURI, err := url.Parse(discovery.JWKSURI)
	if err != nil || jwksURI.Scheme != "https" || jwksURI.Host == "" || jwksURI.User != nil || jwksURI.Fragment != "" {
		return nil, issuerKeysInvalid("the discovery document names no https jwks_uri")
	}
	// Each key is read on its own, so one of a type this server does not
	// read leaves the others usable.
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := k.get(ctx, jwksURI.String(), &set); err != nil {
		return nil, err
	}
	keys := make([]jose.JSONWebKey, 0, len(set.Keys))
	for _, raw := range set.Keys {
		var key jose.JSONWebKey
		if err := key.UnmarshalJSON(raw); err != nil {
			continue
		}
		// Only public signing keys an assertion may be checked with: a key
		// for encryption, or one with its private part, is left out.
		if !key.IsPublic() || key.KeyID == "" || (key.Use != "" && key.Use != "sig") {
			continue
		}
		if keyFits(key, jose.ES256) || keyFits(key, jose.RS256) {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil, issuerKeysInvalid("the issuer publishes no ES256 or RS256 signing key")
	}
	return keys, nil
}

// keyFits reports whether key checks signatures of alg: a P-256 key for
// ES256, an RSA key of at least minRSAKeyBits for RS256, and either only
// when its own alg, if it names one, is alg.
func keyFits(key jose.JSONWebKey, alg jose.SignatureAlgorithm) bool {
	if key.Algorithm != "" && key.Algorithm != string(alg) {
		return false
	}
	switch public := key.Key.(type) {
	case *ecdsa.PublicKey:
		return alg == jose.ES256 && public.Curve == elliptic.P256()
	case *rsa.PublicKey:
		return alg == jose.RS256 && public.N.BitLen() >= minRSAKeyBits
	}
	return false
}

// get reads the JSON document at target into v. The issuer not answering is
// Unavailable; an answer that is no document is not.
func (k *issuerKeys) get(ctx context.Context, target string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return issuerKeysInvalid("the request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := k.client.Do(req)
	if err != nil {
		return issuerUnavailable("the issuer did not answer: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= http.StatusInternalServerError, resp.StatusCode == http.StatusTooManyRequests:
		return issuerUnavailable("the issuer answered %d", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return issuerKeysInvalid("the issuer answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxIssuerDocumentBytes+1))
	if err != nil {
		return issuerUnavailable("the issuer's answer was cut off: %w", err)
	}
	if len(body) > MaxIssuerDocumentBytes {
		return issuerKeysInvalid("the issuer's document is larger than %d bytes", MaxIssuerDocumentBytes)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return issuerKeysInvalid("the issuer's document is no JSON it should be: %w", err)
	}
	return nil
}

// errIsIssuerUnavailable reports whether err says the issuer did not answer.
func errIsIssuerUnavailable(err error) bool {
	keysErr, ok := errors.AsType[*IssuerKeysError](err)
	return ok && keysErr.Unavailable
}
