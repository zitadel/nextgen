//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestPlatformCellsThroughTheAPI pins ADR 102 §7's enrollment on the public
// API: a platform admin adds a cell from their own recent console session
// and gets its join token once, lists the cells without it, and nobody else
// does either.
func TestPlatformCellsThroughTheAPI(t *testing.T) {
	t.Parallel()
	h := reservedHarness(t)
	platform := h.EnsurePlatformProject(t)
	stmts := h.EnsureServiceDB(t).Statements()

	adminID := reservedUser(t, h)
	named := domain.NewPlatformAdminAssignment(platform.ID, adminID)
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), named))
	t.Cleanup(func() { _ = stmts.RevokeAuthzAssignment(context.Background(), platform.ID, named.ID) })
	admin := reservedCookie(t, h, adminID)

	// newCellID is a cell id no other test uses. Cells are never deleted, so
	// each test retires the ones it adds.
	newCellID := func(t *testing.T) string {
		t.Helper()
		id := "api" + strings.ToLower(rand.Text()[:10])
		t.Cleanup(func() {
			_, _ = stmts.SetCellState(context.Background(), id, cell.CellPending, cell.CellRetired, time.Now())
		})
		return id
	}

	t.Run("a platform admin adds a cell and lists it, without its token", func(t *testing.T) {
		t.Parallel()
		id := newCellID(t)
		status, body := reservedCall(t, h, admin, http.MethodPost, "/platform/cells",
			`{"id":"`+id+`","jurisdiction":"us","url":"https://`+id+`.example.com/"}`)
		require.Equal(t, http.StatusCreated, status, body)
		var created struct {
			Cell struct {
				ID, Jurisdiction, URL, State string
			} `json:"cell"`
			JoinToken string `json:"join_token"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &created))
		assert.Equal(t, id, created.Cell.ID)
		assert.Equal(t, "pending", created.Cell.State)
		assert.Equal(t, "https://"+id+".example.com", created.Cell.URL)
		assert.True(t, strings.HasPrefix(created.JoinToken, domain.CellJoinTokenPrefix), created.JoinToken)

		token, err := stmts.GetCellJoinToken(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, domain.HashSecret(created.JoinToken), token.TokenHash, "only the token's hash is kept")

		status, body = reservedCall(t, h, admin, http.MethodGet, "/platform/cells", "")
		require.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, `"id":"`+id+`"`)
		assert.NotContains(t, body, created.JoinToken)
		assert.NotContains(t, body, "join_token")

		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/cells",
			`{"id":"`+id+`","jurisdiction":"eu","url":"https://other.example.com"}`)
		assert.Equal(t, http.StatusConflict, status, body)
		assert.Contains(t, body, "cell.already_exists")
	})

	t.Run("a cell of the wrong shape is refused", func(t *testing.T) {
		t.Parallel()
		id := newCellID(t)
		for name, body := range map[string]string{
			"an id with an underscore": `{"id":"us_1","jurisdiction":"us","url":"https://us1.example.com"}`,
			"a URL with a path":        `{"id":"` + id + `","jurisdiction":"us","url":"https://us1.example.com/api"}`,
			"a URL of another scheme":  `{"id":"` + id + `","jurisdiction":"us","url":"ftp://us1.example.com"}`,
			"a jurisdiction in caps":   `{"id":"` + id + `","jurisdiction":"US","url":"https://us1.example.com"}`,
		} {
			status, answer := reservedCall(t, h, admin, http.MethodPost, "/platform/cells", body)
			assert.Equal(t, http.StatusBadRequest, status, "%s: %s", name, answer)
		}
	})

	t.Run("a person who is no platform admin neither lists nor adds a cell", func(t *testing.T) {
		t.Parallel()
		person := reservedCookie(t, h, reservedUser(t, h))
		status, body := reservedCall(t, h, person, http.MethodGet, "/platform/cells", "")
		assert.Equal(t, http.StatusForbidden, status, body)
		id := newCellID(t)
		status, body = reservedCall(t, h, person, http.MethodPost, "/platform/cells",
			`{"id":"`+id+`","jurisdiction":"us","url":"https://us1.example.com"}`)
		assert.Equal(t, http.StatusForbidden, status, body)
		assert.Contains(t, body, "platform.permission_denied")
		_, err := stmts.GetCell(t.Context(), id)
		assert.Error(t, err, "no cell was added")
	})

	t.Run("a platform admin's token lists the cells and adds none", func(t *testing.T) {
		t.Parallel()
		tokenAdmin := reservedUser(t, h)
		assignment := domain.NewPlatformAdminAssignment(platform.ID, tokenAdmin)
		require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), assignment))
		t.Cleanup(func() { _ = stmts.RevokeAuthzAssignment(context.Background(), platform.ID, assignment.ID) })
		token := h.AccessToken(t, h.CreateActiveSession(t, platform.ID, tokenAdmin), helpers.APIAudience, "platform.read")
		status, body := reservedBearerCall(t, h, token, http.MethodGet, "/platform/cells", "")
		assert.Equal(t, http.StatusOK, status, body)
		status, body = reservedBearerCall(t, h, token, http.MethodPost, "/platform/cells",
			`{"id":"`+newCellID(t)+`","jurisdiction":"us","url":"https://us1.example.com"}`)
		assert.Equal(t, http.StatusUnauthorized, status, "the write takes the session cookie alone: %s", body)
	})
}
