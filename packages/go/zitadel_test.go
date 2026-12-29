package zitadel_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5"
)

// serve is a Zitadel server whose person is on the teams in the JSON list
// teams. It answers a team create with createStatus and create, and records
// the writes it takes.
func serve(t *testing.T, teams string, createStatus int, create string) (*zitadel.Client, *[]string) {
	t.Helper()
	var writes []string
	reply := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer token_ada", r.Header.Get("Authorization"))
			if r.Method == http.MethodPost {
				sent, _ := io.ReadAll(r.Body)
				writes = append(writes, r.URL.Path+" "+string(sent))
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		}
	}
	const at = `"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"`
	if create == "" {
		create = `{"id":"team_1","name":"Ada's team","status":"active",` + at + `}`
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/platform/users/me", reply(200, `{"id":"user_ada","schema":"schema_1","display":"Ada","attributes":{},"metadata":{"status":"active",`+at+`}}`))
	mux.HandleFunc("GET /api/v1/platform/users/me/teams", reply(200, `{"teams":`+teams+`}`))
	mux.HandleFunc("POST /api/v1/platform/teams", reply(createStatus, create))
	mux.HandleFunc("POST /api/v1/projects", reply(201, `{"id":"proj_1","name":"My first project","project_secret":"a","preview_secret":"b","origins":[],"created_at":"2026-01-01T00:00:00Z","team_id":"team_1"}`))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client, err := zitadel.New(server.URL, "token_ada")
	require.NoError(t, err)
	return client, &writes
}

var welcome = zitadel.OnSignup(func(ctx context.Context, s *zitadel.Signup) error {
	team, err := s.Teams.Create(ctx, zitadel.NewTeam{Name: s.Person.Name + "'s team"})
	if err != nil {
		return err
	}
	_, err = s.Projects.Create(ctx, zitadel.NewProject{Name: "My first project", Team: team})
	return err
})

func TestOnSignup(t *testing.T) {
	t.Run("runs the code for a person who was never on a team", func(t *testing.T) {
		client, writes := serve(t, `[]`, 201, "")
		require.NoError(t, welcome(t.Context(), client))
		require.Len(t, *writes, 2)
		assert.Equal(t, `/api/v1/platform/teams {"name":"Ada's team","only_if_none":true}`, (*writes)[0])
		assert.Contains(t, (*writes)[1], `/api/v1/projects {"name":"My first project","team_id":"team_1"`)
	})

	t.Run("does nothing for a person who is on a team", func(t *testing.T) {
		client, writes := serve(t, `[{"id":"team_1","name":"Acme","membership_status":"active","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}]`, 201, "")
		require.NoError(t, welcome(t.Context(), client))
		assert.Empty(t, *writes)
	})

	t.Run("stops the code when another run made the first team", func(t *testing.T) {
		client, writes := serve(t, `[]`, 409, `{"code":"team.not_first","message":"not the first"}`)
		require.NoError(t, welcome(t.Context(), client))
		assert.Len(t, *writes, 1)
	})

	t.Run("returns any other refusal", func(t *testing.T) {
		client, _ := serve(t, `[]`, 403, `{"code":"auth.permission_denied","message":"no"}`)
		err := welcome(t.Context(), client)
		refused, ok := errors.AsType[*zitadel.Error](err)
		require.True(t, ok, "%v", err)
		assert.Equal(t, "auth.permission_denied", refused.Code)
	})

	t.Run("asks for the first team once, however many the code creates", func(t *testing.T) {
		client, writes := serve(t, `[]`, 201, "")
		two := zitadel.OnSignup(func(ctx context.Context, s *zitadel.Signup) error {
			_, first := s.Teams.Create(ctx, zitadel.NewTeam{Name: "One"})
			_, second := s.Teams.Create(ctx, zitadel.NewTeam{Name: "Two"})
			return errors.Join(first, second)
		})
		require.NoError(t, two(t.Context(), client))
		assert.Equal(t, []string{
			`/api/v1/platform/teams {"name":"One","only_if_none":true}`,
			`/api/v1/platform/teams {"name":"Two","only_if_none":false}`,
		}, *writes)
	})
}
