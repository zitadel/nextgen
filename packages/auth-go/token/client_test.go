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

func TestClientSendsTheTokenToOneOriginOnly(t *testing.T) {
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
	for i, url := range []string{api.URL, api.URL + "/away", other.URL} {
		res, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if i == 1 {
			if res.StatusCode != http.StatusFound {
				t.Error("a redirect was followed", res.StatusCode)
			}
			continue
		}
		if want := []string{"Bearer at", "", ""}[i]; string(body) != want {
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

func TestClientSendsAProofAndTheNonce(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signed, err := jose.Parse(r.Header.Get("DPoP"))
		if err != nil || r.Header.Get("Authorization") != "DPoP at" || signed.Claims.String("ath") == "" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, signed.Claims.String("jti"))
		mu.Unlock()
		if signed.Claims.String("nonce") != "n-1" || r.URL.Path == "/always" {
			w.Header().Set("DPoP-Nonce", "n-1")
			w.Header().Set("WWW-Authenticate", `DPoP error="use_dpop_nonce", algs="ES256"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(body)
	}))
	defer api.Close()
	source := proven{static: "at", sender: dpopSender(t)}
	send := func(client *http.Client, path string, body io.Reader) (int, string, int) {
		before := len(seen)
		res, err := client.Post(api.URL+path, "text/plain", body)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		got, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(got), len(seen) - before
	}
	client := token.Client(source)
	// The first call learns the nonce and sends the body again.
	if status, body, calls := send(client, "/", strings.NewReader("order")); status != 200 || body != "order" || calls != 2 {
		t.Fatal(status, body, calls)
	}
	if status, _, calls := send(client, "/", strings.NewReader("order")); status != 200 || calls != 1 {
		t.Fatal(status, calls)
	}
	if status, _, calls := send(client, "/always", strings.NewReader("order")); status != 401 || calls != 2 {
		t.Fatal("retried more than once", status, calls)
	}
	// A body that cannot be read again is sent once.
	stream := struct{ io.Reader }{strings.NewReader("order")}
	if status, _, calls := send(token.Client(source), "/", stream); status != 401 || calls != 1 {
		t.Fatal(status, calls)
	}
	if len(slices.Compact(slices.Sorted(slices.Values(seen)))) != len(seen) {
		t.Error("a proof was used twice", seen)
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

func TestAProofIsNotSentToAnotherOriginThanTheResource(t *testing.T) {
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
