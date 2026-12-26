package authspec_test

import (
	"net/http"
	"testing"

	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/resource"
)

func TestARefusalHasProblemDetails(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource(api, resource.WithProblemDetails())
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/api", guard.Middleware(protected.Guard())(whoami))
	res, body := a.get(t, "/api")
	if res.StatusCode != http.StatusUnauthorized || res.Header.Get("Content-Type") != "application/problem+json" {
		t.Fatal(res.StatusCode, res.Header, body)
	}
}

func TestARefusalHasNoBodyWithoutTheOption(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource(api)
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/api", guard.Middleware(protected.Guard())(whoami))
	if res, body := a.get(t, "/api"); res.StatusCode != http.StatusUnauthorized || body != "" {
		t.Fatal(res.StatusCode, body)
	}
}
