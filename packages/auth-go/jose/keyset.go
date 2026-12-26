package jose

import (
	"context"
	"encoding/json"
	"go.zitadel.com/auth/telemetry"
	"net/http"
	"net/url"
	"sync"
	"time"

	gojose "github.com/go-jose/go-jose/v4"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/port"
)

const (
	keyRefresh = 10 * time.Minute
	keyLimit   = 30 * time.Second
	keyCache   = 24 * time.Hour
)

// ZitadelKeySet is the cache of the public keys of one issuer. It refreshes
// early, fetches again for an unknown key ID, and limits its requests.
type ZitadelKeySet struct {
	observer port.ZitadelObserver
	client   *http.Client
	url      *url.URL
	cache    port.ZitadelCache
	clock    func() time.Time
	fixed    bool

	mu      sync.Mutex
	keys    []ZitadelPublicKey
	fetched time.Time
	tried   time.Time
}

// NewKeySet builds a key set that reads the keys address.
func NewKeySet(client *http.Client, keysURL *url.URL, cache port.ZitadelCache, clock func() time.Time) *ZitadelKeySet {
	return &ZitadelKeySet{client: client, url: keysURL, cache: cache, clock: clock}
}

// Observed tells the observer about each fetch of the keys and returns the set.
func (s *ZitadelKeySet) Observed(observer port.ZitadelObserver) *ZitadelKeySet {
	s.observer = observer
	return s
}

// NewFixedKeySet builds a key set that never fetches.
func NewFixedKeySet(keys ...ZitadelPublicKey) *ZitadelKeySet {
	return &ZitadelKeySet{keys: append([]ZitadelPublicKey(nil), keys...), fixed: true}
}

// Keys returns the keys that can have signed a token with this key ID and
// algorithm.
func (s *ZitadelKeySet) Keys(ctx context.Context, keyID identifier.ZitadelKeyID, alg string) ([]ZitadelPublicKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.fixed {
		now := s.clock()
		missing := len(s.match(keyID, alg)) == 0
		stale := now.Sub(s.fetched) >= keyRefresh
		if (missing || stale) && (s.tried.IsZero() || now.Sub(s.tried) >= keyLimit) {
			// The first load can come from the shared cache.
			first := len(s.keys) == 0
			s.tried = now
			err := s.load(ctx, first)
			// The shared cache can be older than the key of this token.
			if err == nil && first && s.tried.IsZero() && keyID != "" && len(s.match(keyID, alg)) == 0 {
				s.tried = now
				err = s.load(ctx, false)
			}
			if err != nil && len(s.match(keyID, alg)) == 0 {
				s.tried = time.Time{}
				return nil, err
			}
		}
		if len(s.keys) == 0 {
			return nil, failure.New(failure.CodeServerUnavailable)
		}
	}
	found := s.match(keyID, alg)
	if len(found) == 0 {
		return nil, failure.New(failure.CodeTokenInvalid)
	}
	return found, nil
}

// Load fetches the keys, so that a start-up check finds a wrong address.
func (s *ZitadelKeySet) Load(ctx context.Context) error {
	_, err := s.Keys(ctx, "", "")
	// No key has an empty algorithm, so only a failed fetch is an error here.
	if failure.CodeOf(err) == failure.CodeTokenInvalid {
		return nil
	}
	return err
}

func (s *ZitadelKeySet) match(keyID identifier.ZitadelKeyID, alg string) []ZitadelPublicKey {
	var out []ZitadelPublicKey
	for _, k := range s.keys {
		if (keyID == "" || k.KeyID == keyID) && (k.Algorithm == "" || k.Algorithm == alg) {
			out = append(out, k)
		}
	}
	return out
}

func (s *ZitadelKeySet) load(ctx context.Context, useCache bool) (err error) {
	cacheKey := "zitadel:keys:" + s.url.String()
	if useCache {
		if raw, ok, err := s.cache.Get(ctx, cacheKey); err == nil && ok {
			if keys, err := parseKeys(raw); err == nil {
				s.keys = keys
				s.tried = time.Time{}
				s.fetched = s.clock()
				return nil
			}
		}
	}
	reason := "start"
	switch {
	case s.fetched.IsZero():
	case s.clock().Sub(s.fetched) >= keyRefresh:
		reason = "refresh"
	default:
		reason = "unknown_key"
	}
	ctx, end := port.ZitadelServices{Observer: s.observer}.Observe(ctx, telemetry.SpanKeysFetch)
	defer func() { end(err, telemetry.ZitadelAttribute{Key: telemetry.AttributeKeysReason, Value: reason}) }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url.String(), nil)
	if err != nil {
		return failure.ConfigInvalid("keysUrl", failure.Cause(err))
	}
	res, err := wire.Do(ctx, s.client, port.DefaultTimeout, req)
	if err != nil {
		return err
	}
	if res.Status != http.StatusOK {
		return failure.New(failure.CodeServerUnavailable)
	}
	keys, err := parseKeys(res.Body)
	if err != nil {
		return failure.New(failure.CodeServerUnavailable, failure.Cause(err))
	}
	s.keys, s.fetched = keys, s.clock()
	// A failing cache only costs another fetch.
	_ = s.cache.Put(ctx, cacheKey, res.Body, keyCache)
	return nil
}

func parseKeys(raw []byte) ([]ZitadelPublicKey, error) {
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		return nil, err
	}
	var out []ZitadelPublicKey
	for _, item := range set.Keys {
		var k gojose.JSONWebKey
		// A key of an unknown type is skipped, so new types do not break old ones.
		if k.UnmarshalJSON(item) != nil || !k.IsPublic() || k.Use == "enc" {
			continue
		}
		out = append(out, ZitadelPublicKey{Key: k.Key, Algorithm: k.Algorithm, KeyID: identifier.ZitadelKeyID(k.KeyID)})
	}
	return out, nil
}

// MarshalJWK returns the public key as a JSON Web Key.
func MarshalJWK(key ZitadelPublicKey) ([]byte, error) {
	return gojose.JSONWebKey{Key: key.Key, Algorithm: key.Algorithm, KeyID: string(key.KeyID), Use: "sig"}.MarshalJSON()
}
