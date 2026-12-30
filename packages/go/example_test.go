package zitadel_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"go.zitadel.com/zitadel/v5"
)

// The README's example: what a person starts with after their first sign-in.
// The server here answers only the operations it takes, so it runs offline.
func ExampleOnSignup() {
	welcome := zitadel.OnSignup(func(ctx context.Context, s *zitadel.Signup) error {
		team, err := s.Teams.Create(ctx, zitadel.NewTeam{Name: s.Person.Name + "'s team"})
		if err != nil {
			return err
		}
		_, err = s.Projects.Create(ctx, zitadel.NewProject{Name: "My first project", Team: team})
		return err
	})

	const at = `"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"`
	answers := map[string]string{
		"GET /api/v1/platform/users/me":       `{"id":"user_ada","schema":"schema_1","display":"Ada","attributes":{},"metadata":{"status":"active",` + at + `}}`,
		"GET /api/v1/platform/users/me/teams": `{"teams":[]}`,
		"POST /api/v1/platform/teams":         `{"id":"team_1","name":"Ada's team","status":"active",` + at + `}`,
		"POST /api/v1/projects":               `{"id":"proj_1","name":"My first project","project_secret":"a","preview_secret":"b","origins":[],"created_at":"2026-01-01T00:00:00Z","team_id":"team_1"}`,
	}
	deployment := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			fmt.Println(r.URL.Path)
			w.WriteHeader(http.StatusCreated)
		}
		fmt.Fprint(w, answers[r.Method+" "+r.URL.Path])
	}))
	defer deployment.Close()

	client, err := zitadel.New(deployment.URL, "token")
	if err != nil {
		panic(err)
	}
	if err := welcome(context.Background(), client); err != nil {
		panic(err)
	}
	// Output:
	// /api/v1/platform/teams
	// /api/v1/projects
}
