//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5"
	api "go.zitadel.com/zitadel/v5/api"
)

// The SDK changes what a project's sign-up asks for and its password rules on
// the server as it is: nothing about either is compiled in.
func TestSDKChangesSignupRules(t *testing.T) {
	t.Parallel()

	app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
	sdk, err := zitadel.New(harness.EnsureTestServer(t).URL, harness.ProjectSecret(t, app.project))
	require.NoError(t, err)
	project := zitadel.Project{ID: app.project.ID}

	before, err := sdk.Signup.Get(t.Context(), project)
	require.NoError(t, err)
	assert.Zero(t, before.Password.MinLength)
	assert.NotContains(t, before.Ask, "company_name")

	company := &zitadel.SignupField{Type: "string", Title: "Company", Required: true}
	require.NoError(t, sdk.Signup.Update(t.Context(), project, zitadel.SignupRules{
		Ask:      map[string]*zitadel.SignupField{"company_name": company},
		Password: zitadel.PasswordRules{MinLength: 12},
	}))
	after, err := sdk.Signup.Get(t.Context(), project)
	require.NoError(t, err)
	assert.Equal(t, 12, after.Password.MinLength)
	assert.Equal(t, company, after.Ask["company_name"])
	assert.Equal(t, before.Ask["email"], after.Ask["email"])
	var asked []string
	for _, field := range app.askSignUp(t).Fields {
		asked = append(asked, field.Name)
	}
	assert.Contains(t, asked, "company_name", "the sign-up page asks for it at once")

	require.NoError(t, sdk.Signup.Update(t.Context(), project, zitadel.SignupRules{
		Ask: map[string]*zitadel.SignupField{"company_name": nil},
	}))
	after, err = sdk.Signup.Get(t.Context(), project)
	require.NoError(t, err)
	assert.Equal(t, before.Ask, after.Ask)
	assert.Equal(t, 12, after.Password.MinLength)

	// What a person signs in with can't be taken off the form.
	err = sdk.Signup.Update(t.Context(), project, zitadel.SignupRules{Ask: map[string]*zitadel.SignupField{"email": nil}})
	require.ErrorContains(t, err, "people sign in with it")
}
