package token_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/proof"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/token"
)

type static string

func (s static) Token(context.Context) (credential.ZitadelAccessToken, error) {
	return credential.NewAccessToken(string(s))
}

type bound struct {
	static
	resource identifier.ZitadelResourceURL
}

func (b bound) Resource() identifier.ZitadelResourceURL { return b.resource }

func TestAddsTheTokenAndRefusesRedirects(t *testing.T) {
	t.Parallel()
	echo := func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.Header.Get("Authorization")) }
	other := httptest.NewServer(http.HandlerFunc(echo))
	defer other.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, other.URL, http.StatusFound)
			return
		}
		echo(w, r)
	}))
	defer api.Close()
	client := token.Client(static("at"))
	res, err := client.Get(api.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if string(body) != "Bearer at" {
		t.Error(string(body))
	}
	res, err = client.Get(api.URL + "/away")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Error("a redirect was followed", res.StatusCode)
	}
}

func TestNeverSendsTheTokenToAnotherOrigin(t *testing.T) {
	t.Parallel()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Authorization"))
	}))
	defer api.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Authorization"))
	}))
	defer other.Close()
	client := token.Client(bound{static: "at", resource: identifier.ZitadelResourceURL(api.URL)})
	res, err := client.Get(other.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if string(body) != "" {
		t.Error(string(body))
	}
}

func TestRefusesPlainHTTPAndKeepsOtherOriginsWithoutAToken(t *testing.T) {
	t.Parallel()
	echo := func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.Header.Get("Authorization")) }
	api := httptest.NewServer(http.HandlerFunc(echo))
	defer api.Close()
	other := httptest.NewServer(http.HandlerFunc(echo))
	defer other.Close()
	client := token.Client(static("at"))
	for url, want := range map[string]string{api.URL: "Bearer at", other.URL: ""} {
		res, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if string(body) != want {
			t.Error(url, string(body))
		}
	}
	if _, err := token.Client(static("at")).Get("http://api.example.com"); err == nil {
		t.Fatal("plain http")
	}
}

type proven struct {
	static
	sender proof.ZitadelProofSender
}

func (p proven) ProofSender() proof.ZitadelProofSender { return p.sender }

func dpopSender(t *testing.T) *proof.ZitadelDPoPSender {
	t.Helper()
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
	return sender
}

func proofAPI(t *testing.T, mu *sync.Mutex, seen *[]string) *httptest.Server {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signed, err := jose.Parse(r.Header.Get("DPoP"))
		if err != nil || r.Header.Get("Authorization") != "DPoP at" || signed.Claims.String("ath") == "" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		*seen = append(*seen, signed.Claims.String("jti"))
		mu.Unlock()
		if signed.Claims.String("nonce") != "n-1" || r.URL.Path == "/always" {
			w.Header().Set("DPoP-Nonce", "n-1")
			w.Header().Set("WWW-Authenticate", `DPoP error="use_dpop_nonce", algs="ES256"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(api.Close)
	return api
}

func sendCounted(t *testing.T, mu *sync.Mutex, seen *[]string, client *http.Client, url string, body io.Reader) (int, string, int) {
	t.Helper()
	mu.Lock()
	before := len(*seen)
	mu.Unlock()
	res, err := client.Post(url, "text/plain", body)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got, _ := io.ReadAll(res.Body)
	mu.Lock()
	calls := len(*seen) - before
	mu.Unlock()
	return res.StatusCode, string(got), calls
}

func TestAppliesAProof(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	api := proofAPI(t, &mu, &seen)
	client := token.Client(proven{static: "at", sender: dpopSender(t)})
	status, body, _ := sendCounted(t, &mu, &seen, client, api.URL, strings.NewReader("order"))
	if status != 200 || body != "order" {
		t.Fatal(status, body)
	}
}

func TestAddsTheProofOfTheApplicationToAnAuthorizedFetch(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	api := proofAPI(t, &mu, &seen)
	client := token.Client(proven{static: "at", sender: dpopSender(t)})
	status, _, calls := sendCounted(t, &mu, &seen, client, api.URL, strings.NewReader("order"))
	if status != 200 || calls != 2 {
		t.Fatal(status, calls)
	}
}

func TestLearnsTheNonceSendsTheBodyAgainAndKeepsTheNonce(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	api := proofAPI(t, &mu, &seen)
	client := token.Client(proven{static: "at", sender: dpopSender(t)})
	// The first call learns the nonce and sends the body again.
	if status, body, calls := sendCounted(t, &mu, &seen, client, api.URL+"/", strings.NewReader("order")); status != 200 || body != "order" || calls != 2 {
		t.Fatal(status, body, calls)
	}
	if status, _, calls := sendCounted(t, &mu, &seen, client, api.URL+"/", strings.NewReader("order")); status != 200 || calls != 1 {
		t.Fatal(status, calls)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(slices.Compact(slices.Sorted(slices.Values(seen)))) != len(seen) {
		t.Error("a proof was used twice", seen)
	}
}

func TestTriesOnlyOnceMore(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	api := proofAPI(t, &mu, &seen)
	client := token.Client(proven{static: "at", sender: dpopSender(t)})
	if status, _, calls := sendCounted(t, &mu, &seen, client, api.URL+"/always", strings.NewReader("order")); status != 401 || calls != 2 {
		t.Fatal("retried more than once", status, calls)
	}
}

func TestSendsOnlyOnce(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	api := proofAPI(t, &mu, &seen)
	client := token.Client(proven{static: "at", sender: dpopSender(t)})
	// A body that cannot be read again is sent once.
	stream := struct{ io.Reader }{strings.NewReader("order")}
	if status, _, calls := sendCounted(t, &mu, &seen, client, api.URL+"/", stream); status != 401 || calls != 1 {
		t.Fatal(status, calls)
	}
}

func TestAProofNeverGoesToAnotherOrigin(t *testing.T) {
	t.Parallel()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Authorization")+r.Header.Get("DPoP"))
	}))
	defer other.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer api.Close()
	res, err := token.Client(proven{static: "at", sender: dpopSender(t)}).Get(api.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusFound {
		t.Fatal("a redirect was followed", res.StatusCode)
	}
}

type resourced struct {
	proven
	resource identifier.ZitadelResourceURL
}

func (r resourced) Resource() identifier.ZitadelResourceURL { return r.resource }

func TestSendsNeitherTheTokenNorAProofThere(t *testing.T) {
	t.Parallel()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Authorization")+r.Header.Get("DPoP"))
	}))
	defer other.Close()
	source := resourced{proven: proven{static: "at", sender: dpopSender(t)}, resource: "https://api.example.com"}
	res, err := token.Client(source).Get(other.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if body, _ := io.ReadAll(res.Body); string(body) != "" {
		t.Fatal("a token or a proof went to another origin", string(body))
	}
}
