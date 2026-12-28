package jose

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/handover"
	"go.zitadel.com/auth/internal/jwk"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/telemetry"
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
	// stale keys are those of an old address, used until the new one has its own.
	stale bool
	tried time.Time
	// failed is the error of the last fetch, nil after a success.
	failed  error
	pending *fetch
}

// fetch is the one fetch that is under way.
type fetch struct {
	done chan struct{}
	err  error
}

// NewKeySet builds a key set that reads the keys address.
func NewKeySet(client *http.Client, keysURL *url.URL, cache port.ZitadelCache, clock func() time.Time) *ZitadelKeySet {
	return &ZitadelKeySet{client: client, url: keysURL, cache: cache, clock: clock}
}

func init() {
	handover.MoveKeys = func(from, to any) {
		old, next := from.(*ZitadelKeySet), to.(*ZitadelKeySet)
		old.mu.Lock()
		defer old.mu.Unlock()
		next.keys, next.fetched, next.stale = old.keys, old.fetched, true
	}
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
// algorithm. One fetch runs at a time, and it does not end with the request
// that started it. A request whose key is known does not wait for the fetch of
// another one.
func (s *ZitadelKeySet) Keys(ctx context.Context, keyID identifier.ZitadelKeyID, alg string) ([]ZitadelPublicKey, error) {
	for {
		s.mu.Lock()
		// A fixed set has no clock.
		var now time.Time
		if !s.fixed {
			now = s.clock()
		}
		if !s.fixed && len(s.keys) > 0 && now.Sub(s.fetched) >= keyCache {
			s.keys, s.fetched, s.stale = nil, time.Time{}, false
			if s.pending == nil {
				s.tried = time.Time{}
			}
		}
		found := s.match(keyID, alg)
		exact := names(found, keyID)
		if s.fixed {
			s.mu.Unlock()
			return known(found)
		}
		if exact && !s.stale && now.Sub(s.fetched) < keyRefresh {
			s.mu.Unlock()
			return found, nil
		}
		if running := s.pending; running != nil {
			s.mu.Unlock()
			if exact {
				return found, nil
			}
			select {
			case <-running.done:
			case <-ctx.Done():
				return nil, failure.New(failure.CodeServerUnavailable, failure.Cause(ctx.Err()))
			}
			if running.err != nil {
				return nil, running.err
			}
			continue
		}
		if !s.tried.IsZero() && now.Sub(s.tried) < keyLimit {
			failed, empty := s.failed, len(s.keys) == 0
			s.mu.Unlock()
			switch {
			case exact:
				return found, nil
			// The key can be a new one that the failed fetch would have brought.
			case failed != nil:
				return nil, failed
			case empty:
				return nil, failure.New(failure.CodeServerUnavailable)
			}
			return known(found)
		}
		running := &fetch{done: make(chan struct{})}
		s.pending, s.tried = running, now
		first, fetched := len(s.keys) == 0, s.fetched
		s.mu.Unlock()
		s.run(context.WithoutCancel(ctx), running, first, fetched, keyID, alg)
		s.mu.Lock()
		found, empty := s.match(keyID, alg), len(s.keys) == 0
		s.mu.Unlock()
		switch {
		case names(found, keyID):
			return found, nil
		case running.err != nil:
			return nil, running.err
		case empty:
			return nil, failure.New(failure.CodeServerUnavailable)
		}
		return known(found)
	}
}

func known(found []ZitadelPublicKey) ([]ZitadelPublicKey, error) {
	if len(found) == 0 {
		return nil, failure.New(failure.CodeTokenInvalid)
	}
	return found, nil
}

// run does the one fetch. It does not hold the lock while it waits.
func (s *ZitadelKeySet) run(ctx context.Context, running *fetch, first bool, fetched time.Time,
	keyID identifier.ZitadelKeyID, alg string) {
	ctx, cancel := context.WithTimeout(ctx, port.DefaultTimeout)
	defer cancel()
	// The waiters go on also after a panic in a cache or an observer.
	defer func() {
		s.mu.Lock()
		s.pending = nil
		s.mu.Unlock()
		close(running.done)
	}()
	cacheKey := "zitadel:keys:" + s.url.String()
	// The first load can come from the shared cache.
	if first {
		if raw, ok, err := s.cache.Get(ctx, cacheKey); err == nil && ok {
			at := fetchedAt(raw, s.clock())
			if keys, err := parseKeys(raw); err == nil && s.clock().Sub(at) < keyCache {
				s.mu.Lock()
				s.keys, s.fetched, s.tried, s.failed = keys, at, time.Time{}, nil
				s.stale = false
				fetched = s.fetched
				enough := keyID == "" || names(s.match(keyID, alg), keyID)
				s.mu.Unlock()
				// The shared cache can be older than the key of this token.
				if enough {
					return
				}
				s.mu.Lock()
				s.tried = s.clock()
				s.mu.Unlock()
			}
		}
	}
	keys, raw, err := s.load(ctx, fetched)
	s.mu.Lock()
	running.err, s.failed = err, err
	if err == nil {
		s.keys, s.fetched, s.stale = keys, s.clock(), false
	} else if len(s.keys) == 0 {
		// Without any key the next request tries again.
		s.tried = time.Time{}
	}
	s.mu.Unlock()
	if err == nil {
		// A failing cache only costs another fetch.
		_ = s.cache.Put(ctx, cacheKey, stamped(raw, s.clock()), keyCache)
	}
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
		if (keyID == "" || k.KeyID == "" || k.KeyID == keyID) && usable(k, alg) {
			out = append(out, k)
		}
	}
	return out
}

// names reports a key with the key ID itself, so that a key without one does not
// stop the fetch of a new key.
func names(found []ZitadelPublicKey, keyID identifier.ZitadelKeyID) bool {
	return slices.ContainsFunc(found, func(k ZitadelPublicKey) bool { return keyID == "" || k.KeyID == keyID })
}

// usable reports a key for the algorithm. An RSA key that names none is for
// RS256 only.
func usable(k ZitadelPublicKey, alg string) bool {
	if k.Algorithm != "" {
		return k.Algorithm == alg
	}
	_, isRSA := k.Key.(*rsa.PublicKey)
	return !isRSA || alg == RS256
}

// load reads the keys address. fetched is the time of the keys that there are.
func (s *ZitadelKeySet) load(ctx context.Context, fetched time.Time) (keys []ZitadelPublicKey, raw []byte, err error) {
	reason := "start"
	switch {
	case fetched.IsZero():
	case s.clock().Sub(fetched) >= keyRefresh:
		reason = "refresh"
	default:
		reason = "unknown_key"
	}
	ctx, end := observe.Start(ctx, s.observer, telemetry.SpanKeysFetch)
	defer func() { end(err, telemetry.ZitadelAttribute{Key: telemetry.AttributeKeysReason, Value: reason}) }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url.String(), nil)
	if err != nil {
		return nil, nil, fail.ConfigInvalid("keysUrl", failure.Cause(err))
	}
	res, err := wire.Do(ctx, s.client, port.DefaultTimeout, req)
	if err != nil {
		return nil, nil, err
	}
	if res.Status != http.StatusOK {
		return nil, nil, failure.New(failure.CodeServerUnavailable)
	}
	keys, err = parseKeys(res.Body)
	if err != nil {
		return nil, nil, failure.New(failure.CodeServerUnavailable, failure.Cause(err))
	}
	return keys, res.Body, nil
}

// stamped adds the time of the fetch to a key set, for the shared cache.
func stamped(raw []byte, at time.Time) []byte {
	var set map[string]json.RawMessage
	if json.Unmarshal(raw, &set) != nil {
		return raw
	}
	set["fetched"] = json.RawMessage(strconv.FormatInt(at.Unix(), 10))
	out, err := json.Marshal(set)
	if err != nil {
		return raw
	}
	return out
}

// fetchedAt is the time of the fetch of a cached set. A set without one is taken
// as new.
func fetchedAt(raw []byte, now time.Time) time.Time {
	var set struct {
		Fetched int64 `json:"fetched"`
	}
	if json.Unmarshal(raw, &set) != nil || set.Fetched == 0 {
		return now
	}
	return time.Unix(set.Fetched, 0)
}

func parseKeys(raw []byte) ([]ZitadelPublicKey, error) {
	var set map[string]json.RawMessage
	if err := json.Unmarshal(raw, &set); err != nil {
		return nil, err
	}
	var items []json.RawMessage
	if err := json.Unmarshal(set["keys"], &items); err != nil {
		return nil, err
	}
	var out []ZitadelPublicKey
	for _, item := range items {
		// A key of an unknown type is skipped, so new types do not break old ones.
		var members map[string]any
		if json.Unmarshal(item, &members) != nil || members["use"] == "enc" {
			continue
		}
		if ops, found := members["key_ops"]; found {
			if list, _ := ops.([]any); !slices.Contains(list, any("verify")) {
				continue
			}
		}
		public, ok := jwk.Parse(members)
		if !ok {
			continue
		}
		alg, text := members["alg"].(string)
		if members["alg"] != nil && (!text || alg == "") {
			continue
		}
		kid, _ := members["kid"].(string)
		out = append(out, ZitadelPublicKey{Key: public, Algorithm: alg, KeyID: identifier.ZitadelKeyID(kid)})
	}
	if len(out) == 0 {
		return nil, errors.New("no usable signing key")
	}
	return out, nil
}

// MarshalJWK returns the public key as a JSON Web Key.
func MarshalJWK(key ZitadelPublicKey) ([]byte, error) {
	members, ok := jwk.Members(key.Key)
	if !ok {
		return nil, fail.ConfigInvalid("publicKey")
	}
	members["use"] = "sig"
	if key.Algorithm != "" {
		members["alg"] = key.Algorithm
	}
	if key.KeyID != "" {
		members["kid"] = string(key.KeyID)
	}
	return json.Marshal(members)
}
