package harness

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func testFixture(name string, population int) Fixture {
	return Fixture{
		Project:    FixtureProject{Name: name, Origins: []FixtureOrigin{{Pattern: "http://localhost:3000", Kind: "primary"}}},
		User:       FixtureUser{Email: "bench@bench.local", Password: "p", Schema: "s"},
		Population: FixturePopulation{Count: population},
	}
}

// TestBootstrapRecordsTheSecretBeforeDeploying: a project cannot be deleted,
// so a bootstrap that fails after creating one must have left its secret in
// the manifest, or the project leaks with nothing able to reach it.
func TestBootstrapRecordsTheSecretBeforeDeploying(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"id":"proj_1","name":"bench-x","project_secret":"secret-1","preview_secret":"preview-1","origins":[{"pattern":"http://localhost:3000","kind":"primary"}],"created_at":"2026-01-01T00:00:00Z"}`)
			return
		}
		http.Error(w, "deploy is down", http.StatusInternalServerError)
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "manifest.json")

	_, err := Bootstrap(t.Context(), BootstrapOptions{Base: srv.URL, Lane: "test", Fixture: testFixture("bench-x", 0), ManifestPath: path})
	if err == nil || !strings.Contains(err.Error(), "flow definitions") {
		t.Fatalf("err = %v, want the deploy failure", err)
	}
	m, err := LoadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if m.Project.ID != "proj_1" || m.Target.ProjectSecret != "secret-1" || m.Target.Base != srv.URL || m.Target.ProjectID != "proj_1" {
		t.Errorf("manifest after a failed deploy: %+v", m)
	}
}

// TestBootstrapKeepsUsersTheFixtureDroppedForClean: a user the fixture no
// longer wants is still on the target, so it stays in the manifest (not
// primary) for `clean` to remove.
func TestBootstrapKeepsUsersTheFixtureDroppedForClean(t *testing.T) {
	target := &fakeTarget{projectName: "bench-local", users: map[string]string{
		"user_ours": "bench@bench.local",
		"user_pop1": "bench-user-00001@bench.local",
		"user_pop2": "bench-user-00002@bench.local",
	}}
	srv := httptest.NewServer(target)
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "manifest.json")
	m := fakeManifest(srv.URL,
		ManifestUser{ID: "user_pop2", Email: "bench-user-00002@bench.local"},
		ManifestUser{ID: "user_pop1", Email: "bench-user-00001@bench.local"},
		ManifestUser{ID: "user_ours", Email: "bench@bench.local", Primary: true},
	)
	if err := SaveManifest(path, m); err != nil {
		t.Fatal(err)
	}

	got, err := Bootstrap(t.Context(), BootstrapOptions{Base: srv.URL, Fixture: testFixture("bench-local", 1), ManifestPath: path})
	if err != nil {
		t.Fatal(err)
	}
	var ids, primary []string
	for _, u := range got.Users {
		ids = append(ids, u.ID)
		if u.Primary {
			primary = append(primary, u.ID)
		}
	}
	if strings.Join(ids, ",") != "user_ours,user_pop1,user_pop2" || strings.Join(primary, ",") != "user_ours" {
		t.Errorf("users %v, primary %v", ids, primary)
	}
}
