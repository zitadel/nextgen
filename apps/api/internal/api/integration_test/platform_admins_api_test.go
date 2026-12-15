//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// TestPlatformAdminsThroughTheAPI pins ADR 098 §3 on a deployment as
// `zitadel start` makes it: a platform admin lists, makes and ends platform
// admins, only from their own recent console session; configuration's rows,
// the root account's included, stay configuration's; and every write that is
// one hop from another platform admin's account asks the same session.
func TestPlatformAdminsThroughTheAPI(t *testing.T) {
	t.Parallel()
	h := reservedHarness(t)
	platform := h.EnsurePlatformProject(t)
	stmts := h.EnsureServiceDB(t).Statements()

	// configAdmin makes userID a platform admin as configuration does, and
	// ends it when the test ends.
	configAdmin := func(t *testing.T, userID string) {
		t.Helper()
		named := domain.NewPlatformAdminAssignment(platform.ID, userID)
		require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), named))
		t.Cleanup(func() {
			_ = stmts.RevokeAuthzAssignment(context.Background(), platform.ID, named.ID)
		})
	}
	// listed reports whether the platform admin list holds userID, and with
	// which grantor.
	listed := func(t *testing.T, cookie *http.Cookie, userID string) (bool, string) {
		t.Helper()
		status, body := reservedCall(t, h, cookie, http.MethodGet, "/platform/admins", "")
		require.Equal(t, http.StatusOK, status, body)
		var list struct {
			PlatformAdmins []struct {
				UserID  string `json:"user_id"`
				Root    bool   `json:"root"`
				Grantor string `json:"grantor"`
			} `json:"platform_admins"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &list))
		for _, a := range list.PlatformAdmins {
			if a.UserID == userID {
				return true, a.Grantor
			}
		}
		return false, ""
	}
	// personToken is a token for userID's new session on the platform
	// project, as the CLI or an MCP client holds one.
	personToken := func(t *testing.T, userID string, scopes ...string) string {
		t.Helper()
		return h.AccessToken(t, h.CreateActiveSession(t, platform.ID, userID), helpers.APIAudience, scopes...)
	}

	adminID := reservedUser(t, h)
	configAdmin(t, adminID)
	admin := reservedCookie(t, h, adminID)

	t.Run("a platform admin makes, lists and ends a platform admin", func(t *testing.T) {
		t.Parallel()
		target := reservedUser(t, h)

		status, body := reservedCall(t, h, admin, http.MethodPost, "/platform/admins", `{"user_id":"`+target+`"}`)
		require.Equal(t, http.StatusCreated, status, body)
		assert.Contains(t, body, `"grantor":"user"`)
		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/admins", `{"user_id":"`+target+`"}`)
		assert.Equal(t, http.StatusOK, status, "a platform admin is answered as they are: %s", body)

		found, grantor := listed(t, admin, target)
		assert.True(t, found)
		assert.Equal(t, "user", grantor)
		found, grantor = listed(t, admin, adminID)
		assert.True(t, found)
		assert.Equal(t, "config", grantor)

		// The new platform admin acts as one at once.
		status, body = reservedCall(t, h, reservedCookie(t, h, target), http.MethodGet, "/platform/admins", "")
		assert.Equal(t, http.StatusOK, status, body)

		status, body = reservedCall(t, h, admin, http.MethodDelete, "/platform/admins/"+target, "")
		require.Equal(t, http.StatusNoContent, status, body)
		found, _ = listed(t, admin, target)
		assert.False(t, found)
		status, body = reservedCall(t, h, admin, http.MethodDelete, "/platform/admins/"+target, "")
		assert.Equal(t, http.StatusNotFound, status, body)
		assert.Contains(t, body, "platform.admin_not_found")

		// Both writes are the platform project's events, on the platform
		// admin path, with the acting person as actor.
		opts := events.ListOptions(platform.ID, 100)
		opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldActorID), adminID))
		page, err := stmts.ListEvents(t.Context(), opts)
		require.NoError(t, err)
		var granted, revoked bool
		for _, ev := range page.Items {
			if !bytes.Contains(ev.Payload, []byte(`"`+target+`"`)) {
				continue
			}
			var meta domain.EventMetadata
			require.NoError(t, json.Unmarshal(ev.Metadata, &meta))
			require.NotNil(t, meta.Authorization, "%s", ev.EventType)
			assert.Equal(t, domain.EventAuthorizationPathPlatformAdmin, meta.Authorization.Path, "%s", ev.EventType)
			switch ev.EventType {
			case domain.EventTypeRoleAssignmentCreated:
				granted = true
			case domain.EventTypeRoleAssignmentDeleted:
				revoked = true
			}
		}
		assert.True(t, granted, "the grant is an event")
		assert.True(t, revoked, "the removal is an event")
	})

	t.Run("configuration's platform admins stay configuration's", func(t *testing.T) {
		t.Parallel()
		named := reservedUser(t, h)
		configAdmin(t, named)
		status, body := reservedCall(t, h, admin, http.MethodDelete, "/platform/admins/"+named, "")
		assert.Equal(t, http.StatusConflict, status, body)
		assert.Contains(t, body, "platform.admin_from_configuration")

		status, body = reservedCall(t, h, admin, http.MethodDelete, "/platform/admins/"+reservedRootID, "")
		assert.Equal(t, http.StatusConflict, status, "the root account's row is configuration's: %s", body)
		assert.Contains(t, body, "platform.admin_from_configuration")
	})

	t.Run("only an active user of the platform project becomes one", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, admin, http.MethodPost, "/platform/admins", `{"user_id":"user_`+helpers.RandString(12)+`"}`)
		assert.Equal(t, http.StatusNotFound, status, body)
		assert.Contains(t, body, "platform.admin_user_not_found")

		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/admins", `{"user_id":"team_`+helpers.RandString(12)+`"}`)
		assert.Equal(t, http.StatusBadRequest, status, body)

		// Deactivating the team that owns a user's lifecycle deactivates
		// the user (ADR 024).
		inactive, lifecycleTeamID := h.CreateUserOwnedByTeam(t, platform.ID)
		t.Cleanup(func() {
			_ = stmts.DeleteUserByID(context.Background(), platform.ID, inactive)
		})
		_, err := stmts.DeactivateTeam(t.Context(), platform.ID, lifecycleTeamID)
		require.NoError(t, err)
		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/admins", `{"user_id":"`+inactive+`"}`)
		assert.Equal(t, http.StatusConflict, status, body)
		assert.Contains(t, body, "platform.admin_user_not_active")
	})

	t.Run("a person who is no platform admin neither lists nor makes one", func(t *testing.T) {
		t.Parallel()
		person := reservedUser(t, h)
		cookie := reservedCookie(t, h, person)
		status, body := reservedCall(t, h, cookie, http.MethodGet, "/platform/admins", "")
		assert.Equal(t, http.StatusForbidden, status, body)
		status, body = reservedCall(t, h, cookie, http.MethodPost, "/platform/admins", `{"user_id":"`+person+`"}`)
		assert.Equal(t, http.StatusForbidden, status, body)
		found, _ := listed(t, admin, person)
		assert.False(t, found)
	})

	t.Run("a platform admin's token reads the list and writes no credential or identifier", func(t *testing.T) {
		t.Parallel()
		tokenAdmin := reservedUser(t, h)
		configAdmin(t, tokenAdmin)
		token := personToken(t, tokenAdmin, "platform.read", "user.write", "user.set_password")
		status, body := reservedBearerCall(t, h, token, http.MethodGet, "/platform/admins", "")
		assert.Equal(t, http.StatusOK, status, body)

		target := reservedUser(t, h)
		status, body = reservedBearerCall(t, h, token, http.MethodPost, "/platform/admins", `{"user_id":"`+target+`"}`)
		assert.Equal(t, http.StatusUnauthorized, status, "the write takes the session cookie alone: %s", body)

		password := `{"password":"` + helpers.RandString(20) + `Aa1!"}`
		for _, call := range []struct{ name, method, path, body string }{
			{"another user's password", http.MethodPut, "/platform/users/" + target + "/password", password},
			{"another user's identifier", http.MethodPatch, "/platform/users/" + target, `{"attributes":{"email":"moved-` + helpers.RandString(6) + `@example.com"}}`},
			// Their own account is one sign-in from the same session.
			{"their own password", http.MethodPut, "/platform/users/" + tokenAdmin + "/password", password},
			{"their own identifier", http.MethodPatch, "/platform/users/" + tokenAdmin, `{"attributes":{"email":"self-` + helpers.RandString(6) + `@example.com"}}`},
			{"their own identifier as themselves", http.MethodPatch, "/platform/users/me", `{"attributes":{"email":"me-` + helpers.RandString(6) + `@example.com"}}`},
		} {
			status, body := reservedBearerCall(t, h, token, call.method, call.path, call.body)
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", call.name, body)
			assert.Contains(t, body, "auth.sign_in_required", call.name)
		}
	})

	t.Run("a platform admin's recent session changes another user's identifier", func(t *testing.T) {
		t.Parallel()
		target := reservedUser(t, h)
		status, body := reservedCall(t, h, admin, http.MethodPatch, "/platform/users/"+target,
			`{"attributes":{"email":"moved-`+helpers.RandString(6)+`@example.com"}}`)
		assert.Equal(t, http.StatusOK, status, body)
	})
}
