package zitadel_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5"
)

// serveConflicts is a server with one deployed project on which others are
// faster to deploy the given number of times. It counts the deployments asked
// for.
func serveConflicts(t *testing.T, conflicts int) (*zitadel.Client, *int) {
	t.Helper()
	var asked int
	reply := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		}
	}
	at := `"created_at":"2026-01-01T00:00:00Z"`
	release := `{"id":"rel_1","project_id":"proj_1","content_hash":"sha256:` + strings.Repeat("0", 64) + `","metadata":{"git_dirty":false,"created_at":"2026-01-01T00:00:00Z"},"revoked_at":null,"status":"active","pointers":[{"kind":"branding","handle":"default","revision_id":"brnd_1"}],"variables":[],` + at + `}`
	deployment := `{"id":"dep_1","project_id":"proj_1","kind":"primary","release_id":"rel_1","reason":"deploy","targets":[{"origin":"https://app.example.com"}],"status":"live","deployed_at":"2026-01-01T00:00:00Z","metadata":{"reason":"deploy","created_at":"2026-01-01T00:00:00Z"},"release":` + release + `,` + at + `}`
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects/proj_1/deployments", reply(200, `{"deployments":[`+deployment+`],"next_page_token":null}`))
	mux.HandleFunc("POST /api/v1/projects/proj_1/policies", reply(201, `{"id":"pol_1","project_id":"proj_1","updated_at":"2026-01-01T00:00:00Z","revision_id":"polrev_1","policy":"password","config":{"min_length":12},`+at+`}`))
	mux.HandleFunc("POST /api/v1/projects/proj_1/releases", reply(201, release))
	mux.HandleFunc("POST /api/v1/projects/proj_1/deployments", func(w http.ResponseWriter, r *http.Request) {
		asked++
		if asked <= conflicts {
			reply(409, `{"code":"dep.conflict","message":"changed","details":{"deployment":`+deployment+`}}`)(w, r)
			return
		}
		reply(201, deployment)(w, r)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client, err := zitadel.New(server.URL, "token_ada")
	require.NoError(t, err)
	return client, &asked
}

func TestSignupUpdateStartsOverOnAConflict(t *testing.T) {
	change := zitadel.SignupRules{Password: zitadel.PasswordRules{MinLength: 12}}
	project := zitadel.Project{ID: "proj_1"}

	client, asked := serveConflicts(t, 1)
	require.NoError(t, client.Signup.Update(t.Context(), project, change))
	assert.Equal(t, 2, *asked)

	client, asked = serveConflicts(t, 100)
	var refused *zitadel.Error
	require.ErrorAs(t, client.Signup.Update(t.Context(), project, change), &refused)
	assert.Equal(t, "dep.conflict", refused.Code)
	assert.Equal(t, 3, *asked)
}
