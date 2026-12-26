//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// TestUnknownIdentifierEvents pins what an identifier that matches no account
// writes. A sign-up asks whether its email is free, so a free one is no
// failed check. A sign-in with an unknown email is a failed sign-in, and
// writes one.
func TestUnknownIdentifierEvents(t *testing.T) {
	t.Parallel()

	// checks are the check types of the project's auth.check.failed and
	// auth.check.succeeded events.
	checks := func(t *testing.T, app *loginApp) (failed, succeeded []string) {
		t.Helper()
		page, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), events.ListOptions(app.project.ID, 100))
		require.NoError(t, err)
		require.Empty(t, page.NextCursor, "one sign-in's events fit one page")
		for _, event := range page.Items {
			var payload struct {
				CheckType string `json:"check_type"`
			}
			switch event.EventType {
			case domain.EventTypeAuthCheckFailed:
				require.NoError(t, json.Unmarshal(event.Payload, &payload))
				failed = append(failed, payload.CheckType)
			case domain.EventTypeAuthCheckSucceeded:
				require.NoError(t, json.Unmarshal(event.Payload, &payload))
				succeeded = append(succeeded, payload.CheckType)
			}
		}
		return failed, succeeded
	}

	t.Run("a sign-up's free email is no failed check", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		app.done(t, app.signUpWithPassword(t, "signup-events@example.com", "super-secret-password-1"))
		failed, succeeded := checks(t, app)
		assert.Empty(t, failed)
		assert.ElementsMatch(t, []string{"User", "Password"}, succeeded, "the created user's checks")
	})

	t.Run("a sign-in's unknown email is a failed check", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		app.refused(t, app.signIn(t, "ghost-events@example.com", "super-secret-password-1"), "sign_in.refused")
		failed, succeeded := checks(t, app)
		assert.Equal(t, []string{"Password"}, failed)
		assert.Empty(t, succeeded)
	})
}
