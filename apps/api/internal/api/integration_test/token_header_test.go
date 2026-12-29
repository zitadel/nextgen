//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// rewriteProtectedHeader returns sealed with change applied to its protected
// header, every other part as it was.
func rewriteProtectedHeader(t *testing.T, sealed string, change func(map[string]any)) string {
	t.Helper()
	parts := strings.Split(sealed, ".")
	require.Len(t, parts, 5)
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	require.NoError(t, err)
	header := map[string]any{}
	require.NoError(t, json.Unmarshal(raw, &header))
	change(header)
	raw, err = json.Marshal(header)
	require.NoError(t, err)
	parts[0] = base64.RawURLEncoding.EncodeToString(raw)
	return strings.Join(parts, ".")
}

// TestSealedTokensNameTheirProject pins ADR 104 §5 end to end: a project's
// secret and a session's cookie name their project in the JWE protected
// header, and a credential is sorted by it before anything is decrypted. One
// naming another project is refused with 403 auth.project_mismatch, one
// naming none with 401, and a header changed to name another project no
// longer decrypts.
func TestSealedTokensNameTheirProject(t *testing.T) {
	t.Parallel()

	projects := harness.EnsureProjectService(t)
	project, err := projects.Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	other, err := projects.Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	secret, err := harness.EnsureTokenService(t).GenerateJWE(t.Context(), project.Token())
	require.NoError(t, err)
	header, err := domain.DecodeJWEHeader(secret)
	require.NoError(t, err)
	require.Equal(t, project.ID, header.Project, "a secret names its project")

	path := "/projects/" + project.ID
	status, body := bearerCall(t, secret, http.MethodGet, path, "")
	require.Equal(t, http.StatusOK, status, body)

	t.Run("a secret on another project's path is refused before it is decrypted", func(t *testing.T) {
		t.Parallel()
		status, body := bearerCall(t, secret, http.MethodGet, "/projects/"+other.ID, "")
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, domain.ErrAuthProjectMismatch().Code, errorCode([]byte(body)))
	})

	t.Run("a secret that names no project is refused", func(t *testing.T) {
		t.Parallel()
		headerless := rewriteProtectedHeader(t, secret, func(h map[string]any) { delete(h, domain.JWEHeaderProject) })
		status, body := bearerCall(t, headerless, http.MethodGet, path, "")
		require.Equal(t, http.StatusUnauthorized, status, body)
	})

	t.Run("a secret whose header was changed to another project does not decrypt", func(t *testing.T) {
		t.Parallel()
		swapped := rewriteProtectedHeader(t, secret, func(h map[string]any) { h[domain.JWEHeaderProject] = other.ID })
		status, body := bearerCall(t, swapped, http.MethodGet, path, "")
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, domain.ErrAuthProjectMismatch().Code, errorCode([]byte(body)), "sorted by what it claims")

		status, body = bearerCall(t, swapped, http.MethodGet, "/projects/"+other.ID, "")
		require.Equal(t, http.StatusUnauthorized, status, body)
		assert.Equal(t, "auth.unauthorized", errorCode([]byte(body)), "the header is authenticated: the claim fails to decrypt")
	})

	t.Run("a session cookie names its project, and is held to it", func(t *testing.T) {
		t.Parallel()
		_, userID, cookie := ownSessionUser(t)
		header, err := domain.DecodeJWEHeader(cookie.Value)
		require.NoError(t, err)
		home := header.Project
		require.NotEmpty(t, home, "a session cookie names its project")

		status, body := consoleCall(t, cookie, http.MethodGet, "/projects/"+project.ID+"/users/"+userID, "")
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, domain.ErrAuthProjectMismatch().Code, errorCode([]byte(body)), "a session of another project is refused before it is read")

		headerless := &http.Cookie{Name: cookie.Name, Value: rewriteProtectedHeader(t, cookie.Value, func(h map[string]any) { delete(h, domain.JWEHeaderProject) })}
		status, body = consoleCall(t, headerless, http.MethodGet, "/projects/"+home+"/users/"+userID, "")
		require.Equal(t, http.StatusUnauthorized, status, body)
	})
}
