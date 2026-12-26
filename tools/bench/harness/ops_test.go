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

// TestLoginClassifiesErrorDetails: a refused password is a 403 error-details
// body, and becomes an OpError of the verify carrying its code and status class.
func TestLoginClassifiesErrorDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/projects/p/sign_ins" {
			_, _ = w.Write([]byte(`{"attempt_id":"att_1","state":"in_progress","actions":[]}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":"sign_in.refused","message":"The sign-in was refused."}`))
	}))
	defer srv.Close()

	_, err := Login(t.Context(), newClient(t, srv), Target{ProjectID: "p", Origin: "http://localhost:3000", Email: "nobody", Password: "wrong"})
	oe := opError(t, err)
	if oe.Op != OpVerifyPassword || oe.Status != 403 || oe.Code != "sign_in.refused" || oe.StatusClass() != "4xx" {
		t.Errorf("classified as %+v", oe)
	}
}

// TestLoginClassifiesUnfinishedSignIn: a sign-in the password alone does not
// finish is a 200, and must count as a failure of the verify.
func TestLoginClassifiesUnfinishedSignIn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"attempt_id":"att_1","state":"in_progress","actions":[]}`))
	}))
	defer srv.Close()

	_, err := Login(t.Context(), newClient(t, srv), Target{ProjectID: "p", Origin: "http://localhost:3000", Email: "somebody", Password: "right"})
	oe := opError(t, err)
	if oe.Op != OpVerifyPassword || oe.Status != 200 || oe.Code != CodeUnexpectedResponse || oe.StatusClass() != "2xx" {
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
// its status (403 on GET /users/{id}, 500 on POST /sign_ins) or not (429,
// which the client returns as its error).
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
		{"create_sign_in 500", 500, "internal", func(c *api.Client) error {
			_, err := Login(t.Context(), c, Target{ProjectID: "p", Origin: "http://localhost:3000"})
			return err
		}, OpCreateSignIn},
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
