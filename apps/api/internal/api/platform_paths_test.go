package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPlatformAccountPathsServeThePlatformProject: the platform's own account
// paths are served by the platform project's operations; everything else
// under /platform is the platform's own.
func TestPlatformAccountPathsServeThePlatformProject(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/platform/users":                        "/api/v1/projects/proj_platform/users",
		"/api/v1/platform/users/query":                  "/api/v1/projects/proj_platform/users/query",
		"/api/v1/platform/users/usr_1/passkeys":         "/api/v1/projects/proj_platform/users/usr_1/passkeys",
		"/api/v1/platform/me":                           "/api/v1/projects/proj_platform/users/me",
		"/api/v1/platform/me/passkeys":                  "/api/v1/projects/proj_platform/users/me/passkeys",
		"/api/v1/platform/sessions/me/csrf":             "/api/v1/projects/proj_platform/sessions/me/csrf",
		"/api/v1/platform/teams/team_1/memberships/u_1": "/api/v1/projects/proj_platform/teams/team_1/memberships/u_1",
		"/api/v1/platform/me/projects":                  "",
		"/api/v1/platform/me/personal_access_tokens":    "",
		"/api/v1/platform/search":                       "",
		"/api/v1/platform/users//passkeys":              "",
		"/api/v1/projects/proj_1/users":                 "",
	} {
		got, ok := platformProjectPath(path, "proj_platform")
		assert.Equal(t, want != "", ok, path)
		assert.Equal(t, want, got, path)
	}
	_, ok := platformProjectPath("/api/v1/platform/users", "")
	assert.False(t, ok, "no platform project, no platform accounts")
}

// TestThePlatformProjectPathOfAnAccountIsRefused: the platform's own users,
// teams and sessions have only their /platform path. Named by the platform
// project's path they are refused, with the /platform path to use; the
// platform project's other paths, and other projects' accounts, are not.
func TestThePlatformProjectPathOfAnAccountIsRefused(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/projects/proj_platform/users":                      "/api/v1/platform/users",
		"/api/v1/projects/proj_platform/users/query":                "/api/v1/platform/users/query",
		"/api/v1/projects/proj_platform/users/usr_1/passkeys":       "/api/v1/platform/users/usr_1/passkeys",
		"/api/v1/projects/proj_platform/users/me":                   "/api/v1/platform/me",
		"/api/v1/projects/proj_platform/users/me/passkeys":          "/api/v1/platform/me/passkeys",
		"/api/v1/projects/proj_platform/sessions/me/csrf":           "/api/v1/platform/sessions/me/csrf",
		"/api/v1/projects/proj_platform/sessions/exchange":          "/api/v1/platform/sessions/exchange",
		"/api/v1/projects/proj_platform/teams/team_1/memberships/u": "/api/v1/platform/teams/team_1/memberships/u",
		"/api/v1/projects/proj_platform/flows":                      "",
		"/api/v1/projects/proj_platform/auth_attempts":              "",
		"/api/v1/projects/proj_platform/flow_definitions":           "",
		"/api/v1/projects/proj_platform":                            "",
		"/api/v1/projects/proj_1/users":                             "",
		"/api/v1/projects/proj_1/users/me":                          "",
		"/api/v1/platform/users":                                    "",
	} {
		got, ok := PlatformAccountPath(path, "proj_platform")
		assert.Equal(t, want != "", ok, path)
		assert.Equal(t, want, got, path)
	}
	_, ok := PlatformAccountPath("/api/v1/projects/proj_platform/users", "")
	assert.False(t, ok, "no platform project, no platform accounts")
}
