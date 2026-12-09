package cell

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// TestErrorsACallerMeetsAreInTheAPIsWords: every code this package, a
// starting cell or the launcher answers with goes out as a code of the API's
// error catalogue, in words that name no cell, hop or control plane, unless
// it answers a claim, events or abandon, which only our servers ask for. A
// 502 or 503 says when to try again; a refusal does not.
func TestErrorsACallerMeetsAreInTheAPIsWords(t *testing.T) {
	sources, err := filepath.Glob("*.go")
	require.NoError(t, err)
	sources = append(sources, "../../cmd/server/beside.go", "../../cmd/cloud-launcher/cell.go")
	call := regexp.MustCompile(`(?:writeError\(w, http\.Status(\w+), |writeUnavailable\(w, |starting\(w, |PublicErrorJSON\()"(cell\.\w+)"`)
	codes := map[string]string{}
	for _, f := range sources {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, m := range call.FindAllStringSubmatch(string(src), -1) {
			codes[m[2]] = m[1]
		}
	}
	statuses := map[string]int{"": http.StatusServiceUnavailable, "BadRequest": http.StatusBadRequest, "Unauthorized": http.StatusUnauthorized,
		"Forbidden": http.StatusForbidden, "Conflict": http.StatusConflict, "RequestEntityTooLarge": http.StatusRequestEntityTooLarge,
		"BadGateway": http.StatusBadGateway, "ServiceUnavailable": http.StatusServiceUnavailable, "LoopDetected": http.StatusLoopDetected}
	require.Contains(t, codes, "cell.authorization")
	require.Contains(t, codes, "cell.starting")
	for code, status := range codes {
		if regexp.MustCompile(`^cell\.(claim|events|abandon)_`).MatchString(code) {
			_, ok := PublicError(code)
			assert.False(t, ok, code)
			continue
		}
		s, ok := statuses[status]
		require.True(t, ok, status)
		rec := httptest.NewRecorder()
		writeError(rec, s, code, "")
		var body struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Details map[string]string `json:"details"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), code)
		assert.FileExists(t, "../../api/openapi/components/examples/errors/"+strings.Replace(body.Code, ".", "-", 1)+".yaml", code)
		assert.Equal(t, code, body.Details["reason"])
		assert.NotRegexp(t, `(?i)\b(cell|hop|control plane|lead)\b`, body.Message, code)
		if s == http.StatusServiceUnavailable || s == http.StatusBadGateway {
			assert.NotEmpty(t, rec.Header().Get("Retry-After"), code)
		} else {
			assert.Empty(t, rec.Header().Get("Retry-After"), code)
		}
	}
}
