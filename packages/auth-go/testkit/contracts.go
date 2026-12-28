package testkit

// The contract tests. Every implementation of an interface of the library must
// pass the contract of that interface, also the ones of an application.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/jwk"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/token"
)

// name makes a key that no other run has used, so that a shared store can be
// tested more than once.
func name(t *testing.T, key string) string {
	sum := sha256.Sum256([]byte(t.Name() + time.Now().String() + key))
	return "contract:" + hex.EncodeToString(sum[:8]) + ":" + key
}

// TestCache is the contract of port.ZitadelCache.
func TestCache(t *testing.T, newCache func(t *testing.T) port.ZitadelCache) {
	t.Run("a missing key is not found", func(t *testing.T) {
		if _, found, err := newCache(t).Get(t.Context(), name(t, "missing")); found || err != nil {
			t.Fatal(found, err)
		}
	})
	t.Run("a value is read until it expires", func(t *testing.T) {
		c, key := newCache(t), name(t, "value")
		if err := c.Put(t.Context(), key, []byte("v"), time.Second); err != nil {
			t.Fatal(err)
		}
		if value, found, err := c.Get(t.Context(), key); !found || err != nil || string(value) != "v" {
			t.Fatal(string(value), found, err)
		}
		time.Sleep(1100 * time.Millisecond)
		if _, found, err := c.Get(t.Context(), key); found || err != nil {
			t.Fatal(found, err)
		}
	})
	t.Run("one of 1000 parallel adds wins", func(t *testing.T) {
		c, key := newCache(t), name(t, "add")
		var added atomic.Int32
		var wg sync.WaitGroup
		for range 1000 {
			wg.Go(func() {
				ok, err := c.AddIfAbsent(context.Background(), key, time.Minute)
				if err != nil {
					t.Error(err)
				}
				if ok {
					added.Add(1)
				}
			})
		}
		wg.Wait()
		if added.Load() != 1 {
			t.Fatal(added.Load())
		}
	})
	t.Run("adds exactly the limit of 100 parallel keys of one owner", func(t *testing.T) {
		c, quota := newCache(t), port.ZitadelQuota{Owner: name(t, "owner"), Limit: 10}
		var added, over atomic.Int32
		var wg sync.WaitGroup
		for i := range 100 {
			key := name(t, "key"+strconv.Itoa(i))
			wg.Go(func() {
				outcome, err := c.AddWithinLimit(context.Background(), key, time.Minute, quota)
				if err != nil {
					t.Error(err)
				}
				switch outcome {
				case port.OutcomeAdded:
					added.Add(1)
				case port.OutcomeOverLimit:
					over.Add(1)
				}
			})
		}
		wg.Wait()
		if added.Load() != 10 || over.Load() != 90 {
			t.Fatal(added.Load(), over.Load())
		}
	})
	t.Run("finds a present key at the limit and keeps other owners free", func(t *testing.T) {
		c, key := newCache(t), name(t, "key")
		quota := port.ZitadelQuota{Owner: name(t, "owner"), Limit: 1}
		other := port.ZitadelQuota{Owner: name(t, "other"), Limit: 1}
		for i, step := range []struct {
			key   string
			quota port.ZitadelQuota
			want  port.ZitadelAddOutcome
		}{
			{key, quota, port.OutcomeAdded},
			{key, quota, port.OutcomePresent},
			{name(t, "second"), quota, port.OutcomeOverLimit},
			{key, quota, port.OutcomePresent},
			{name(t, "third"), other, port.OutcomeAdded},
		} {
			outcome, err := c.AddWithinLimit(t.Context(), step.key, time.Minute, step.quota)
			if err != nil || outcome != step.want {
				t.Fatal(i, outcome, err)
			}
		}
	})
	t.Run("does not count an expired key", func(t *testing.T) {
		c, quota := newCache(t), port.ZitadelQuota{Owner: name(t, "owner"), Limit: 1}
		if _, err := c.AddWithinLimit(t.Context(), name(t, "first"), time.Second, quota); err != nil {
			t.Fatal(err)
		}
		time.Sleep(1100 * time.Millisecond)
		outcome, err := c.AddWithinLimit(t.Context(), name(t, "next"), time.Second, quota)
		if err != nil || outcome != port.OutcomeAdded {
			t.Fatal(outcome, err)
		}
	})
}

// TestClock is the contract of a clock, such as port.ZitadelServices.Clock: it
// gives the current time, which does not go back.
func TestClock(t *testing.T, newClock func(t *testing.T) func() time.Time) {
	clock := newClock(t)
	first := clock()
	time.Sleep(5 * time.Millisecond)
	if clock().Before(first) {
		t.Error("the time goes back")
	}
}

// TestLocker is the contract of port.ZitadelLocker: 200 jobs on one key all
// run, and never two at once.
func TestLocker(t *testing.T, newLocker func(t *testing.T) port.ZitadelLocker) {
	locker, key := newLocker(t), name(t, "lock")
	var running, ran atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			err := locker.WithLock(context.Background(), key, time.Minute, func(context.Context) error {
				if running.Add(1) != 1 {
					t.Error("two jobs at once")
				}
				ran.Add(1)
				running.Add(-1)
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if ran.Load() != 200 {
		t.Fatal(ran.Load())
	}
	// A job that holds the lock longer than the lease is cancelled.
	err := locker.WithLock(t.Context(), key, 50*time.Millisecond, func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(5 * time.Second):
			return errors.New("the lease ended and the job was not cancelled")
		}
	})
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && failure.CodeOf(err) == "" {
		t.Fatal(err)
	}
	want := errors.New("job failed")
	if err := locker.WithLock(t.Context(), key, time.Minute, func(context.Context) error { return want }); !errors.Is(err, want) {
		t.Fatal("the error of the job is lost:", err)
	}
}

// TestSigner is the contract of jose.ZitadelSigner: its signatures verify with
// its public key.
func TestSigner(t *testing.T, signer jose.ZitadelSigner) {
	key := signer.PublicKey()
	algorithm, found := jose.StandardAlgorithms().Find(key.Algorithm)
	if !found {
		t.Fatal("unknown algorithm", key.Algorithm)
	}
	data := []byte("header.payload")
	signature, err := signer.Sign(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	TestAlgorithm(t, algorithm, key, data, signature)
	// An ECDSA signature is r and s side by side (RFC 7518), not DER.
	if ec, ok := key.Key.(*ecdsa.PublicKey); ok {
		if size := 2 * ((ec.Curve.Params().BitSize + 7) / 8); len(signature) != size {
			t.Error("signature length", len(signature), "want", size)
		}
	}
	testPublishedVectors(t)
}

// testPublishedVectors checks the form of a signature against the examples of
// RFC 7515 appendix A.3 and RFC 8037 appendix A.4.
func testPublishedVectors(t *testing.T) {
	t.Helper()
	for _, v := range []struct{ key, input, signature string }{
		{
			`{"kty":"EC","crv":"P-256","alg":"ES256","x":"f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU","y":"x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"}`,
			"eyJhbGciOiJFUzI1NiJ9.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ",
			"DtEhU3ljbEg8L38VWAfUAqOyKAM6-Xx-F4GawxaepmXFCgfTjDxw5djxLa8ISlSApmWQxfKTUJqPP3-Kg6NU1Q",
		},
		{
			`{"kty":"OKP","crv":"Ed25519","alg":"EdDSA","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`,
			"eyJhbGciOiJFZERTQSJ9.RXhhbXBsZSBvZiBFZDI1NTE5IHNpZ25pbmc",
			"hgyY0il_MGCjP0JzlnLWG1PPOt7-09PGcvMg3AIbQR6dWbhijcNR4ki4iylGjg5BhVsPt9g7sVvpAr_MuM0KAg",
		},
	} {
		var members map[string]any
		if err := json.Unmarshal([]byte(v.key), &members); err != nil {
			t.Fatal(err)
		}
		public, ok := jwk.Parse(members)
		name, _ := members["alg"].(string)
		algorithm, found := jose.StandardAlgorithms().Find(name)
		if !ok || !found {
			t.Fatal("unknown key or algorithm", name)
		}
		signature, err := base64.RawURLEncoding.DecodeString(v.signature)
		if err != nil {
			t.Fatal(err)
		}
		TestAlgorithm(t, algorithm, jose.ZitadelPublicKey{Key: public, Algorithm: algorithm.Name()}, []byte(v.input), signature)
	}
}

// TestAlgorithm is the contract of jose.ZitadelAlgorithm, with a valid
// signature of the data.
func TestAlgorithm(t *testing.T, algorithm jose.ZitadelAlgorithm, key jose.ZitadelPublicKey, data, signature []byte) {
	if algorithm.Name() == "" || algorithm.Name() == "none" {
		t.Fatal("name", algorithm.Name())
	}
	if err := algorithm.Verify(key, data, signature); err != nil {
		t.Fatal("a valid signature is refused:", err)
	}
	changed := slices.Clone(signature)
	changed[len(changed)/2] ^= 1
	if algorithm.Verify(key, data, changed) == nil {
		t.Error("a changed signature passes")
	}
	if algorithm.Verify(key, append(slices.Clone(data), 'x'), signature) == nil {
		t.Error("changed data passes")
	}
	if algorithm.Verify(key, data, nil) == nil {
		t.Error("an empty signature passes")
	}
}

// TestDecrypter is the contract of jose.ZitadelDecrypter, with a token for its
// key.
func TestDecrypter(t *testing.T, decrypter jose.ZitadelDecrypter, jwe, plaintext []byte) {
	got, err := decrypter.Decrypt(t.Context(), jwe)
	if err != nil || !bytes.Equal(got, plaintext) {
		t.Fatal(string(got), err)
	}
	changed := slices.Clone(jwe)
	at := bytes.LastIndexByte(changed, '.') + 3
	if changed[at] == 'A' {
		changed[at] = 'B'
	} else {
		changed[at] = 'A'
	}
	for _, bad := range [][]byte{changed, []byte("a.b.c.d.e"), nil} {
		if _, err := decrypter.Decrypt(t.Context(), bad); err == nil {
			t.Error("a changed token is opened:", string(bad))
		}
	}
}

// TestCredential is the contract of credential.ZitadelCredential: it adds the
// proof to a copy and never changes its input.
func TestCredential(t *testing.T, c credential.ZitadelCredential) {
	endpoint, _ := url.Parse("https://id.example.com/oauth/v2/token")
	form := url.Values{"grant_type": {"client_credentials"}}
	header := http.Header{}
	request := credential.ZitadelTokenRequest{Endpoint: endpoint, Issuer: "https://id.example.com", ClientID: "app",
		Form: form, Header: header, Now: time.Now()}
	for range 2 {
		out, err := c.Authenticate(t.Context(), request)
		if err != nil {
			t.Fatal(err)
		}
		if out.Form.Get("grant_type") != "client_credentials" || out.Endpoint.String() != endpoint.String() {
			t.Fatal("the request is lost", out.Form)
		}
		if len(form) != 1 || len(header) != 0 {
			t.Fatal("the input is changed", form, header)
		}
	}
}

// TestProofSender is the contract of proof.ZitadelProofSender.
func TestProofSender(t *testing.T, sender proof.ZitadelProofSender) {
	access, _ := credential.NewAccessToken("access")
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://api.example.com/orders?page=1", strings.NewReader(`{"a":1}`))
	before := request.Header.Clone()
	out, err := sender.Prove(request, &access, "nonce")
	if err != nil {
		t.Fatal(err)
	}
	if !maps.EqualFunc(before, request.Header, slices.Equal) {
		t.Error("the input is changed")
	}
	if maps.EqualFunc(before, out.Header, slices.Equal) {
		t.Error("no proof is added")
	}
	if out.Method != request.Method || out.URL.String() != request.URL.String() {
		t.Error("the request is changed", out.Method, out.URL)
	}
}

// TestProofChecker is the contract of proof.ZitadelProofChecker. proven builds a
// fresh request with a valid proof for the claims.
func TestProofChecker(t *testing.T, checker proof.ZitadelProofChecker, claims jose.ZitadelClaims, proven func() *http.Request) {
	if _, err := checker.Check(proven(), claims); err != nil {
		t.Fatal("a valid proof is refused:", err)
	}
	other := proven()
	other.Method = http.MethodDelete
	bare := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.example.com/", nil)
	for label, r := range map[string]*http.Request{"changed method": other, "no proof": bare} {
		if _, err := checker.Check(r, claims); failure.CodeOf(err) == "" {
			t.Error(label, "passes or has no code:", err)
		}
	}
}

// TestAuthorizeStep is the contract of authorize.ZitadelAuthorizeStep: what it
// prepares, it accepts, and it keeps the parameters of earlier steps.
func TestAuthorizeStep(t *testing.T, step authorize.ZitadelAuthorizeStep) {
	in := authorize.ZitadelAuthorizeRequest{Params: url.Values{"client_id": {"app"}}}
	out, err := step.Prepare(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Params.Get("client_id") != "app" {
		t.Error("a parameter is lost")
	}
	answer := authorize.ZitadelAuthorizeAnswer{Params: url.Values{"code": {"c"}, "state": {out.State}},
		State: out.State, Nonce: out.Nonce, Verifier: out.Verifier, Issuer: "https://id.example.com"}
	if _, err := step.Accept(t.Context(), answer); err != nil {
		t.Error("its own answer is refused:", err)
	}
}

// TestGrant is the contract of grant.ZitadelGrant.
func TestGrant(t *testing.T, g grant.ZitadelGrant) {
	for range 2 {
		form, err := g.Parameters(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if form.Get("grant_type") == "" {
			t.Fatal("no grant_type")
		}
		for _, secret := range []string{"client_id", "client_secret", "client_assertion"} {
			if form.Has(secret) {
				t.Error("the credential adds", secret, "and the grant does not")
			}
		}
	}
}

// TestTokenSource is the contract of token.ZitadelTokenSource.
func TestTokenSource(t *testing.T, source token.ZitadelTokenSource) {
	for range 2 {
		access, err := source.Token(t.Context())
		if err != nil || access.IsZero() {
			t.Fatal(err)
		}
	}
}

// TestLoginHook is the contract of login.ZitadelLoginHook: it keeps the user,
// or refuses with an error of the library.
func TestLoginHook(t *testing.T, hook login.ZitadelLoginHook) {
	s := NewFakeUser("ada").Session()
	out, err := hook.AfterLogin(t.Context(), s)
	if err != nil {
		if failure.CodeOf(err) == "" {
			t.Fatal("a refusal has a code, such as failure.LoginRefused:", err)
		}
		return
	}
	if out.UserID != s.UserID || out.ID != s.ID {
		t.Fatal("another session", out.UserID, out.ID)
	}
}

func withCookies(t *testing.T, cookies []*http.Cookie) *http.Request {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	for _, c := range cookies {
		if c.MaxAge >= 0 && c.Value != "" {
			r.AddCookie(c)
		}
	}
	return r
}

// TestSessionSource is the contract of session.ZitadelUserSessionSource.
func TestSessionSource(t *testing.T, source session.ZitadelUserSessionSource) {
	if _, found, err := source.Load(withCookies(t, nil)); found || err != nil {
		t.Fatal("a session without a cookie", err)
	}
	user := NewFakeUser("ada")
	cookies, err := source.Save(t.Context(), user.Session())
	if err != nil || len(cookies) == 0 {
		t.Fatal(cookies, err)
	}
	for _, c := range cookies {
		if !c.HttpOnly || c.Path != "/" || c.Domain != "" {
			t.Error("cookie attributes", c.Name)
		}
	}
	loaded, found, err := source.Load(withCookies(t, cookies))
	if !found || err != nil || loaded.UserID != user.ID {
		t.Fatal(found, loaded.UserID, err)
	}
	ended, err := source.End(t.Context(), loaded)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(ended, func(c *http.Cookie) bool { return c.MaxAge < 0 }) {
		t.Error("the cookie is not cleared")
	}
}

func record(t *testing.T, id string) session.ZitadelUserSessionRecord {
	return session.ZitadelUserSessionRecord{
		ID: identifier.ZitadelSessionID(name(t, id)), UserID: identifier.ZitadelUserID(name(t, "user")),
		ServerSessionID: identifier.ZitadelServerSessionID(name(t, "sid-"+id)),
		Data:            "sealed", ExpiresAt: time.Now().Add(time.Hour),
	}
}

// TestSessionStore is the contract of session.ZitadelUserSessionStore.
func TestSessionStore(t *testing.T, newStore func(t *testing.T) session.ZitadelUserSessionStore) {
	s, one := newStore(t), record(t, "one")
	found := func() (session.ZitadelUserSessionRecord, bool) {
		t.Helper()
		r, ok, err := s.Read(t.Context(), one.ID)
		if err != nil {
			t.Fatal(err)
		}
		return r, ok
	}
	update := func() bool {
		t.Helper()
		ok, err := s.UpdateIfPresent(t.Context(), one)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if _, ok := found(); ok || update() {
		t.Fatal("a record that was never created")
	}
	if err := s.Create(t.Context(), one); err != nil {
		t.Fatal(err)
	}
	if r, ok := found(); !ok || r.UserID != one.UserID || r.Data != one.Data {
		t.Fatal(r, ok)
	}
	one.Data = "renewed"
	if !update() {
		t.Fatal("no update")
	}
	if r, _ := found(); r.Data != "renewed" {
		t.Fatal(r.Data)
	}
	for range 2 {
		if err := s.Delete(t.Context(), one.ID); err != nil {
			t.Fatal(err)
		}
	}
	// A renewal that ends after a logout must not bring the session back.
	if update() {
		t.Fatal("updated a deleted session")
	}
	if _, ok := found(); ok {
		t.Fatal("the session is back")
	}
}

// ZitadelIndexedStore is a store that back-channel logout can use.
type ZitadelIndexedStore interface {
	session.ZitadelUserSessionStore
	session.ZitadelSessionIndex
}

// TestSessionIndex is the contract of session.ZitadelSessionIndex.
func TestSessionIndex(t *testing.T, newStore func(t *testing.T) ZitadelIndexedStore) {
	s := newStore(t)
	one, two, other := record(t, "one"), record(t, "two"), record(t, "other")
	two.UserID = one.UserID
	other.UserID = identifier.ZitadelUserID(name(t, "someone-else"))
	for _, r := range []session.ZitadelUserSessionRecord{one, two, other} {
		if err := s.Create(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	check := func(label string, want ...bool) {
		t.Helper()
		for i, r := range []session.ZitadelUserSessionRecord{one, two, other} {
			if _, ok, err := s.Read(t.Context(), r.ID); err != nil || ok != want[i] {
				t.Error(label, i, ok, err)
			}
		}
	}
	if err := s.DeleteByServerSession(t.Context(), one.ServerSessionID); err != nil {
		t.Fatal(err)
	}
	check("by server session", false, true, true)
	if err := s.DeleteByUser(t.Context(), one.UserID); err != nil {
		t.Fatal(err)
	}
	check("by user", false, false, true)
	if err := s.DeleteByUser(t.Context(), "nobody"); err != nil {
		t.Error(err)
	}
}

// TestLogoutReceiver is the contract of logout.ZitadelLogoutReceiver: it refuses
// what is not a logout message.
func TestLogoutReceiver(t *testing.T, receiver logout.ZitadelLogoutReceiver) {
	for label, r := range map[string]*http.Request{
		"a page load": httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil),
		"no token":    form(t, ""),
		"nonsense":    form(t, "logout_token=nonsense"),
		"not signed":  form(t, "logout_token=eyJhbGciOiJub25lIn0.e30."),
	} {
		w := httptest.NewRecorder()
		receiver.ServeHTTP(w, r)
		if w.Code < http.StatusBadRequest {
			t.Error(label, w.Code)
		}
	}
}

func form(t *testing.T, body string) *http.Request {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

// TestTokenVerifier is the contract of dialect.ZitadelTokenVerifier, with a token
// that meets the expectation.
func TestTokenVerifier(t *testing.T, verifier dialect.ZitadelTokenVerifier, valid credential.ZitadelAccessToken, want dialect.ZitadelExpectation) {
	principal, err := verifier.Verify(t.Context(), valid, want)
	if err != nil || principal.IsZero() {
		t.Fatal(err)
	}
	other := want
	other.Audiences = []identifier.ZitadelAudience{"https://another.example.com"}
	if _, err := verifier.Verify(t.Context(), valid, other); err == nil {
		t.Error("a token for another audience passes")
	}
	nonsense, _ := credential.NewAccessToken("nonsense")
	if _, err := verifier.Verify(t.Context(), nonsense, want); failure.CodeOf(err) == "" {
		t.Error("nonsense passes or has no code:", err)
	}
}

// TestDecider is the contract of permission.ZitadelDecider: one answer for each
// question, in order, and the same answers again.
func TestDecider(t *testing.T, decider permission.ZitadelDecider, questions []permission.ZitadelQuestion) {
	if answers, err := decider.Decide(t.Context(), nil); err != nil || len(answers) != 0 {
		t.Fatal("no question", answers, err)
	}
	first, err := decider.Decide(t.Context(), questions)
	if err != nil || len(first) != len(questions) {
		t.Fatal(first, err)
	}
	again, err := decider.Decide(t.Context(), questions)
	if err != nil || !slices.Equal(first, again) {
		t.Fatal(again, err)
	}
}

// TestGuard is the contract of guard.ZitadelGuard: a request without a session
// or a token does not pass, and gets an answer.
func TestGuard(t *testing.T, g guard.ZitadelGuard) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r := httptest.NewRequestWithContext(t.Context(), method, "/private", nil)
		result := g.Decide(r)
		if result.Allowed() {
			t.Fatal(method, "passes without a caller")
		}
		w := httptest.NewRecorder()
		result.Write(w, r)
		if w.Code < http.StatusMultipleChoices {
			t.Fatal(method, "no answer", w.Code)
		}
	}
}

// TestDialect is the contract of dialect.ZitadelDialect.
func TestDialect(t *testing.T, d dialect.ZitadelDialect) {
	access, _ := credential.NewAccessToken("t")
	p, err := d.Principal(jose.ZitadelClaims{"sub": "ada"}, access)
	if err != nil || p.ID() != "ada" {
		t.Fatal(p, err)
	}
	if _, err := d.Principal(jose.ZitadelClaims{}, access); err == nil {
		t.Error("claims without sub give a caller")
	}
	if slices.Contains(d.Scopes("", "", nil), "") {
		t.Error("an empty scope")
	}
}
