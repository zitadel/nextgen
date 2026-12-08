package cell

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCreateTellsAFailedSessionCheckFromARefusedSession: creating a project
// with the console's cookie asks the control plane's own /platform/me who the
// person is. Its database moving in a switchover made that a 500, which was
// answered 401, and the console dropped its cookies. A /platform/me that could
// not answer is now 503 (retried); only one that refused the session is 401.
func TestCreateTellsAFailedSessionCheckFromARefusedSession(t *testing.T) {
	for _, c := range []struct {
		me         int
		wantStatus int
		wantCode   string
		wantReason string
	}{
		// The caller reads the API's own codes; this package's is the reason.
		{me: http.StatusInternalServerError, wantStatus: http.StatusServiceUnavailable, wantCode: "unavailable", wantReason: "cell.session_unavailable"},
		{me: http.StatusServiceUnavailable, wantStatus: http.StatusServiceUnavailable, wantCode: "unavailable", wantReason: "cell.session_unavailable"},
		{me: http.StatusUnauthorized, wantStatus: http.StatusUnauthorized, wantCode: "auth.unauthorized", wantReason: "cell.session"},
	} {
		created := false
		cp := &controlPlane{cfg: Config{Cells: []string{"eu1"}}, next: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == apiPrefix+"/platform/me" {
				w.WriteHeader(c.me)
				return
			}
			created = true
			w.WriteHeader(http.StatusCreated)
		})}
		req := httptest.NewRequest(http.MethodPost, "https://cloud.example/api/v1/projects", nil)
		req.Header.Set("Origin", "https://cloud.example")
		req.AddCookie(&http.Cookie{Name: "zitadel_session", Value: "session"})
		rec := httptest.NewRecorder()
		cp.ServeHTTP(rec, req)

		require.Equal(t, c.wantStatus, rec.Code, "users/me answered %d", c.me)
		var body struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Details map[string]string `json:"details"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, c.wantCode, body.Code)
		assert.Equal(t, c.wantReason, body.Details["reason"])
		// No word of how the regions are wired reaches the caller.
		assert.NotRegexp(t, `(?i)\b(cell|hop|control plane|lead)\b`, body.Message)
		assert.False(t, created)
		if c.wantStatus == http.StatusServiceUnavailable {
			assert.Equal(t, "1", rec.Header().Get("Retry-After"))
		}
	}
}

// TestErrorsACallerMeetsAreInTheAPIsWords: every code this package answers a
// caller with either goes out as one of the API's own, in words that name no
// cell, hop or control plane, or is a refusal between servers. A 502 or 503
// says when to try again.
func TestErrorsACallerMeetsAreInTheAPIsWords(t *testing.T) {
	for code, pub := range publicErrors {
		assert.Contains(t, []string{publicUnavailable, publicUnauthorized}, pub.Code, code)
		assert.NotRegexp(t, `(?i)\b(cell|hop|control plane|lead)\b`, pub.Message, code)
	}
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusBadGateway} {
		rec := httptest.NewRecorder()
		writeError(rec, status, "cell.forward_failed", "the project's cell did not answer")
		assert.Equal(t, "1", rec.Header().Get("Retry-After"))
		assert.JSONEq(t, `{"code":"unavailable","message":"The project's region did not answer. Try again shortly.","details":{"reason":"cell.forward_failed"}}`, rec.Body.String())
	}
	// A refusal between servers keeps this package's code, and a refusal is
	// nothing to retry.
	rec := httptest.NewRecorder()
	writeError(rec, http.StatusForbidden, "cell.hop_project", "the hop is for another project")
	assert.Empty(t, rec.Header().Get("Retry-After"))
	assert.JSONEq(t, `{"code":"cell.hop_project","message":"the hop is for another project"}`, rec.Body.String())
}
