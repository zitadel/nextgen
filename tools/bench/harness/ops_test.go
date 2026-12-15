package harness

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	api "go.zitadel.com/zitadel/v5/api"
)

func newClient(t *testing.T, srv *httptest.Server) *api.Client {
	t.Helper()
	//egress:allow test client against an httptest server
	c, err := api.New(srv.URL, NewCredentials("secret"), api.WithClient(http.DefaultClient))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func opError(t *testing.T, err error) *OpError {
	t.Helper()
	oe, ok := errors.AsType[*OpError](err)
	if !ok {
		t.Fatalf("error %v (%T) is not an *OpError", err, err)
	}
	return oe
}

// TestLoginClassifiesErrorDetails: a 400 error-details body on POST /flows
// becomes an OpError carrying the body's code and the status class.
func TestLoginClassifiesErrorDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"flow.invalid_purpose","message":"unknown purpose"}`))
	}))
	defer srv.Close()

	_, err := Login(t.Context(), newClient(t, srv), Target{ProjectID: "p"})
	oe := opError(t, err)
	if oe.Op != OpCreateFlow || oe.Status != 400 || oe.Code != "flow.invalid_purpose" || oe.StatusClass() != "4xx" {
		t.Errorf("classified as %+v", oe)
	}
}

// TestLoginClassifiesStepError: a rejected input is a 200 that re-serves
// the step with an error key, and must count as a failure of the submit.
func TestLoginClassifiesStepError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		http.SetCookie(w, &http.Cookie{Name: "_zflow_flow_1", Value: "sealed", Path: "/"})
		if r.URL.Path == "/api/v1/projects/p/flows" {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"flow_1","session_id":"sess_1","step":{"name":"identifier","type":"form","fields":[],"actions":[],"gates":{}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"flow_1","session_id":"sess_1","step":{"name":"identifier","type":"form","error":"error.email_invalid","fields":[],"actions":[],"gates":{}}}`))
	}))
	defer srv.Close()

	_, err := Login(t.Context(), newClient(t, srv), Target{ProjectID: "p", Email: "nobody"})
	oe := opError(t, err)
	if oe.Op != OpSubmitIdent || oe.Status != 200 || oe.Code != CodeStepError || oe.StatusClass() != "2xx" {
		t.Errorf("classified as %+v", oe)
	}
}

// TestGetUserClassifiesUnauthorized: the aliased error-details types still
// yield the body's code.
func TestGetUserClassifiesUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"auth.unauthorized","message":"Missing or invalid session token."}`))
	}))
	defer srv.Close()

	_, err := GetUser(t.Context(), newClient(t, srv), Target{UserID: "user_1"})
	oe := opError(t, err)
	if oe.Op != OpGetUser || oe.Status != 401 || oe.Code != "auth.unauthorized" {
		t.Errorf("classified as %+v", oe)
	}
}

// TestClassifyTransport: no response at all is status 0, class "0".
func TestClassifyTransport(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	_, err := GetUser(t.Context(), newClient(t, srv), Target{UserID: "user_1"})
	oe := opError(t, err)
	if oe.Status != 0 || oe.Code != CodeTransport || oe.StatusClass() != "0" {
		t.Errorf("classified as %+v", oe)
	}
}

// TestClassifiesDefaultErrorResponse: an error response keeps the server's
// code instead of collapsing to unexpected_response, whether the spec lists
// its status (403 on GET /users/{id}, 500 on POST /flows) or not (429, which
// the client returns as its error).
func TestClassifiesDefaultErrorResponse(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		code   string
		call   func(c *api.Client) error
		op     string
	}{
		{"get_user 403", 403, "user.permission_denied", func(c *api.Client) error {
			_, err := GetUser(t.Context(), c, Target{UserID: "user_1"})
			return err
		}, OpGetUser},
		{"create_flow 500", 500, "internal", func(c *api.Client) error {
			_, err := Login(t.Context(), c, Target{ProjectID: "p"})
			return err
		}, OpCreateFlow},
		{"get_user 429, a status the spec does not list", 429, "req.rate_limited", func(c *api.Client) error {
			_, err := GetUser(t.Context(), c, Target{UserID: "user_1"})
			return err
		}, OpGetUser},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"code":"` + tc.code + `","message":"nope"}`))
			}))
			defer srv.Close()
			oe := opError(t, tc.call(newClient(t, srv)))
			if oe.Op != tc.op || oe.Status != tc.status || oe.Code != tc.code || oe.Err == nil || oe.Err.Error() != "nope" {
				t.Errorf("classified as %+v", oe)
			}
		})
	}
}

// TestFlowCookieSkipsTheCookiesStartingAFlowDeletes: the k6 module rebuilds
// Set-Cookie from a map, so a deletion of an older flow's cookie can come
// first. The live cookie is the one with a value.
func TestFlowCookieSkipsTheCookiesStartingAFlowDeletes(t *testing.T) {
	got, err := flowCookie([]string{
		"_zflow_flow_old=; Path=/; Max-Age=0",
		"_zflow_flow_new=sealed; Path=/; HttpOnly",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "_zflow_flow_new" || got.Value != "sealed" {
		t.Fatalf("flow cookie = %s=%s, want _zflow_flow_new=sealed", got.Name, got.Value)
	}
	if _, err := flowCookie([]string{"_zflow_flow_old=; Path=/; Max-Age=0"}); err == nil {
		t.Fatal("a response that only deletes flow cookies carried a flow cookie")
	}
}
