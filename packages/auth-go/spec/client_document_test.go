package authspec_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/client"
)

func TestIsServedAtItsOwnAddress(t *testing.T) {
	t.Parallel()
	const address = "https://app.example.com/oauth/client.json"
	document, err := client.NewClientDocument(address, client.ZitadelClientInfo{
		Name: "Orders", RedirectURLs: []string{"https://app.example.com/callback"},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t, "zitadel")
	a.mux.Handle("/oauth/client.json", document)
	res, body := a.get(t, "/oauth/client.json")
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil || res.StatusCode != http.StatusOK || got["client_id"] != address {
		t.Fatal(res.StatusCode, body, err)
	}
}

func TestCannotUseAsClientID(t *testing.T) {
	t.Parallel()
	info := client.ZitadelClientInfo{Name: "Orders", RedirectURLs: []string{"https://app.example.com/callback"}}
	for _, address := range []string{"http://app.example.com/client.json", "https://app.example.com"} {
		if _, err := client.NewClientDocument(address, info); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(address, err)
		}
	}
}

func TestServesTheDocumentOnlyForReading(t *testing.T) {
	t.Parallel()
	const address = "https://app.example.com/oauth/client.json"
	document, err := client.NewClientDocument(address, client.ZitadelClientInfo{
		Name: "Orders", RedirectURLs: []string{"https://app.example.com/callback"},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, address, nil)
	recorder := httptest.NewRecorder()
	document.ServeHTTP(recorder, request)
	if recorder.Code < http.StatusBadRequest {
		t.Fatal(recorder.Code)
	}
}
