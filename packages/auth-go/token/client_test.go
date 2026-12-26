package token_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.zitadel.com/auth/credential"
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
		if want := []string{"Bearer at", "", ""}[i]; string(body) != want {
			t.Error(url, string(body))
		}
	}
	if _, err := token.Client(static("at")).Get("http://api.example.com"); err == nil {
		t.Fatal("plain http")
	}
}
