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
// with the console's cookie asks the control plane's own users/me who the
// person is. Its database moving in a switchover made that a 500, which was
// answered 401, and the console dropped its cookies. A users/me that could
// not answer is now 503 (retried); only one that refused the session is 401.
func TestCreateTellsAFailedSessionCheckFromARefusedSession(t *testing.T) {
	for _, c := range []struct {
		me         int
		wantStatus int
		wantCode   string
	}{
		{me: http.StatusInternalServerError, wantStatus: http.StatusServiceUnavailable, wantCode: "cell.session_unavailable"},
		{me: http.StatusServiceUnavailable, wantStatus: http.StatusServiceUnavailable, wantCode: "cell.session_unavailable"},
		{me: http.StatusUnauthorized, wantStatus: http.StatusUnauthorized, wantCode: "cell.session"},
	} {
		created := false
		cp := &controlPlane{cfg: Config{Cells: []string{"eu1"}}, next: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == apiPrefix+"/projects/proj_platform/users/me" {
				w.WriteHeader(c.me)
				return
			}
			created = true
			w.WriteHeader(http.StatusCreated)
		})}
		req := httptest.NewRequest(http.MethodPost, "https://cloud.example/api/v1/platform/projects", nil)
		req.Header.Set("Origin", "https://cloud.example")
		req.AddCookie(&http.Cookie{Name: "zitadel_session", Value: "session"})
		rec := httptest.NewRecorder()
		cp.ServeHTTP(rec, req)

		require.Equal(t, c.wantStatus, rec.Code, "users/me answered %d", c.me)
		var body map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, c.wantCode, body["code"])
		assert.False(t, created)
		if c.wantStatus == http.StatusServiceUnavailable {
			assert.Equal(t, "1", rec.Header().Get("Retry-After"))
		}
	}
}
