//go:build postgres_integration || sqlite_integration

package helpers

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/api/client"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// EnsureProjectService returns the shared project service wrapped so that every
// project a test creates is deleted when that test ends. Tests in this package
// share one database, so rows left behind are paid for by every test that runs
// later; the authz tables cascade from projects, so one delete takes a test's
// whole contribution with it. The convention is written down in
// internal/AGENTS.md.
func (h *Harness) EnsureProjectService(t testing.TB) service.ProjectService {
	t.Helper()
	return cleanupProjectService{
		ProjectService: h.ensureProjectService(t),
		t:              t,
		stmts:          h.EnsureServiceDB(t).Statements(),
	}
}

// ensureProjectService is the cached service itself, without the cleanup. Only
// callers whose project must outlive the test that first asked for it use this.
func (h *Harness) ensureProjectService(t testing.TB) service.ProjectService {
	t.Helper()
	h.projectService.mutex.Lock()
	defer h.projectService.mutex.Unlock()

	if h.projectService.value == nil {
		h.projectService.value = service.NewProjectService(
			h.EnsureServiceDB(t),
			BuiltinSchemaBaseURL,
			h.EnsureSchemaValidator(t),
			h.EnsureKeyService(t),
			h.EnsureHasherFactory(t),
			domain.DefaultSharedHosts,
		)
	}
	return h.projectService.value
}

// cleanupProjectService registers the delete on the test that created the
// project. It is built per call rather than cached so it holds that test's *T.
type cleanupProjectService struct {
	service.ProjectService
	t     testing.TB
	stmts service.AllStatements
}

// Create persists the project and schedules its removal. The delete is
// registered here, before anything the test itself registers, so under
// t.Cleanup's last in, first out order it runs last: every cleanup the test
// adds afterwards still sees the project.
func (s cleanupProjectService) Create(ctx context.Context, name string, origins []domain.Origin, seedDefaults bool, linkTarget *string) (*domain.Project, error) {
	project, err := s.ProjectService.Create(ctx, name, origins, seedDefaults, linkTarget)
	if err != nil {
		return project, err
	}

	cleanupProject(s.t, s.stmts, project.ID)
	return project, nil
}

// CleanupProject deletes projectID when t ends. Use it for a project the test
// created through the API rather than through [Harness.EnsureProjectService]:
// the handler holds the unwrapped service, so that project is the test's to
// remove.
func (h *Harness) CleanupProject(t testing.TB, projectID string) {
	t.Helper()
	cleanupProject(t, h.EnsureServiceDB(t).Statements(), projectID)
}

// cleanupProject fails the owning test when the delete fails. Swallowing it
// would leave rows in the database every later test reads past, which is the
// cost this whole convention exists to avoid.
func cleanupProject(t testing.TB, stmts service.AllStatements, projectID string) {
	t.Cleanup(func() {
		// context.Background(), because t.Context() is already cancelled here.
		// A project the test deleted itself reports false, not an error.
		if _, err := stmts.DeleteProjectByID(context.Background(), projectID); err != nil {
			t.Errorf("cleanup: unable to delete project %s: %v", projectID, err)
		}
		// The registry of projects has no foreign key to the project: on the
		// platform it lists projects other cells hold.
		if _, err := stmts.DeleteProjectRegistryEntry(context.Background(), projectID); err != nil {
			t.Errorf("cleanup: unable to remove project %s from the registry: %v", projectID, err)
		}
	})
}

// EnsurePlatformProject lazily creates the deployment's platform project
// (ADR 046 §2) whose id is pinned on the handler and claim service. The
// fixed-id proj_platform bootstrap only writes the project row — no keyset,
// schemas, or flow definitions — so real logins against it are impossible; a
// normal fully provisioned project stands in.
//
// It creates through the unwrapped service: this project is cached on the
// harness and pinned on the handler for the whole run, so deleting it when the
// first test that happened to need it ends would break every later test.
func (h *Harness) EnsurePlatformProject(t testing.TB) *domain.Project {
	t.Helper()
	require.False(t, h.NoPlatformProject, "this harness is a deployment without a platform project")
	h.platformProject.mutex.Lock()
	defer h.platformProject.mutex.Unlock()

	if h.platformProject.value == nil {
		if h.ReservedPlatformProject {
			h.platformProject.value = h.ensureReservedPlatformProject(t)
		} else {
			project, err := h.ensureProjectService(t).Create(t.Context(), ProjectName(), nil, true, nil)
			require.NoError(t, err)
			h.platformProject.value = project
		}
		platformProjects.Store(h.platformProject.value.ID, true)
	}
	return h.platformProject.value
}

// platformProjects are the harnesses' platform projects, which a client calls
// at their /platform paths (browserTransport).
var platformProjects sync.Map

// PlatformPath is the /platform path of path, an API path that names a
// platform project by its project path: the only path the server serves the
// platform at.
func PlatformPath(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, client.PathPrefix+"/projects/")
	if !ok {
		return "", false
	}
	id, _, _ := strings.Cut(rest, "/")
	if _, ok := platformProjects.Load(id); !ok {
		return "", false
	}
	return internalapi.PlatformPath(path, id)
}

// ProjectPath is the path, under client.PathPrefix, of rest in project: the
// /platform path when the project is a platform project.
func ProjectPath(projectID, rest string) string {
	path := "/projects/" + projectID + rest
	if use, ok := PlatformPath(client.PathPrefix + path); ok {
		return strings.TrimPrefix(use, client.PathPrefix)
	}
	return path
}

// ensureReservedPlatformProject creates the reserved platform project for
// this harness, fully provisioned like EnsurePlatformProject's. Its id is
// fixed, so one an earlier run left in a database that outlives runs, whose
// keys an earlier master key encrypts, is deleted first.
func (h *Harness) ensureReservedPlatformProject(t testing.TB) *domain.Project {
	t.Helper()
	project, err := h.ensureProjectService(t).CreateWithID(t.Context(), domain.PlatformProjectID, ProjectName(), nil, true)
	if err == nil {
		return project
	}
	_, delErr := h.EnsureServiceDB(t).Statements().DeleteProjectByID(t.Context(), domain.PlatformProjectID)
	require.NoError(t, delErr, "replace the reserved platform project an earlier run left: %v", err)
	project, err = h.ensureProjectService(t).CreateWithID(t.Context(), domain.PlatformProjectID, ProjectName(), nil, true)
	require.NoError(t, err)
	return project
}

// platformProjectID is the platform project the services and the handler
// are built with: none on a harness without one.
func (h *Harness) platformProjectID(t testing.TB) string {
	t.Helper()
	if h.NoPlatformProject {
		return ""
	}
	return h.EnsurePlatformProject(t).ID
}
