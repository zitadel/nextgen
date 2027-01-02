package jose_test

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
)

func TestKeySetCachesAndLimitsRequests(t *testing.T) {
	t.Parallel()
	signer, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	jwk, err := jose.MarshalJWK(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{json.RawMessage(jwk), json.RawMessage(`{"kty":"new"}`)}})
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(clock, 0), clock)
	get := func(id identifier.ZitadelKeyID) error {
		_, err := set.Keys(t.Context(), id, jose.ES256)
		return err
	}
	for range 3 {
		if err := get("k1"); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		if err := get("unknown"); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Fatal(err)
		}
	}
	if calls > 2 {
		t.Fatal("calls", calls)
	}
	now = now.Add(11 * time.Minute)
	before := calls
	if err := get("k1"); err != nil || calls != before+1 {
		t.Fatal("no refresh", calls, err)
	}
	t.Run("a request that ends or a failure does not lift the limit", func(t *testing.T) {
		var calls atomic.Int32
		var down atomic.Bool
		release, asked := make(chan struct{}), make(chan struct{}, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			if down.Load() {
				asked <- struct{}{}
				<-release
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{json.RawMessage(jwk)}})
		}))
		defer server.Close()
		address, _ := url.Parse(server.URL)
		var seconds atomic.Int64
		clock := func() time.Time { return time.Unix(1000+seconds.Load(), 0) }
		set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(clock, 0), clock)
		if _, err := set.Keys(t.Context(), "k1", jose.ES256); err != nil {
			t.Fatal(err)
		}
		seconds.Store(60)
		down.Store(true)
		// The request that starts the fetch is already over.
		ended, cancel := context.WithCancel(t.Context())
		cancel()
		first := make(chan error, 1)
		go func() {
			_, err := set.Keys(ended, "unknown", jose.ES256)
			first <- err
		}()
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
			t.Fatal("the fetch ended with its request")
		}
		// A known key does not wait for the fetch of another one.
		known := make(chan error, 1)
		go func() {
			_, err := set.Keys(t.Context(), "k1", jose.ES256)
			known <- err
		}()
		select {
		case err := <-known:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("a known key waited")
		}
		close(release)
		if err := <-first; !errors.Is(err, failure.CodeServerUnavailable) {
			t.Fatal(err)
		}
		for range 3 {
			if _, err := set.Keys(t.Context(), "unknown", jose.ES256); !errors.Is(err, failure.CodeServerUnavailable) {
				t.Fatal(err)
			}
		}
		if got := calls.Load(); got != 2 {
			t.Fatal("calls", got)
		}
	})
}

func TestKeySetUnavailable(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(time.Now, 0), time.Now)
	if _, err := set.Keys(t.Context(), "k", jose.ES256); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Fatal(err)
	}
}

func TestKeySetLimitsReadsForUnknownKeyIDs(t *testing.T) {
	t.Parallel()
	signer, err := jose.FromCryptoSigner(ecKey(t), jose.ES256, "key-1")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := jose.MarshalJWK(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{json.RawMessage(raw)}})
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	var seconds atomic.Int64
	clock := func() time.Time { return time.Unix(1000+seconds.Load(), 0) }
	set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(clock, 0), clock)
	get := func(id identifier.ZitadelKeyID) error {
		_, err := set.Keys(t.Context(), id, jose.ES256)
		return err
	}
	if err := get("key-1"); err != nil {
		t.Fatal(err)
	}
	if err := get("key-1"); err != nil {
		t.Fatal(err)
	}
	if err := get("other"); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatal("reads", got)
	}
	seconds.Store(29)
	if err := get("other"); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatal("reads after 29 seconds", got)
	}
	seconds.Store(31)
	if err := get("other"); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatal("reads after 31 seconds", got)
	}
}

func TestKeySetRereadsKnownKeysAfterTheRefreshInterval(t *testing.T) {
	t.Parallel()
	for elapsed, want := range map[int64]int32{599: 1, 601: 2} {
		signer, err := jose.FromCryptoSigner(ecKey(t), jose.ES256, "key-1")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := jose.MarshalJWK(signer.PublicKey())
		if err != nil {
			t.Fatal(err)
		}
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{json.RawMessage(raw)}})
		}))
		address, _ := url.Parse(server.URL)
		var seconds atomic.Int64
		clock := func() time.Time { return time.Unix(1000+seconds.Load(), 0) }
		set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(clock, 0), clock)
		if _, err := set.Keys(t.Context(), "key-1", jose.ES256); err != nil {
			t.Fatal(err)
		}
		seconds.Store(elapsed)
		if _, err := set.Keys(t.Context(), "key-1", jose.ES256); err != nil {
			t.Fatal(err)
		}
		if got := calls.Load(); got != want {
			t.Error(elapsed, "reads", got)
		}
		server.Close()
	}
}

func TestKeySetKeepsTheOtherKeysWhenAnEntryIsNull(t *testing.T) {
	t.Parallel()
	signer, err := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := jose.MarshalJWK(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{nil, json.RawMessage(raw)}})
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(time.Now, 0), time.Now)
	found, err := set.Keys(t.Context(), "", jose.ES256)
	if err != nil || len(found) != 1 {
		t.Fatal(found, err)
	}
}

func TestKeySetAsksAgainAtOnceWhileItHasNoKey(t *testing.T) {
	t.Parallel()
	signer, err := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := jose.MarshalJWK(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{json.RawMessage(raw)}})
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(time.Now, 0), time.Now)
	if _, err := set.Keys(t.Context(), "k1", jose.ES256); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Fatal(err)
	}
	found, err := set.Keys(t.Context(), "k1", jose.ES256)
	if err != nil || len(found) != 1 {
		t.Fatal(found, err)
	}
}

func TestFixedKeySet(t *testing.T) {
	t.Parallel()
	set := jose.NewFixedKeySet(jose.ZitadelPublicKey{KeyID: "a", Algorithm: jose.ES256})
	if _, err := set.Keys(t.Context(), "a", jose.ES256); err != nil {
		t.Fatal(err)
	}
	if _, err := set.Keys(t.Context(), "a", jose.RS256); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

// An RSA key that names no algorithm is for RS256 only.
func rsaWithoutAlgorithm(t *testing.T) {
	t.Helper()
	set := jose.NewFixedKeySet(jose.ZitadelPublicKey{KeyID: "r", Key: &rsa.PublicKey{}})
	if _, err := set.Keys(t.Context(), "r", jose.RS256); err != nil {
		t.Error(err)
	}
	if _, err := set.Keys(t.Context(), "r", jose.PS256); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Error("PS256", err)
	}
}

func TestKeySetLoad(t *testing.T) {
	t.Parallel()
	t.Run("RSA without algorithm", rsaWithoutAlgorithm)
	missing, _ := url.Parse("http://127.0.0.1:1/keys")
	set := jose.NewKeySet(http.DefaultClient, missing, port.NewMemoryCache(time.Now, 10), time.Now)
	if err := set.Load(t.Context()); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Fatal(err)
	}
}

// A process that starts with the keys of the shared cache still fetches when a
// token names a new key.
func TestKeySetFetchesARotatedKeyAfterTheSharedCache(t *testing.T) {
	t.Parallel()
	jwk := func(id identifier.ZitadelKeyID) json.RawMessage {
		signer, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, id)
		raw, err := jose.MarshalJWK(signer.PublicKey())
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	served := []any{jwk("old")}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": served})
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	clock := func() time.Time { return time.Unix(1000, 0) }
	for name, first := range map[string][]identifier.ZitadelKeyID{
		"the new key first":  {"new"},
		"a cached key first": {"old", "new"},
	} {
		shared := port.NewMemoryCache(clock, 10)
		served = []any{jwk("old")}
		if err := jose.NewKeySet(server.Client(), address, shared, clock).Load(t.Context()); err != nil {
			t.Fatal(err)
		}
		served = []any{jwk("new")}
		set := jose.NewKeySet(server.Client(), address, shared, clock)
		for _, id := range first {
			if _, err := set.Keys(t.Context(), id, jose.ES256); err != nil {
				t.Error(name, id, err)
			}
		}
	}
}

func TestAKeySetAnswerWithoutKeysKeepsTheKeys(t *testing.T) {
	t.Parallel()
	signer, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	raw, err := jose.MarshalJWK(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	for _, answer := range []string{
		`{}`, `null`, `{"keys":null}`, `{"error":"x"}`, `{"keys":[]}`, `{"keys":[{"kty":"new"}]}`,
		`{"keys":[{"kty":"EC","use":"enc"}]}`, signOnly(t),
	} {
		var broken atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if broken.Load() {
				_, _ = w.Write([]byte(answer))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{json.RawMessage(raw)}})
		}))
		defer server.Close()
		address, _ := url.Parse(server.URL)
		var seconds atomic.Int64
		clock := func() time.Time { return time.Unix(1000+seconds.Load(), 0) }
		shared := port.NewMemoryCache(clock, 10)
		set := jose.NewKeySet(server.Client(), address, shared, clock)
		if _, err := set.Keys(t.Context(), "k1", jose.ES256); err != nil {
			t.Fatal(err)
		}
		cacheKey := "zitadel:keys:" + address.String()
		stored, _, err := shared.Get(t.Context(), cacheKey)
		if err != nil {
			t.Fatal(err)
		}
		broken.Store(true)
		seconds.Store(60)
		if _, err := set.Keys(t.Context(), "other", jose.ES256); !errors.Is(err, failure.CodeServerUnavailable) {
			t.Error(answer, err)
		}
		if _, err := set.Keys(t.Context(), "k1", jose.ES256); err != nil {
			t.Error(answer, err)
		}
		if kept, _, err := shared.Get(t.Context(), cacheKey); err != nil || !bytes.Equal(kept, stored) {
			t.Error("the shared cache changed", answer, err)
		}
		empty := port.NewMemoryCache(clock, 10)
		first := jose.NewKeySet(server.Client(), address, empty, clock)
		if err := first.Load(t.Context()); !errors.Is(err, failure.CodeServerUnavailable) {
			t.Error("first load", answer, err)
		}
		if _, found, err := empty.Get(t.Context(), cacheKey); err != nil || found {
			t.Error("cached", answer, err)
		}
		broken.Store(false)
		seeded := port.NewMemoryCache(clock, 10)
		if err := seeded.Put(t.Context(), cacheKey, []byte(answer), time.Minute); err != nil {
			t.Fatal(err)
		}
		if err := jose.NewKeySet(server.Client(), address, seeded, clock).Load(t.Context()); err != nil {
			t.Error("seeded", answer, err)
		}
	}
}

func TestAKeyWithoutAKidServesAnyKid(t *testing.T) {
	t.Parallel()
	set := jose.NewFixedKeySet(jose.ZitadelPublicKey{Algorithm: jose.ES256})
	if _, err := set.Keys(t.Context(), "x", jose.ES256); err != nil {
		t.Fatal(err)
	}
}

func TestAPublishedKeyWithAnAlgorithmThatIsNoTextIsSkipped(t *testing.T) {
	t.Parallel()
	signer, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	raw, err := jose.MarshalJWK(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]any
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	members["alg"] = 5
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{members}})
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(time.Now, 10), time.Now)
	if _, err := set.Keys(t.Context(), "k1", jose.ES256); err == nil {
		t.Fatal("the key was used")
	}
}

// signOnly is a key set whose one key must not verify.
func signOnly(t *testing.T) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"keys": []any{withOps(t, "no", []string{"sign"})}})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func withOps(t *testing.T, id identifier.ZitadelKeyID, ops []string) map[string]any {
	t.Helper()
	signer, err := jose.FromCryptoSigner(ecKey(t), jose.ES256, id)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := jose.MarshalJWK(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]any
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	if ops != nil {
		members["key_ops"] = ops
	}
	return members
}

func TestAPublishedKeyWhoseKeyOpsLackVerifyIsSkipped(t *testing.T) {
	t.Parallel()
	keys := []any{withOps(t, "no", []string{"sign"}), withOps(t, "yes", []string{"verify"}), withOps(t, "plain", nil)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	set := jose.NewKeySet(server.Client(), address, port.NewMemoryCache(time.Now, 10), time.Now)
	found, err := set.Keys(t.Context(), "", jose.ES256)
	if err != nil || len(found) != 2 {
		t.Fatal(found, err)
	}
}

func TestKeysAreUsedFor24HoursAfterTheirFetch(t *testing.T) {
	t.Parallel()
	key := withOps(t, "k1", nil)
	var down atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{key}})
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	var seconds atomic.Int64
	clock := func() time.Time { return time.Unix(1000+seconds.Load(), 0) }
	shared := port.NewMemoryCache(clock, 10)
	first := jose.NewKeySet(server.Client(), address, shared, clock)
	second := jose.NewKeySet(server.Client(), address, shared, clock)
	get := func(set *jose.ZitadelKeySet) error {
		_, err := set.Keys(t.Context(), "k1", jose.ES256)
		return err
	}
	if err := get(first); err != nil {
		t.Fatal(err)
	}
	down.Store(true)
	seconds.Store(82_800)
	if err := get(second); err != nil {
		t.Fatal(err)
	}
	seconds.Store(86_399)
	if err := get(first); err != nil {
		t.Fatal(err)
	}
	seconds.Store(86_401)
	for _, set := range []*jose.ZitadelKeySet{first, second} {
		if err := get(set); !errors.Is(err, failure.CodeServerUnavailable) {
			t.Fatal(err)
		}
	}
}

type downCache struct{}

func (downCache) Get(context.Context, string) ([]byte, bool, error) {
	return nil, false, errors.New("down")
}

func (downCache) Put(context.Context, string, []byte, time.Duration) error {
	return errors.New("down")
}

func (downCache) AddIfAbsent(context.Context, string, time.Duration) (bool, error) {
	return false, errors.New("down")
}

func (downCache) AddWithinLimit(context.Context, string, time.Duration, port.ZitadelQuota) (port.ZitadelAddOutcome, error) {
	var none port.ZitadelAddOutcome
	return none, errors.New("down")
}

func TestKeySetWithAFailingCache(t *testing.T) {
	t.Parallel()
	signer, err := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	if err != nil {
		t.Fatal(err)
	}
	jwk, err := jose.MarshalJWK(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{json.RawMessage(jwk)}})
	}))
	defer server.Close()
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	set := jose.NewKeySet(server.Client(), address, downCache{}, time.Now)
	if _, err := set.Keys(t.Context(), "k1", jose.ES256); err != nil {
		t.Fatal(err)
	}
}
