//go:build postgres_integration || sqlite_integration

// TODO: enable spanner tests once user repository supports it

package integration_test

import (
	"encoding/json"
	"fmt"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

func TestCreateUser(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	params := api.CreateUserParams{
		ProjectID: api.ProjectID(project.ID),
		TeamID:    api.OptTeamID{Set: true, Value: api.TeamID(team.ID)},
	}

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		tcs := []struct {
			name     string
			params   api.CreateUserParams
			userjson string
		}{
			{
				name: "user with all optional properties",
				params: api.CreateUserParams{
					ProjectID: api.ProjectID(project.ID),
				},
				userjson: helpers.MustMarshal(t, map[string]any{
					"schema": test_data.UserSchemaURL,
					"attributes": map[string]any{
						"email":       "john.doe.withalloptionalproperties@example.com",
						"givenName":   "John",
						"familyName":  "Doe",
						"dateOfBirth": "1990-05-12",
						"password":    "my-strong-password",
					},
				}),
			},
			{
				name: "user with no optional properties",
				params: api.CreateUserParams{
					ProjectID: api.ProjectID(project.ID),
				},
				userjson: helpers.MustMarshal(t, map[string]any{
					"schema": test_data.UserSchemaURL,
					"attributes": map[string]any{
						"email":      "john.doe.withoutoptionalproperties@example.com",
						"givenName":  "John",
						"familyName": "Doe",
						"password":   "my-strong-password",
					},
				}),
			},
			{
				name: "user without team membership",
				params: api.CreateUserParams{
					ProjectID: api.ProjectID(project.ID),
				},
				userjson: helpers.MustMarshal(t, map[string]any{
					"schema": test_data.UserSchemaURL,
					"attributes": map[string]any{
						"email":      "john.doe.withoutteammembership@example.com",
						"givenName":  "John",
						"familyName": "Doe",
						"password":   "my-strong-password",
					},
				}),
			},
			{
				name: "user with team membership",
				params: api.CreateUserParams{
					ProjectID: api.ProjectID(project.ID),
					TeamID:    api.OptTeamID{Set: true, Value: api.TeamID(team.ID)},
				},
				userjson: helpers.MustMarshal(t, map[string]any{
					"schema": test_data.UserSchemaURL,
					"attributes": map[string]any{
						"email":      "john.doe.withteammembermship@example.com",
						"givenName":  "John",
						"familyName": "Doe",
						"password":   "my-strong-password",
					},
				}),
			},
			{
				name: "user with empty value for optional properties",
				params: api.CreateUserParams{
					ProjectID: api.ProjectID(project.ID),
				},
				userjson: helpers.MustMarshal(t, map[string]any{
					"schema": test_data.UserSchemaURL,
					"attributes": map[string]any{
						"email":       "john.doe.emptyvalueoptionalproperties@example.com",
						"password":    "my-strong-password",
						"name":        "",
						"phoneNumber": "",
					},
				}),
			},
		}
		for _, tc := range tcs {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				user := &api.CreateUserRequest{}
				err := user.UnmarshalJSON([]byte(tc.userjson))
				require.NoError(t, err)

				resp, err := client.CreateUser(t.Context(), user, tc.params)
				assert.NoError(t, err)

				assert.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))
			})
		}

		t.Run("attributes may use envelope names", func(t *testing.T) {
			t.Parallel()

			// The envelope and the schema-defined content are separate
			// namespaces, so a schema is free to declare `id` or `metadata`.
			// Neither collides with the server's own fields.
			user := &api.CreateUserRequest{}
			require.NoError(t, user.UnmarshalJSON([]byte(helpers.MustMarshal(t, map[string]any{
				"schema": test_data.UserSchemaURL,
				"attributes": map[string]any{
					"email":    "john.doe.envelopenames@example.com",
					"password": "my-strong-password",
					"id":       "the-schema-owns-this-one",
					"metadata": "so-is-this",
				},
			}))))

			resp, err := client.CreateUser(t.Context(), user, params)
			require.NoError(t, err)
			require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))

			created := resp.(*api.User)
			assert.True(t, strings.HasPrefix(string(created.ID), "user_"),
				"the envelope id is the minted one, not the attribute")
			assert.Equal(t, "the-schema-owns-this-one", userProp(t, *created, "id"))
			assert.Equal(t, "so-is-this", userProp(t, *created, "metadata"))
			assert.Equal(t, api.UserMetadataStatusActive, created.Metadata.Status)
		})
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()

		t.Run("invalid user data according to schema", func(t *testing.T) {
			t.Parallel()

			tcs := []struct {
				name     string
				userjson string
			}{
				{
					// The email-only default schema still enforces `required`,
					// so a user missing email is rejected. (A value-constraint
					// case like maxLength lived on `givenName`, which the
					// minimal default no longer defines; that enforcement is
					// covered at the domain layer in
					// flow_field_validation_test.go.)
					name: "missing required email property",
					userjson: helpers.MustMarshal(t, map[string]any{
						"schema": test_data.UserSchemaURL,
						"attributes": map[string]any{
							"givenName":  "John",
							"familyName": "Doe",
							"password":   "my-strong-password",
						},
					}),
				},
				{
					// A user is stored as its attribute rows, so an empty
					// document has nothing to write and the dialects refuse
					// it — this pins that the answer is 400 and not their
					// 500. Against this schema `required` reports it first;
					// the guard itself is pinned on an all-optional schema in
					// TestNewCreateUser_AttributesRequired.
					name: "empty attributes",
					userjson: helpers.MustMarshal(t, map[string]any{
						"schema":     test_data.UserSchemaURL,
						"attributes": map[string]any{},
					}),
				},
			}

			for _, tc := range tcs {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()

					user := &api.CreateUserRequest{}
					err := user.UnmarshalJSON([]byte(tc.userjson))
					require.NoError(t, err)

					resp, err := client.CreateUser(t.Context(), user, params)
					assert.NoError(t, err)

					assert.IsType(t, &api.CreateUserBadRequest{}, resp, helpers.MustMarshal(t, resp))
				})
			}
		})

		t.Run("a caller-supplied id is refused", func(t *testing.T) {
			t.Parallel()

			// ADR 047 section 4: a create body must not carry a client-chosen
			// resource primary key. The request schema is closed, so the field
			// is refused rather than skipped — the generated client cannot
			// express it, hence the raw request.
			body := helpers.MustMarshal(t, map[string]any{
				"schema":     test_data.UserSchemaURL,
				"id":         "user_supplied_by_the_caller",
				"attributes": harness.EnsureTestData(t).Generator.GenerateUser(t, "testcreateuser.suppliedid@example.com"),
			})

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
				harness.APIBaseURL(t)+"/projects/"+project.ID+"/users", strings.NewReader(body))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+harness.ProjectSecret(t, project))

			resp, err := harness.EnsureHttpClient(t).Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			answer, err := io.ReadAll(resp.Body)
			require.NoError(t, err)

			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(answer))
		})

		t.Run("duplicate mail address", func(t *testing.T) {
			t.Parallel()

			user := &api.CreateUserRequest{}
			err := user.UnmarshalJSON([]byte(helpers.MustMarshal(t, map[string]any{
				"schema":     test_data.UserSchemaURL,
				"attributes": harness.EnsureTestData(t).Generator.GenerateUser(t, "testcreateuser.error.duplicatemailaddress@example.com"),
			})))
			require.NoError(t, err)

			resp, err := client.CreateUser(t.Context(), user, params)
			require.NoError(t, err)
			require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))

			resp, err = client.CreateUser(t.Context(), user, params)
			assert.NoError(t, err)
			require.IsType(t, &api.CreateUserConflict{}, resp, helpers.MustMarshal(t, resp))
			conflict := resp.(*api.CreateUserConflict)
			assert.Equal(t, api.ErrorCode(domain.ErrUserAlreadyExists().Code), api.ErrorCode(conflict.Type))
			assert.JSONEq(t, `{"fields":["attributes.email"]}`, string(conflict.UserAlreadyExists.Details.Value["details"]))
		})
	})
}

// TestCreateUser_LifecycleOwner holds `lifecycle_owner_team_id` on the wire
// (ADR 024): the created user is owned by the team and on its roster, and the
// team's deactivation reaches them. The rules themselves are the domain's and
// the service's tests.
func TestCreateUser_LifecycleOwner(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	teams := harness.EnsureTeamService(t)
	owner, err := teams.Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	other, err := teams.Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	create := func(t *testing.T, email string, params api.CreateUserParams) api.CreateUserRes {
		t.Helper()
		user := &api.CreateUserRequest{}
		require.NoError(t, user.UnmarshalJSON([]byte(helpers.MustMarshal(t, map[string]any{
			"schema":     test_data.UserSchemaURL,
			"attributes": harness.EnsureTestData(t).Generator.GenerateUser(t, email),
		}))))
		params.ProjectID = api.ProjectID(project.ID)
		resp, err := client.CreateUser(t.Context(), user, params)
		require.NoError(t, err)
		return resp
	}
	ownedBy := api.NewOptTeamID(api.TeamID(owner.ID))

	resp := create(t, "testcreateuser.lifecycleowner@example.com", api.CreateUserParams{ProjectID: api.ProjectID(project.ID), LifecycleOwnerTeamID: ownedBy})
	require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))
	created := resp.(*api.User)
	assert.Equal(t, api.NewOptNilString(owner.ID), created.Metadata.LifecycleOwnerTeamID)

	roster, err := client.ListUserTeams(t.Context(), api.ListUserTeamsParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(created.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.ListUserTeamsResponse{}, roster, helpers.MustMarshal(t, roster))
	require.Len(t, roster.(*api.ListUserTeamsResponse).Teams, 1, "the owner has the user on its roster")
	assert.Equal(t, owner.ID, roster.(*api.ListUserTeamsResponse).Teams[0].ID)

	differing := create(t, "testcreateuser.lifecycleowner.differing@example.com", api.CreateUserParams{
		ProjectID:            api.ProjectID(project.ID),
		TeamID:               api.NewOptTeamID(api.TeamID(other.ID)),
		LifecycleOwnerTeamID: ownedBy,
	})
	require.IsType(t, &api.CreateUserBadRequest{}, differing, helpers.MustMarshal(t, differing))

	// Deactivating the owner deactivates the user, and it takes on no new one.
	require.NoError(t, teams.Delete(t.Context(), project.ID, owner.ID))
	got, err := harness.EnsureUserFixture(t).GetByID(t.Context(), project.ID, string(created.ID))
	require.NoError(t, err)
	assert.Equal(t, domain.UserStatusDeactivated, got.Metadata.Status)

	late := create(t, "testcreateuser.lifecycleowner.late@example.com", api.CreateUserParams{ProjectID: api.ProjectID(project.ID), LifecycleOwnerTeamID: ownedBy})
	require.IsType(t, &api.CreateUserBadRequest{}, late, helpers.MustMarshal(t, late))
	assert.Equal(t, api.ErrorCode(domain.ErrUserInvalid().Code), api.ErrorCode(late.(*api.CreateUserBadRequest).Type))

	// Nor does it take on a new member.
	member := create(t, "testcreateuser.lifecycleowner.latemember@example.com", api.CreateUserParams{ProjectID: api.ProjectID(project.ID), TeamID: ownedBy})
	require.IsType(t, &api.CreateUserBadRequest{}, member, helpers.MustMarshal(t, member))
	assert.Equal(t, api.ErrorCode(domain.ErrUserInvalid().Code), api.ErrorCode(member.(*api.CreateUserBadRequest).Type))
}

func TestDeleteUser(t *testing.T) {
	t.Parallel()

	// ARRANGE
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		t.Run("simple delete", func(t *testing.T) {
			t.Parallel()

			user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
				ProjectID:  project.ID,
				SchemaURL:  test_data.UserSchemaURL,
				Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testdeleteuser@example.com"),
			})
			require.NoError(t, err)

			// ACT
			deleteParams := api.DeleteUserParams{
				ProjectID: api.ProjectID(project.ID),
				UserID:    api.UserID(user.ID),
			}
			deleteResp, err := client.DeleteUser(t.Context(), deleteParams)
			require.NoError(t, err)

			// ASSERT
			assert.IsType(t, &api.DeleteUserNoContent{}, deleteResp, helpers.MustMarshal(t, deleteResp))

			getUserParams := api.GetUserParams{
				ProjectID: api.ProjectID(project.ID),
				UserID:    api.UserID(user.ID),
			}
			getResp, err := client.GetUser(t.Context(), getUserParams)
			require.NoError(t, err)

			assert.IsType(t, &api.GetUserNotFound{}, getResp, helpers.MustMarshal(t, getResp))
		})

		t.Run("unknown user should not return 404", func(t *testing.T) {
			t.Parallel()

			// ACT
			deleteParams := api.DeleteUserParams{
				ProjectID: api.ProjectID(project.ID),
				UserID:    api.UserID("user_idwhichdoesnotexist"),
			}
			deleteResp, err := client.DeleteUser(t.Context(), deleteParams)
			require.NoError(t, err)

			// ASSERT
			assert.IsType(t, &api.DeleteUserNoContent{}, deleteResp, helpers.MustMarshal(t, deleteResp))
		})

		t.Run("delete user with active session", func(t *testing.T) {
			t.Parallel()

			const email = "testdeleteuserwithsession@example.com"
			const password = "pass123$"

			userService := harness.EnsureUserService(t)

			user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
				ProjectID:  project.ID,
				SchemaURL:  test_data.UserSchemaURL,
				Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, email),
			})
			require.NoError(t, err)
			userID := user.ID

			err = userService.SetPassword(releaseContext(t), service.SetPasswordInput{
				ProjectID: project.ID,
				UserID:    userID,
				Password:  password,
			})
			require.NoError(t, err)

			_, err = helpers.CreateSessionUsingPassword(t,
				harness.EnsureAuthAttemptService(t),
				harness.EnsureSessionService(t),
				project.ID, email, password,
			)
			require.NoError(t, err)

			// ACT
			deleteParams := api.DeleteUserParams{
				ProjectID: api.ProjectID(project.ID),
				UserID:    api.UserID(userID),
			}
			deleteResp, err := client.DeleteUser(t.Context(), deleteParams)
			require.NoError(t, err)

			// ASSERT
			assert.IsType(t, &api.DeleteUserNoContent{}, deleteResp, helpers.MustMarshal(t, deleteResp))

			getUserParams := api.GetUserParams{
				ProjectID: api.ProjectID(project.ID),
				UserID:    api.UserID(userID),
			}
			getResp, err := client.GetUser(t.Context(), getUserParams)
			require.NoError(t, err)

			assert.IsType(t, &api.GetUserNotFound{}, getResp, helpers.MustMarshal(t, getResp))
		})
	})
}

func TestGetUserPasswordState(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  project.ID,
		SchemaURL:  test_data.UserSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testgetuserpassword@example.com"),
	})
	require.NoError(t, err)
	params := api.GetUserPasswordStateParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)}
	setAt := func(t *testing.T) api.OptDateTime {
		t.Helper()
		resp, err := client.GetUserPasswordState(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.UserPasswordState{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.UserPasswordState).SetAt
	}
	assert.False(t, setAt(t).IsSet(), "a user without a password has no set_at")

	deployPrimary(t, project.ID)
	resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "fake-password"},
		api.SetUserPasswordParams{ProjectID: api.ProjectID(project.ID), UserID: params.UserID})
	require.NoError(t, err)
	require.IsType(t, &api.SetUserPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))

	got := setAt(t)
	require.True(t, got.IsSet())
	// The database stamps it, on its own clock.
	assert.WithinDuration(t, time.Now(), got.Value, time.Minute)

	t.Run("password sign-in turned off in the primary release reads enabled as off", func(t *testing.T) {
		t.Parallel()
		off, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		createdUnder := deployWithout(t, off, "password")
		offUser, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  off.ID,
			SchemaURL:  createdUnder,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "password.state.off@example.com"),
		})
		require.NoError(t, err)
		offClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, offClient, off)

		resp, err := offClient.GetUserPasswordState(t.Context(), api.GetUserPasswordStateParams{ProjectID: api.ProjectID(off.ID), UserID: api.UserID(offUser.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.UserPasswordState{}, resp, helpers.MustMarshal(t, resp))
		assert.False(t, resp.(*api.UserPasswordState).Enabled)
	})

	t.Run("unknown user", func(t *testing.T) {
		resp, err := client.GetUserPasswordState(t.Context(), api.GetUserPasswordStateParams{ProjectID: api.ProjectID(project.ID), UserID: "user_unknown"})
		require.NoError(t, err)
		require.IsType(t, &api.GetUserPasswordStateNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("user.not_found"), api.ErrorCode(resp.(*api.GetUserPasswordStateNotFound).Type))
	})
}

func TestSetUserPassword(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	deployPrimary(t, project.ID)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	// Each subtest gets its own user: the subtests run in parallel and the
	// password upsert is last-writer-wins on (project_id, user_id), so with a
	// shared user a sibling's SetUserPassword can land between this subtest's
	// write and its proof check and reject the proof.
	createUser := func(t *testing.T, email string) (api.SetUserPasswordParams, string) {
		t.Helper()
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, email),
		})
		require.NoError(t, err)
		return api.SetUserPasswordParams{
			ProjectID: api.ProjectID(project.ID),
			UserID:    api.UserID(user.ID),
		}, user.StringAttribute("email")
	}

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		t.Run("create initial password", func(t *testing.T) {
			t.Parallel()

			params, userEmail := createUser(t, "testsetuserpassword.initial@example.com")

			const password = "fake-password"
			request := &api.SetUserPasswordRequest{
				Password: password,
			}

			resp, err := client.SetUserPassword(t.Context(), request, params)
			assert.NoError(t, err)
			assert.IsType(t, &api.SetUserPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))

			// ensure we can create a session using the credentials
			_, err = helpers.CreateSessionUsingPassword(t,
				harness.EnsureAuthAttemptService(t),
				harness.EnsureSessionService(t),
				project.ID, userEmail, password)
			assert.NoError(t, err)
		})

		t.Run("update password", func(t *testing.T) {
			t.Parallel()

			params, userEmail := createUser(t, "testsetuserpassword.update@example.com")

			const originalPassword = "fake-password"
			request := &api.SetUserPasswordRequest{
				Password: originalPassword,
			}

			resp, err := client.SetUserPassword(t.Context(), request, params)
			assert.NoError(t, err)
			assert.IsType(t, &api.SetUserPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))

			const newPassword = "new-password"

			request = &api.SetUserPasswordRequest{
				Password: newPassword,
			}

			resp, err = client.SetUserPassword(t.Context(), request, params)
			assert.NoError(t, err)
			assert.IsType(t, &api.SetUserPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))

			// ensure we can create a session using the new password
			_, err = helpers.CreateSessionUsingPassword(t,
				harness.EnsureAuthAttemptService(t),
				harness.EnsureSessionService(t),
				project.ID, userEmail, newPassword)
			assert.NoError(t, err)

			// ensure we cannot create a session using the original password
			_, err = helpers.CreateSessionUsingPassword(t,
				harness.EnsureAuthAttemptService(t),
				harness.EnsureSessionService(t),
				project.ID, userEmail, originalPassword)
			assert.ErrorAs(t, err, new(domain.ErrAuthAttemptProofRejected(nil)))
		})

		t.Run("64 characters", func(t *testing.T) {
			t.Parallel()

			params, userEmail := createUser(t, "testsetuserpassword.max@example.com")

			password := strings.Repeat("a", domain.MaxPasswordLength)
			resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: password}, params)
			assert.NoError(t, err)
			assert.IsType(t, &api.SetUserPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))

			_, err = helpers.CreateSessionUsingPassword(t,
				harness.EnsureAuthAttemptService(t),
				harness.EnsureSessionService(t),
				project.ID, userEmail, password)
			assert.NoError(t, err)
		})

		t.Run("either composition of the same characters signs in", func(t *testing.T) {
			t.Parallel()

			params, userEmail := createUser(t, "testsetuserpassword.nfc@example.com")

			const (
				decomposed = "cafe\u0301-au-lait" // e + combining acute accent
				composed   = "caf\u00e9-au-lait"  // é as one code point
			)
			resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: decomposed}, params)
			assert.NoError(t, err)
			assert.IsType(t, &api.SetUserPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))

			for _, typed := range []string{composed, decomposed} {
				_, err = helpers.CreateSessionUsingPassword(t,
					harness.EnsureAuthAttemptService(t),
					harness.EnsureSessionService(t),
					project.ID, userEmail, typed)
				assert.NoError(t, err, "%+q", typed)
			}
		})
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()

		badRequest := func(t *testing.T, password string, code string) {
			t.Helper()
			params, _ := createUser(t, "testsetuserpassword."+code+"@example.com")
			resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: password}, params)
			assert.NoError(t, err)
			require.IsType(t, &api.SetUserPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
			assert.Equal(t, code, string(resp.(*api.SetUserPasswordBadRequest).Type))
		}

		t.Run("longer than 64 characters", func(t *testing.T) {
			t.Parallel()
			// The server's cap is reported in the password policy's shape,
			// as a max_length violation, whether or not a policy exists.
			params, _ := createUser(t, "testsetuserpassword.toolong@example.com")
			resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: strings.Repeat("a", domain.MaxPasswordLength+1)}, params)
			assert.NoError(t, err)
			require.IsType(t, &api.SetUserPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
			body := resp.(*api.SetUserPasswordBadRequest)
			assert.Equal(t, domain.ErrUserPasswordPolicyViolation(nil).Code, string(body.Type))
			assert.JSONEq(t, `{"violations":{"max_length":64}}`, string(body.UserPasswordPolicyViolation.Details.Value["details"]))
		})

		t.Run("empty", func(t *testing.T) {
			t.Parallel()
			badRequest(t, "", domain.ErrUserPasswordEmpty().Code)
		})

		t.Run("more bytes than bcrypt takes", func(t *testing.T) {
			t.Parallel()
			// The harness hashes with bcrypt, which stops at 72 bytes: 64
			// code points pass the length rule but are 128 bytes here.
			params, _ := createUser(t, "testsetuserpassword.bcrypt@example.com")
			resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: strings.Repeat("ü", domain.MaxPasswordLength)}, params)
			assert.NoError(t, err)
			require.IsType(t, &api.SetUserPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
			assert.Equal(t, domain.ErrUserPasswordTooLong().Code, string(resp.(*api.SetUserPasswordBadRequest).Type))
		})

		t.Run("user not found", func(t *testing.T) {
			t.Parallel()

			// A fresh project guarantees the user id cannot exist; the call
			// must carry that project's own secret now that the management
			// API binds every operation to the token's project.
			project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
			require.NoError(t, err)

			projClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, projClient, project)

			request := &api.SetUserPasswordRequest{
				Password: "fake-password",
			}
			params := api.SetUserPasswordParams{
				ProjectID: api.ProjectID(project.ID),
				UserID:    api.UserID("user_does-not-exist"),
			}

			resp, err := projClient.SetUserPassword(t.Context(), request, params)
			assert.NoError(t, err)

			assert.IsType(t, &api.SetUserPasswordNotFound{}, resp, helpers.MustMarshal(t, resp))
		})
	})
}

func TestGetUser(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  project.ID,
		SchemaURL:  test_data.UserSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testgetuser@example.com"),
	})
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	params := api.GetUserParams{
		ProjectID: api.ProjectID(project.ID),
		UserID:    api.UserID(user.ID),
	}

	resp, err := client.GetUser(t.Context(), params)
	assert.NoError(t, err)

	require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))

	// The roster lives at /users/{user_id}/teams; the user itself only reports
	// who owns its lifecycle, and this one is self-owned.
	assert.True(t, resp.(*api.User).Metadata.LifecycleOwnerTeamID.Null)
}

func TestPatchUser(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	createUser := func(t *testing.T, email string) *domain.User {
		t.Helper()
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, email),
		})
		require.NoError(t, err)
		return user
	}
	t.Run("ok", func(t *testing.T) {
		t.Parallel()
		user := createUser(t, "testpatchuser.ok@example.com")

		resp, err := client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"attributes": map[string]any{
				"email":    "testpatchuser.ok.patched@example.com",
				"nickname": "Patched",
			},
		}), api.UpdateUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))

		patched := resp.(*api.User)
		assert.Equal(t, "testpatchuser.ok.patched@example.com", userProp(t, *patched, "email"))
		assert.Equal(t, "Patched", userProp(t, *patched, "nickname"))
	})

	t.Run("null deletes an attribute", func(t *testing.T) {
		t.Parallel()
		user := createUser(t, "testpatchuser.null@example.com")
		params := api.UpdateUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)}

		resp, err := client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"attributes": map[string]any{"nickname": "Ephemeral"},
		}), params)
		require.NoError(t, err)
		require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))

		resp, err = client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"attributes": map[string]any{"nickname": nil},
		}), params)
		require.NoError(t, err)
		require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))
		_, stillThere := resp.(*api.User).Attributes["nickname"]
		assert.False(t, stillThere, "null deletes the attribute")
	})

	t.Run("merged result is validated against the schema", func(t *testing.T) {
		t.Parallel()
		user := createUser(t, "testpatchuser.invalid@example.com")

		resp, err := client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"attributes": map[string]any{"email": 5},
		}), api.UpdateUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.UpdateUserBadRequest{}, resp, helpers.MustMarshal(t, resp))
		// Answered like request validation: the field is named, its value is not.
		invalid := resp.(*api.UpdateUserBadRequest)
		assert.Equal(t, api.ErrorCode(domain.ErrRequestInvalid().Code), api.ErrorCode(invalid.Type))
		assert.Equal(t, domain.ErrRequestInvalid().Message, invalid.ReqInvalid.Message)
		assert.JSONEq(t, `{"fields":["attributes.email"]}`, string(invalid.ReqInvalid.Details.Value["details"]))
	})

	t.Run("an unknown schema pointer is refused", func(t *testing.T) {
		t.Parallel()
		user := createUser(t, "testpatchuser.unknownschema@example.com")

		resp, err := client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"schema": "https://example.com/schemas/does-not-exist",
		}), api.UpdateUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)})
		require.NoError(t, err)
		assert.IsType(t, &api.UpdateUserBadRequest{}, resp, helpers.MustMarshal(t, resp))
	})

	// Two revisions of one logical schema: v2 drops nickname and requires
	// country. Both are closed, so a value the target does not declare must be
	// removed by the patch.
	revisionSchema := func(revision string, properties, required string) string {
		return `{
			"title": "PatchRevisionsSchema",
			"metaSchema": "https://test.example.schemas.com/schemas/user-schema.json",
			"$id": "https://patch-revisions.example.com/schemas/` + revision + `.json",
			"kind": "user-schema",
			"objectType": "patch-revisions-user",
			"type": "object",
			"additionalProperties": false,
			"x-identifier": "email",
			"x-auth-methods": {"password": {"enabled": true}},
			"required": ` + required + `,
			"properties": {
				"email": {"type": "string", "format": "email", "x-unique": "project"},
				` + properties + `
			}
		}`
	}
	revisionV1 := harness.CreateUserSchema(t, project, revisionSchema("v1",
		`"nickname": {"type": "string"}`, `["email"]`))
	revisionV2 := harness.CreateUserSchema(t, project, revisionSchema("v2",
		`"country": {"type": "string"}`, `["email", "country"]`))

	createRevisionUser := func(t *testing.T, email string) *domain.User {
		t.Helper()
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  revisionV1,
			Attributes: map[string]any{"email": email, "nickname": "Nick"},
		})
		require.NoError(t, err)
		return user
	}
	getUser := func(t *testing.T, userID string) *api.User {
		t.Helper()
		resp, err := client.GetUser(t.Context(), api.GetUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.User)
	}
	requireAttributesInvalid := func(t *testing.T, resp api.UpdateUserRes, wantFields string) {
		t.Helper()
		require.IsType(t, &api.UpdateUserBadRequest{}, resp, helpers.MustMarshal(t, resp))
		invalid := resp.(*api.UpdateUserBadRequest)
		assert.Equal(t, api.ErrorCode(domain.ErrRequestInvalid().Code), api.ErrorCode(invalid.Type))
		assert.JSONEq(t, wantFields, string(invalid.ReqInvalid.Details.Value["details"]))
	}

	t.Run("an older revision is validated like a newer one", func(t *testing.T) {
		t.Parallel()
		user := createRevisionUser(t, "testpatchuser.olderrevision@example.com")
		params := api.UpdateUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)}

		// Forward: v2 requires country and does not declare nickname.
		resp, err := client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"schema": revisionV2,
		}), params)
		require.NoError(t, err)
		requireAttributesInvalid(t, resp, `{"fields":["attributes.country","attributes.nickname"]}`)
		unchanged := getUser(t, user.ID)
		assert.Equal(t, revisionV1, unchanged.Schema)
		assert.Equal(t, "Nick", userProp(t, *unchanged, "nickname"))

		resp, err = client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"schema":     revisionV2,
			"attributes": map[string]any{"country": "CH", "nickname": nil},
		}), params)
		require.NoError(t, err)
		require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, revisionV2, resp.(*api.User).Schema)

		// Backward: v1 does not declare country, so the same validation
		// refuses keeping it, and the user is left unchanged.
		resp, err = client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"schema": revisionV1,
		}), params)
		require.NoError(t, err)
		requireAttributesInvalid(t, resp, `{"fields":["attributes.country"]}`)
		unchanged = getUser(t, user.ID)
		assert.Equal(t, revisionV2, unchanged.Schema)
		assert.Equal(t, "CH", userProp(t, *unchanged, "country"))

		resp, err = client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"schema":     revisionV1,
			"attributes": map[string]any{"country": nil},
		}), params)
		require.NoError(t, err)
		require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))
		moved := resp.(*api.User)
		assert.Equal(t, revisionV1, moved.Schema)
		_, hasCountry := moved.Attributes["country"]
		assert.False(t, hasCountry)
		_, hasNickname := moved.Attributes["nickname"]
		assert.False(t, hasNickname, "v1 declares nickname, but the value removed by the forward move stays removed")
	})

	t.Run("duplicate mail address", func(t *testing.T) {
		t.Parallel()
		createUser(t, "testpatchuser.taken@example.com")
		userB := createUser(t, "testpatchuser.claimant@example.com")

		resp, err := client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"attributes": map[string]any{"email": "testpatchuser.taken@example.com"},
		}), api.UpdateUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(userB.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.UpdateUserConflict{}, resp, helpers.MustMarshal(t, resp))
		// The taken attribute is named, the user holding it is not.
		conflict := resp.(*api.UpdateUserConflict)
		assert.Equal(t, api.ErrorCode(domain.ErrUserAlreadyExists().Code), api.ErrorCode(conflict.Type))
		assert.JSONEq(t, `{"fields":["attributes.email"]}`, string(conflict.UserAlreadyExists.Details.Value["details"]))
	})

	t.Run("unknown user", func(t *testing.T) {
		t.Parallel()

		resp, err := client.UpdateUser(t.Context(), patchUserRequest(t, map[string]any{
			"attributes": map[string]any{"nickname": "Nobody"},
		}), api.UpdateUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID("user_does-not-exist")})
		require.NoError(t, err)
		assert.IsType(t, &api.UpdateUserNotFound{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("empty patch is refused", func(t *testing.T) {
		t.Parallel()
		user := createUser(t, "testpatchuser.empty@example.com")

		// The request schema requires at least one property, so the generated
		// client cannot express an empty patch — raw request.
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch,
			harness.APIBaseURL(t)+"/projects/"+project.ID+"/users/"+user.ID, strings.NewReader(`{}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+harness.ProjectSecret(t, project))

		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(body))
	})
}

// patchUserRequest builds a PATCH /users/{user_id} body from a plain map, so a
// test can send JSON null to delete an attribute.
func patchUserRequest(t *testing.T, body map[string]any) *api.PatchUserRequest {
	t.Helper()
	req := &api.PatchUserRequest{}
	require.NoError(t, req.UnmarshalJSON([]byte(helpers.MustMarshal(t, body))))
	return req
}

// TestPatchUserFailedMigration pins the guarantee #1507 makes: a patch that
// moves a user to another schema and fails changes neither the user's
// attributes nor its schema reference. Three of the failures are decided in
// Prepare, before the write transaction, so nothing is written for them; the
// unknown schema reference is kept to match #1659 one to one, its 400 is also
// covered by TestPatchUser. The unique collision is decided by the attribute
// insert inside the transaction, after the old rows were already deleted, so
// it is the case that would leak a partial write.
func TestPatchUserFailedMigration(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	// Every revision shares the object type and declares the same uniqueness
	// rules, since #1507 rejects a migration that changes them. Each one
	// changes a single rule of the first: a property it requires, an enum, or
	// an optional property it adds.
	revision := func(t *testing.T, required []string, properties string) string {
		t.Helper()
		return harness.CreateUserSchema(t, project, fmt.Sprintf(`{
			"title": "MigrationUser",
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"metaSchema": "%s/user-schema.json",
			"kind": "user-schema",
			"objectType": "migration-user",
			"type": "object",
			"x-auth-methods": {"passkey": {"enabled": true}},
			"required": %s,
			"properties": {
				"username": {"type": "string", "x-unique": "project"},
				"nickname": {"type": "string"},
				%s
			}
		}`, helpers.BuiltinSchemaBaseURL, helpers.MustMarshal(t, required), properties))
	}
	initialSchema := revision(t, []string{"username"}, `
		"color": {"type": "string"}`)
	requiresGivenName := revision(t, []string{"username", "givenName"}, `
		"color": {"type": "string"},
		"givenName": {"type": "string"}`)
	restrictsColor := revision(t, []string{"username"}, `
		"color": {"type": "string", "enum": ["red", "blue"]}`)
	addsLanguage := revision(t, []string{"username"}, `
		"color": {"type": "string"},
		"preferredLanguage": {"type": "string"}`)

	users := harness.EnsureUserService(t)
	createUser := func(t *testing.T, attributes map[string]any) (*domain.User, error) {
		t.Helper()
		return users.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  initialSchema,
			Attributes: attributes,
		})
	}

	// stored is what a failed migration must leave alone, read from storage
	// rather than from the response.
	type stored struct {
		schemaURL  string
		attributes map[string]any
		updatedAt  time.Time
	}
	readStored := func(t *testing.T, userID string) stored {
		t.Helper()
		user, err := users.GetUserByID(t.Context(), service.GetUserInput{ProjectID: project.ID, UserID: userID})
		require.NoError(t, err)
		attributes, err := user.Attributes.ToMap()
		require.NoError(t, err)
		return stored{
			schemaURL:  user.SchemaURL,
			attributes: attributes,
			updatedAt:  user.Metadata.UpdatedAt,
		}
	}

	for _, tc := range []struct {
		name         string
		targetSchema string
		// collide has another user claim a username first, and the patch
		// takes it over in the same request as the move.
		collide    bool
		wantStatus any
		wantCode   string
		// wantFields, when set, is the details.fields a schema failure names.
		wantFields string
	}{
		{
			name:         "a required attribute of the target revision is missing",
			targetSchema: requiresGivenName,
			wantStatus:   &api.UpdateUserBadRequest{},
			wantCode:     domain.ErrRequestInvalid().Code,
			wantFields:   `{"fields":["attributes.givenName"]}`,
		},
		{
			name:         "a value violates a tightened rule",
			targetSchema: restrictsColor,
			wantStatus:   &api.UpdateUserBadRequest{},
			wantCode:     domain.ErrRequestInvalid().Code,
			wantFields:   `{"fields":["attributes.color"]}`,
		},
		{
			name:         "a value collides with another user's unique attribute",
			targetSchema: addsLanguage,
			collide:      true,
			wantStatus:   &api.UpdateUserConflict{},
			wantCode:     domain.ErrUserAlreadyExists().Code,
		},
		{
			name:         "the target schema reference does not exist",
			targetSchema: "https://example.com/schemas/migration-user-does-not-exist",
			wantStatus:   &api.UpdateUserBadRequest{},
			wantCode:     domain.ErrUserInvalid().Code,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			suffix := helpers.RandString(8)
			taken := "holder-" + suffix
			if tc.collide {
				_, err := createUser(t, map[string]any{"username": taken})
				require.NoError(t, err)
			}
			username := "migrant-" + suffix
			user, err := createUser(t, map[string]any{
				"username": username,
				"nickname": "nick-" + suffix,
				"color":    "green",
			})
			require.NoError(t, err)
			before := readStored(t, user.ID)

			body := map[string]any{"schema": tc.targetSchema}
			if tc.collide {
				body["attributes"] = map[string]any{"username": taken, "preferredLanguage": "en"}
			}
			resp, err := client.UpdateUser(t.Context(), patchUserRequest(t, body), api.UpdateUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)})
			require.NoError(t, err)
			require.IsType(t, tc.wantStatus, resp, helpers.MustMarshal(t, resp))
			assertAuthzError(t, resp, tc.wantCode)
			if tc.wantFields != "" {
				assert.JSONEq(t, tc.wantFields, string(resp.(*api.UpdateUserBadRequest).ReqInvalid.Details.Value["details"]))
			}

			after := readStored(t, user.ID)
			assert.Equal(t, before.schemaURL, after.schemaURL, "schema reference")
			assert.Equal(t, before.attributes, after.attributes, "attributes")
			assert.True(t, before.updatedAt.Equal(after.updatedAt), "updated_at moved from %s to %s", before.updatedAt, after.updatedAt)

			// The original username must still be this user's unique
			// claim, so a second user cannot take it.
			_, err = createUser(t, map[string]any{"username": username})
			assert.ErrorIs(t, err, domain.ErrUserAlreadyExists(), "the original username must still be claimed")
		})
	}
}

func TestPatchMyUser(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)

		userService := harness.EnsureUserService(t)
		user, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testpatchmyuser@example.com"),
		})
		require.NoError(t, err)

		const password = "fake-password"
		require.NoError(t, userService.SetPassword(releaseContext(t), service.SetPasswordInput{
			ProjectID: project.ID,
			UserID:    user.ID,
			Password:  password,
		}))

		session, err := helpers.CreateSessionUsingPassword(t,
			harness.EnsureAuthAttemptService(t),
			harness.EnsureSessionService(t),
			project.ID,
			user.StringAttribute("email"),
			password,
		)
		require.NoError(t, err)
		tokenCrypter, err := harness.EnsureKeyService(t).GetProjectCrypter(t.Context(), project.ID, domain.EncryptionKeyPurposeToken)
		require.NoError(t, err)
		sessionToken, err := session.Token(tokenCrypter)
		require.NoError(t, err)
		client.SetSessionToken(sessionToken)

		patch := &api.PatchMyUserRequest{}
		require.NoError(t, patch.UnmarshalJSON([]byte(helpers.MustMarshal(t, map[string]any{
			"attributes": map[string]any{"nickname": "Myself"},
		}))))

		resp, err := client.UpdateMyUser(t.Context(), patch, api.UpdateMyUserParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, "Myself", userProp(t, *resp.(*api.User), "nickname"))
	})

	t.Run("missing session cookie", func(t *testing.T) {
		t.Parallel()

		// The generated client refuses to send an unauthenticated request, so
		// exercise the server's missing-credential path with a raw request.
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch,
			harness.APIBaseURL(t)+"/platform/users/me", strings.NewReader(`{"attributes":{"nickname":"Nobody"}}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")

		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		var answer struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		require.NoError(t, json.Unmarshal(body, &answer))
		assert.Equal(t, "auth.unauthorized", answer.Code)
		assert.Equal(t, "Missing or invalid session token.", answer.Message)
	})
}

// TestListUserTeams pins the roster endpoint and the line ADR 024 draws: the
// roster (`GET /users/{user_id}/teams`, N:N, paginated) and lifecycle ownership
// (`metadata.lifecycleOwnerTeamId`, at most one team) are different answers and
// need not agree.
func TestListUserTeams(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	teams := harness.EnsureTeamService(t)
	unique := helpers.RandString(8)
	owner, err := teams.Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	alpha, err := teams.Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: "a-roster-" + unique})
	require.NoError(t, err)
	beta, err := teams.Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: "b-roster-" + unique})
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
	users := harness.EnsureUserFixture(t)
	emailAttr, err := domain.NewCreateAttribute("email", "roster@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, users.Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               schemaURL,
		ID:                      "user_roster-01",
		LifecycleOwnerTeamID:    &owner.ID,
		InitialMembershipTeamID: &alpha.ID,
		Attributes:              domain.CreateAttributes{*emailAttr},
	}))
	require.NoError(t, harness.EnsureTeamMembershipFixture(t).Create(t.Context(), &domain.TeamMembership{
		ProjectID: project.ID,
		TeamID:    beta.ID,
		UserID:    "user_roster-01",
		Status:    domain.MembershipStatusPending,
	}))

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	listTeams := func(t *testing.T, params api.ListUserTeamsParams) *api.ListUserTeamsResponse {
		t.Helper()
		res, err := client.ListUserTeams(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.ListUserTeamsResponse{}, res, helpers.MustMarshal(t, res))
		return res.(*api.ListUserTeamsResponse)
	}
	rosterParams := api.ListUserTeamsParams{
		ProjectID: api.ProjectID(project.ID),
		UserID:    api.UserID("user_roster-01"),
	}

	// The whole roster, ordered by team name, each entry naming its team.
	roster := listTeams(t, rosterParams)
	require.Len(t, roster.Teams, 2)
	assert.False(t, roster.NextPageToken.IsSet(), "the whole roster fits in one page")

	assert.Equal(t, alpha.ID, roster.Teams[0].ID)
	assert.Equal(t, alpha.Name, roster.Teams[0].Name, "the team name travels with the entry")
	assert.Equal(t, api.UserTeamMembershipStatusActive, roster.Teams[0].MembershipStatus)
	assert.False(t, roster.Teams[0].CreatedAt.IsZero())

	assert.Equal(t, beta.ID, roster.Teams[1].ID)
	assert.Equal(t, beta.Name, roster.Teams[1].Name)
	assert.Equal(t, api.UserTeamMembershipStatusPending, roster.Teams[1].MembershipStatus,
		"a pending invite is on the roster and says so")

	// The window walks the roster one page at a time, in the same order.
	page := listTeams(t, api.ListUserTeamsParams{
		ProjectID: api.ProjectID(project.ID),
		UserID:    rosterParams.UserID,
		Limit:     api.NewOptLimit(1),
	})
	require.Len(t, page.Teams, 1)
	assert.Equal(t, alpha.ID, page.Teams[0].ID)
	pageToken, ok := page.NextPageToken.Get()
	require.True(t, ok, "a full page carries a cursor")

	page = listTeams(t, api.ListUserTeamsParams{
		ProjectID: api.ProjectID(project.ID),
		UserID:    rosterParams.UserID,
		Limit:     api.NewOptLimit(1),
		PageToken: api.NewOptPageToken(pageToken),
	})
	require.Len(t, page.Teams, 1)
	assert.Equal(t, beta.ID, page.Teams[0].ID)

	// The user endpoint answers the other question, and answers it differently.
	userResp, err := client.GetUser(t.Context(), api.GetUserParams{
		ProjectID: api.ProjectID(project.ID),
		UserID:    rosterParams.UserID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.User{}, userResp, helpers.MustMarshal(t, userResp))
	assert.Equal(t, api.NewOptNilString(owner.ID), userResp.(*api.User).Metadata.LifecycleOwnerTeamID,
		"the lifecycle owner is not one of the roster teams")

	// An unknown user is a 404, not an empty roster.
	missing, err := client.ListUserTeams(t.Context(), api.ListUserTeamsParams{
		ProjectID: api.ProjectID(project.ID),
		UserID:    api.UserID("user_does-not-exist"),
	})
	require.NoError(t, err)
	assert.IsType(t, &api.ListUserTeamsNotFound{}, missing, helpers.MustMarshal(t, missing))
}

func TestGetMyUser(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)

		// CREATE USER

		userService := harness.EnsureUserService(t)

		user, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testgetuser@example.com"),
		})
		require.NoError(t, err)
		userID := user.ID
		userEmail := user.StringAttribute("email")

		const password = "fake-password"
		err = userService.SetPassword(releaseContext(t), service.SetPasswordInput{
			ProjectID: project.ID,
			UserID:    userID,
			Password:  password,
		})
		require.NoError(t, err)

		// CREATE SESSION TOKEN

		session, err := helpers.CreateSessionUsingPassword(t,
			harness.EnsureAuthAttemptService(t),
			harness.EnsureSessionService(t),
			project.ID,
			userEmail,
			password,
		)
		require.NoError(t, err)

		keyService := harness.EnsureKeyService(t)
		tokenCrypter, err := keyService.GetProjectCrypter(t.Context(), project.ID, domain.EncryptionKeyPurposeToken)
		require.NoError(t, err)
		sessionToken, err := session.Token(tokenCrypter)
		require.NoError(t, err)

		// GET USER USING TOKEN

		client.SetSessionToken(sessionToken)
		resp, err := client.GetMyUser(t.Context(), api.GetMyUserParams{ProjectID: api.ProjectID(project.ID)})
		assert.NoError(t, err)

		assert.IsType(t, &api.User{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("missing session cookie", func(t *testing.T) {
		t.Parallel()

		// The generated client refuses to send an unauthenticated request, so
		// exercise the server's missing-credential path with a raw request.
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.APIBaseURL(t)+"/platform/users/me", nil)
		require.NoError(t, err)

		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		// Only the client-facing code and message are pinned: these tests run
		// with api.FullErrorInResponse on, which attaches the unwrapped cause
		// under `details` (never present in production responses).
		var answer struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		require.NoError(t, json.Unmarshal(body, &answer))
		assert.Equal(t, "auth.unauthorized", answer.Code)
		assert.Equal(t, "Missing or invalid session token.", answer.Message)
	})
}

// TestMyUser_HoldsTheSessionToTheNamedProject pins project-bound calls on the
// session's user: with project_id, a live session of another project on the
// same server is refused with 403 sess.project_mismatch by the user read, its
// patch, its schema and the lists of its projects and teams alike, and the
// refused patch changes nothing. Its own project is served as before.
func TestMyUser_HoldsTheSessionToTheNamedProject(t *testing.T) {
	t.Parallel()

	projects := harness.EnsureProjectService(t)
	project, err := projects.Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	// Nothing is read from it: it only has to be a project the session does not
	// belong to.
	otherProject, err := projects.Create(t.Context(), helpers.ProjectName(), nil, false)
	require.NoError(t, err)

	userService := harness.EnsureUserService(t)
	user, err := userService.CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  project.ID,
		SchemaURL:  test_data.UserSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testmyuserproject@example.com"),
	})
	require.NoError(t, err)
	const password = "fake-password"
	require.NoError(t, userService.SetPassword(releaseContext(t), service.SetPasswordInput{
		ProjectID: project.ID,
		UserID:    user.ID,
		Password:  password,
	}))
	session, err := helpers.CreateSessionUsingPassword(t,
		harness.EnsureAuthAttemptService(t),
		harness.EnsureSessionService(t),
		project.ID,
		user.StringAttribute("email"),
		password,
	)
	require.NoError(t, err)
	tokenCrypter, err := harness.EnsureKeyService(t).GetProjectCrypter(t.Context(), project.ID, domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)
	sessionToken, err := session.Token(tokenCrypter)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetSessionToken(sessionToken)

	own := api.ProjectID(project.ID)
	other := api.ProjectID(otherProject.ID)
	nickname := func(value string) *api.PatchMyUserRequest {
		patch := &api.PatchMyUserRequest{}
		require.NoError(t, patch.UnmarshalJSON([]byte(helpers.MustMarshal(t, map[string]any{
			"attributes": map[string]any{"nickname": value},
		}))))
		return patch
	}

	read, err := client.GetMyUser(t.Context(), api.GetMyUserParams{ProjectID: other})
	require.NoError(t, err)
	require.IsType(t, &api.GetMyUserForbidden{}, read, helpers.MustMarshal(t, read))
	assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(read.(*api.GetMyUserForbidden).Type))

	patched, err := client.UpdateMyUser(t.Context(), nickname("Intruder"), api.UpdateMyUserParams{ProjectID: other})
	require.NoError(t, err)
	require.IsType(t, &api.UpdateMyUserForbidden{}, patched, helpers.MustMarshal(t, patched))
	assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(patched.(*api.UpdateMyUserForbidden).Type))

	// The projects a person can act on are the platform's to answer: a session
	// of a customer project is refused there, whichever project it names.
	listed, err := client.ListMyProjects(t.Context(), api.ListMyProjectsParams{})
	require.NoError(t, err)
	require.IsType(t, &api.ListMyProjectsForbidden{}, listed, helpers.MustMarshal(t, listed))
	assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(listed.(*api.ListMyProjectsForbidden).Type))

	schema, err := client.GetMyUserSchema(t.Context(), api.GetMyUserSchemaParams{ProjectID: other})
	require.NoError(t, err)
	require.IsType(t, &api.GetMyUserSchemaForbidden{}, schema, helpers.MustMarshal(t, schema))
	assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(schema.(*api.GetMyUserSchemaForbidden).Type))

	teams, err := client.ListMyTeams(t.Context(), api.ListMyTeamsParams{ProjectID: other})
	require.NoError(t, err)
	require.IsType(t, &api.ListMyTeamsForbidden{}, teams, helpers.MustMarshal(t, teams))
	assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(teams.(*api.ListMyTeamsForbidden).Type))

	passkeys, err := client.ListMyPasskeys(t.Context(), api.ListMyPasskeysParams{ProjectID: other})
	require.NoError(t, err)
	require.IsType(t, &api.ListMyPasskeysForbidden{}, passkeys, helpers.MustMarshal(t, passkeys))
	assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(passkeys.(*api.ListMyPasskeysForbidden).Type))

	links, err := client.ListMyIdentityLinks(t.Context(), api.ListMyIdentityLinksParams{ProjectID: other})
	require.NoError(t, err)
	require.IsType(t, &api.ListMyIdentityLinksForbidden{}, links, helpers.MustMarshal(t, links))
	assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(links.(*api.ListMyIdentityLinksForbidden).Type))

	passwordState, err := client.GetMyPasswordState(t.Context(), api.GetMyPasswordStateParams{ProjectID: other})
	require.NoError(t, err)
	require.IsType(t, &api.GetMyPasswordStateForbidden{}, passwordState, helpers.MustMarshal(t, passwordState))
	assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(passwordState.(*api.GetMyPasswordStateForbidden).Type))

	read, err = client.GetMyUser(t.Context(), api.GetMyUserParams{ProjectID: own})
	require.NoError(t, err)
	require.IsType(t, &api.User{}, read, helpers.MustMarshal(t, read))
	assert.Equal(t, api.UserID(user.ID), read.(*api.User).ID)
	assert.NotContains(t, read.(*api.User).Attributes, "nickname", "the refused patch changed nothing")

	patched, err = client.UpdateMyUser(t.Context(), nickname("Myself"), api.UpdateMyUserParams{ProjectID: own})
	require.NoError(t, err)
	require.IsType(t, &api.User{}, patched, helpers.MustMarshal(t, patched))
	assert.Equal(t, "Myself", userProp(t, *patched.(*api.User), "nickname"))

	schema, err = client.GetMyUserSchema(t.Context(), api.GetMyUserSchemaParams{ProjectID: own})
	require.NoError(t, err)
	require.IsType(t, &api.SchemaHeaders{}, schema, helpers.MustMarshal(t, schema))
	assert.Equal(t, read.(*api.User).Schema, schema.(*api.SchemaHeaders).Response.ID)

	teams, err = client.ListMyTeams(t.Context(), api.ListMyTeamsParams{ProjectID: own})
	require.NoError(t, err)
	require.IsType(t, &api.ListUserTeamsResponseHeaders{}, teams, helpers.MustMarshal(t, teams))

	passkeys, err = client.ListMyPasskeys(t.Context(), api.ListMyPasskeysParams{ProjectID: own})
	require.NoError(t, err)
	require.IsType(t, &api.ListUserPasskeysResponseHeaders{}, passkeys, helpers.MustMarshal(t, passkeys))

	links, err = client.ListMyIdentityLinks(t.Context(), api.ListMyIdentityLinksParams{ProjectID: own})
	require.NoError(t, err)
	require.IsType(t, &api.ListUserIdentityLinksResponseHeaders{}, links, helpers.MustMarshal(t, links))

	// The session was made with a password, so its state carries when it was set.
	passwordState, err = client.GetMyPasswordState(t.Context(), api.GetMyPasswordStateParams{ProjectID: own})
	require.NoError(t, err)
	require.IsType(t, &api.UserPasswordStateHeaders{}, passwordState, helpers.MustMarshal(t, passwordState))
	assert.True(t, passwordState.(*api.UserPasswordStateHeaders).Response.SetAt.IsSet())
}

func TestChangeMyPassword(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	deployPrimary(t, project.ID)
	admin, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, admin, project)
	passwordSetPolicy(t, publishPolicy(t, admin, project.ID, api.PasswordSetConfig{
		MinLength:    api.NewOptInt(12),
		HistoryDepth: api.NewOptInt(2),
	}))
	deployPrimary(t, project.ID)

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	harness.SeedOwningTeam(t, project.ID, team.ID)

	userService := harness.EnsureUserService(t)
	user, err := userService.CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  project.ID,
		SchemaURL:  test_data.UserSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testchangemypassword@example.com"),
	})
	require.NoError(t, err)
	const first = "the-first-password"
	require.NoError(t, userService.SetPassword(releaseContext(t), service.SetPasswordInput{
		ProjectID: project.ID,
		UserID:    user.ID,
		Password:  first,
	}))
	signIn := func(password string) error {
		_, err := helpers.CreateSessionUsingPassword(t,
			harness.EnsureAuthAttemptService(t),
			harness.EnsureSessionService(t),
			project.ID,
			user.StringAttribute("email"),
			password,
		)
		return err
	}
	session, err := helpers.CreateSessionUsingPassword(t,
		harness.EnsureAuthAttemptService(t),
		harness.EnsureSessionService(t),
		project.ID,
		user.StringAttribute("email"),
		first,
	)
	require.NoError(t, err)
	tokenCrypter, err := harness.EnsureKeyService(t).GetProjectCrypter(t.Context(), project.ID, domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)
	sessionToken, err := session.Token(tokenCrypter)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetSessionToken(sessionToken)

	// realPassword is the password the user has, which the proof attempt checks.
	realPassword := first
	change := func(current, next string) api.UpdateMyPasswordRes {
		attemptID, err := helpers.ProvePasswordOnSession(t, harness.EnsureAuthAttemptService(t), project.ID, session.ID, realPassword)
		require.NoError(t, err)
		resp, err := client.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{
				CurrentPassword: api.NewOptString(current),
				AuthAttemptID:   api.NewOptAttemptID(api.AttemptID(attemptID)),
				NewPassword:     next,
			},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(project.ID)},
		)
		require.NoError(t, err)
		if _, ok := resp.(*api.UpdateMyPasswordNoContent); ok {
			realPassword = next
		}
		return resp
	}

	eventsOf := func(t *testing.T, eventType string) []api.Event {
		t.Helper()
		params := api.ListEventsParams{
			ProjectID: api.ProjectID(project.ID),
			EventType: []string{eventType},
			UserID:    api.NewOptString(user.ID),
			Limit:     api.NewOptLimit(5),
		}
		var all []api.Event
		for pages := 0; pages < 10; pages++ {
			events, err := admin.ListEvents(t.Context(), params)
			require.NoError(t, err)
			page, ok := events.(*api.ListEventsResponse)
			require.True(t, ok, helpers.MustMarshal(t, events))
			all = append(all, page.Events...)
			token, more := page.NextPageToken.Get()
			if !more {
				break
			}
			params.PageToken = api.NewOptPageToken(token)
		}
		return all
	}

	t.Run("a wrong current password changes nothing", func(t *testing.T) {
		before := len(eventsOf(t, "auth.factor.password.set"))
		resp := change("not-the-password", "the-second-password")
		require.IsType(t, &api.UpdateMyPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, domain.ErrUserPasswordInvalid().Code, string(api.ErrorCode(resp.(*api.UpdateMyPasswordBadRequest).Type)))
		assert.NoError(t, signIn(first))
		assert.Equal(t, before, len(eventsOf(t, "auth.factor.password.set")), "no password.set event")
	})

	t.Run("a wrong current password is recorded", func(t *testing.T) {
		before := len(eventsOf(t, "auth.factor.password.failed"))
		resp := change("not-the-password", "the-second-password")
		require.IsType(t, &api.UpdateMyPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, before+1, len(eventsOf(t, "auth.factor.password.failed")), "one password.failed event")
	})

	t.Run("the recorded wrong password names the session and never the password", func(t *testing.T) {
		resp := change("not-the-password", "the-second-password")
		require.IsType(t, &api.UpdateMyPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
		var recorded *api.AuthFactorPasswordFailedEvent
		for _, event := range eventsOf(t, "auth.factor.password.failed") {
			if failed, ok := event.GetAuthFactorPasswordFailedEvent(); ok && failed.SessionID.Value == session.ID {
				recorded = &failed
				break
			}
		}
		require.NotNil(t, recorded, "a password.failed event names the session")
		assert.Equal(t, user.ID, recorded.UserID.Value)
		assert.NotContains(t, helpers.MustMarshal(t, recorded), "not-the-password")
	})

	t.Run("a new password the policy refuses changes nothing", func(t *testing.T) {
		resp := change(first, "short")
		require.IsType(t, &api.UpdateMyPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, domain.ErrUserPasswordPolicyViolation(nil).Code, string(api.ErrorCode(resp.(*api.UpdateMyPasswordBadRequest).Type)))
		assert.NoError(t, signIn(first))
	})

	t.Run("the current password is replaced", func(t *testing.T) {
		const second = "the-second-password"
		before := len(eventsOf(t, "auth.factor.password.set"))
		resp := change(first, second)
		assert.IsType(t, &api.UpdateMyPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))
		assert.Error(t, signIn(first))
		assert.NoError(t, signIn(second))
		assert.Equal(t, before+1, len(eventsOf(t, "auth.factor.password.set")), "one password.set event")
	})

	t.Run("a request without the CSRF header is refused", func(t *testing.T) {
		noCSRF, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		noCSRF.SetSessionToken(sessionToken)
		noCSRF.SetOmitCSRF(true)
		resp, err := noCSRF.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{CurrentPassword: api.NewOptString("the-second-password"), NewPassword: "the-fourth-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(project.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(resp.(*api.UpdateMyPasswordForbidden).Type))
		assert.NoError(t, signIn("the-second-password"))
	})

	t.Run("a change without an attempt is refused and changes nothing", func(t *testing.T) {
		resp, err := client.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{CurrentPassword: api.NewOptString(realPassword), NewPassword: "the-third-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(project.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code, string(api.ErrorCode(resp.(*api.UpdateMyPasswordConflict).Type)))
		assert.NoError(t, signIn(realPassword))
	})

	t.Run("a user with no password sets a first one without current_password", func(t *testing.T) {
		passwordless, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testchangemypassword.none@example.com"),
		})
		require.NoError(t, err)
		other, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		other.SetSessionToken(sessionCookieIn(t, project, passwordless.ID).Value)
		resp, err := other.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{NewPassword: "the-first-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(project.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("a first password for a user with a passkey is refused without an attempt", func(t *testing.T) {
		withPasskey, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testchangemypassword.passkey@example.com"),
		})
		require.NoError(t, err)
		harness.RegisterPasskey(t, project.ID, withPasskey.ID, "laptop")
		other, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		other.SetSessionToken(sessionCookieIn(t, project, withPasskey.ID).Value)
		resp, err := other.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{NewPassword: "the-first-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(project.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code, string(api.ErrorCode(resp.(*api.UpdateMyPasswordConflict).Type)))
	})

	t.Run("a user with a password and several passkeys is asked for proof, not failed", func(t *testing.T) {
		several, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testchangemypassword.several@example.com"),
		})
		require.NoError(t, err)
		require.NoError(t, userService.SetPassword(releaseContext(t), service.SetPasswordInput{
			ProjectID: project.ID,
			UserID:    several.ID,
			Password:  first,
		}))
		harness.RegisterPasskey(t, project.ID, several.ID, "laptop")
		harness.RegisterPasskey(t, project.ID, several.ID, "phone")
		other, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		other.SetSessionToken(sessionCookieIn(t, project, several.ID).Value)
		resp, err := other.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{CurrentPassword: api.NewOptString(first), NewPassword: "the-second-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(project.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code, string(api.ErrorCode(resp.(*api.UpdateMyPasswordConflict).Type)))
	})

	t.Run("a user with a password must give it", func(t *testing.T) {
		resp, err := client.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{NewPassword: "the-third-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(project.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, domain.ErrUserPasswordInvalid().Code, string(api.ErrorCode(resp.(*api.UpdateMyPasswordBadRequest).Type)))
		assert.NoError(t, signIn("the-second-password"))
	})

	t.Run("the state says password sign-in is on", func(t *testing.T) {
		state, err := client.GetMyPasswordState(t.Context(), api.GetMyPasswordStateParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.UserPasswordStateHeaders{}, state, helpers.MustMarshal(t, state))
		assert.True(t, state.(*api.UserPasswordStateHeaders).Response.Enabled)
	})

	t.Run("a password used before is refused by the history", func(t *testing.T) {
		resp := change("the-second-password", first)
		require.IsType(t, &api.UpdateMyPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
		body := resp.(*api.UpdateMyPasswordBadRequest)
		assert.Equal(t, domain.ErrUserPasswordPolicyViolation(nil).Code, string(body.Type))
		assert.Contains(t, string(body.UserPasswordPolicyViolation.Details.Value["details"]), "history_depth")
	})

	t.Run("password sign-in turned off in the release is refused", func(t *testing.T) {
		off, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		createdUnder := deployWithout(t, off, "password")
		offUser, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  off.ID,
			SchemaURL:  createdUnder,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testchangemypassword.off@example.com"),
		})
		require.NoError(t, err)
		offClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		offClient.SetSessionToken(sessionCookieIn(t, off, offUser.ID).Value)
		resp, err := offClient.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{NewPassword: "the-first-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(off.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("user.password_disabled"), api.ErrorCode(resp.(*api.UpdateMyPasswordForbidden).Type))
	})

	t.Run("a project with no deployment is refused", func(t *testing.T) {
		undeployed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		undeployedUser, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  undeployed.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testchangemypassword.undeployed@example.com"),
		})
		require.NoError(t, err)
		undeployedClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		undeployedClient.SetSessionToken(sessionCookieIn(t, undeployed, undeployedUser.ID).Value)
		resp, err := undeployedClient.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{NewPassword: "the-first-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(undeployed.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrReleaseNoDefault().Code), api.ErrorCode(resp.(*api.UpdateMyPasswordConflict).Type))
	})

	t.Run("a session of another project is refused", func(t *testing.T) {
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false)
		require.NoError(t, err)
		resp, err := client.UpdateMyPassword(t.Context(),
			&api.UpdateMyPasswordRequest{CurrentPassword: api.NewOptString("the-second-password"), NewPassword: "the-third-password"},
			api.UpdateMyPasswordParams{ProjectID: api.ProjectID(other.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasswordForbidden{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("the change ends the other sessions and keeps the caller's", func(t *testing.T) {
		const third = "the-third-password"
		otherSession, err := helpers.CreateSessionUsingPassword(t,
			harness.EnsureAuthAttemptService(t),
			harness.EnsureSessionService(t),
			project.ID,
			user.StringAttribute("email"),
			"the-second-password",
		)
		require.NoError(t, err)
		otherToken, err := otherSession.Token(tokenCrypter)
		require.NoError(t, err)
		otherClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		otherClient.SetSessionToken(otherToken)

		resp := change("the-second-password", third)
		require.IsType(t, &api.UpdateMyPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.APIBaseURL(t)+"/projects/"+project.ID+"/users/me", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "__Host-zitadel_session", Value: otherToken})
		endedResp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer endedResp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, endedResp.StatusCode)
		kept, err := client.GetMyUser(t.Context(), api.GetMyUserParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		assert.IsType(t, &api.User{}, kept, helpers.MustMarshal(t, kept))
	})
}

func TestChangeMyPasswordWhenPasswordSignInIsDisabled(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	const passwordlessSchemaURL = helpers.BuiltinSchemaBaseURL + "/passwordless-human-user.json"
	var doc map[string]any
	require.NoError(t, json.Unmarshal(apischemas.DefaultHumanUserSchema(helpers.BuiltinSchemaBaseURL), &doc))
	authMethods, ok := doc["x-auth-methods"].(map[string]any)
	require.True(t, ok, "the default human-user schema has no x-auth-methods object")
	authMethods["password"] = map[string]any{"enabled": false}
	doc["$id"] = passwordlessSchemaURL
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	schemaID := harness.CreateUserSchema(t, project, string(raw))
	objectType, err := domain.SchemaDocumentObjectType(raw)
	require.NoError(t, err)

	user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  project.ID,
		SchemaURL:  passwordlessSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testdisabledpassword@example.com"),
	})
	require.NoError(t, err)
	self, err := domain.SelfFromSession(&domain.Token{ProjectID: project.ID, UserID: user.ID}, time.Now())
	require.NoError(t, err)

	// The release that serves the request pins the schema with password sign-in
	// off. The project is not deployed: a deployment would also validate the seeded
	// default-login flow, which offers a password step that this schema refuses.
	release := &domain.Release{Pointers: []domain.ReleasePointer{{
		Kind:       domain.ReleasePointerKindSchema,
		Handle:     objectType,
		RevisionID: schemaID,
	}}}
	ctx := service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{Release: release})
	userService := harness.EnsureUserService(t)

	enabled, err := userService.PasswordSignInEnabled(ctx, service.GetPasswordInput{ProjectID: project.ID, UserID: user.ID})
	require.NoError(t, err)
	assert.False(t, enabled)

	err = userService.ChangeMyPassword(ctx, service.ChangeMyPasswordInput{Self: self, NewPassword: "the-first-password"})
	var refused domain.Error
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, domain.ErrUserPasswordDisabled().Code, refused.Code)
}

func TestListPasskeys(t *testing.T) {
	t.Parallel()

	dependencies := func(t *testing.T) (project *domain.Project, user *domain.User, client *helpers.ApiClient) {
		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)

		user, err = harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "testgetuser@example.com"),
		})
		require.NoError(t, err)

		client, err = helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, client, project)

		return project, user, client
	}

	t.Run("ok", func(t *testing.T) {
		t.Run("lists registered passkeys", func(t *testing.T) {
			t.Parallel()

			project, user, client := dependencies(t)

			userID := user.ID
			harness.RegisterPasskey(t, project.ID, userID, "first passkey")
			harness.RegisterPasskey(t, project.ID, userID, "second passkey")

			params := api.ListUserPasskeysParams{
				ProjectID: api.ProjectID(project.ID),
				UserID:    api.UserID(userID),
			}

			resp, err := client.ListUserPasskeys(t.Context(), params)
			require.NoError(t, err)

			if assert.IsType(t, &api.ListUserPasskeysResponse{}, resp, helpers.MustMarshal(t, resp)) {
				passkeys := resp.(*api.ListUserPasskeysResponse)
				require.Len(t, passkeys.Passkeys, 2)

				names := []string{passkeys.Passkeys[0].Name, passkeys.Passkeys[1].Name}
				assert.ElementsMatch(t, []string{"first passkey", "second passkey"}, names)

				for _, pk := range passkeys.Passkeys {
					assert.NotEmpty(t, pk.ID)
					assert.False(t, pk.CreatedAt.IsZero())
				}
			}
		})

		t.Run("empty passkeys", func(t *testing.T) {
			t.Parallel()

			project, user, client := dependencies(t)

			params := api.ListUserPasskeysParams{
				ProjectID: api.ProjectID(project.ID),
				UserID:    api.UserID(user.ID),
			}

			resp, err := client.ListUserPasskeys(t.Context(), params)
			require.NoError(t, err)

			if assert.IsType(t, &api.ListUserPasskeysResponse{}, resp, helpers.MustMarshal(t, resp)) {
				passkeys := resp.(*api.ListUserPasskeysResponse)
				require.Len(t, passkeys.Passkeys, 0)
			}
		})
	})

	t.Run("a malformed page token is the caller's error", func(t *testing.T) {
		t.Parallel()

		project, user, client := dependencies(t)
		resp, err := client.ListUserPasskeys(t.Context(), api.ListUserPasskeysParams{
			ProjectID: api.ProjectID(project.ID),
			UserID:    api.UserID(user.ID),
			PageToken: api.NewOptPageToken("not-a-token"),
		})
		require.NoError(t, err)
		require.IsType(t, &api.BadRequestResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("req.invalid"), api.ErrorCode(resp.(*api.BadRequestResponse).Type))
	})

	t.Run("unknown user returns 404", func(t *testing.T) {
		t.Parallel()

		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)

		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, client, project)

		resp, err := client.ListUserPasskeys(t.Context(), api.ListUserPasskeysParams{
			ProjectID: api.ProjectID(project.ID),
			UserID:    "user_does_not_exist",
		})
		require.NoError(t, err)
		assert.IsType(t, &api.ListUserPasskeysNotFound{}, resp, helpers.MustMarshal(t, resp))
	})
}

// TestOwnPasswordStateFollowsThePrimaryDeployment: a person's own password state
// and password change are judged by the project's primary deployment, whatever
// Origin the request sent. The primary deployment turns password sign-in off and
// a preview deployment keeps it on, so a preview or cross-origin request still
// reads it off. A change is refused by the primary deployment's password sign-in
// setting, and a project with no primary deployment refuses it outright.
func TestOwnPasswordStateFollowsThePrimaryDeployment(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	createdUnder := deployWithout(t, project, "password")
	deployRevisionToPreview(t, project, createdUnder, previewOriginForTests)
	const unservedOriginForTests = "https://unserved.acme.test"
	_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: unservedOriginForTests, Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  project.ID,
		SchemaURL:  createdUnder,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "own.password.state@example.com"),
	})
	require.NoError(t, err)
	cookie := sessionCookieIn(t, project, user.ID)

	server := serverBehindProxy(t)
	readState := func(t *testing.T, projectID string, cookie *http.Cookie, forwardedOrigin string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+client.PathPrefix+"/projects/"+projectID+"/users/me/password", nil)
		require.NoError(t, err)
		req.AddCookie(cookie)
		if forwardedOrigin != "" {
			u, err := url.Parse(forwardedOrigin)
			require.NoError(t, err)
			req.Header.Set("X-Forwarded-Proto", u.Scheme)
			req.Header.Set("X-Forwarded-Host", u.Host)
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(body)
	}

	t.Run("a proxied request from a preview is read from the primary deployment", func(t *testing.T) {
		t.Parallel()
		status, body := readState(t, project.ID, cookie, previewOriginForTests)
		require.Equal(t, http.StatusOK, status, body)
		assert.False(t, helpers.MustUnmarshal[api.UserPasswordState](t, []byte(body)).Enabled)
	})

	t.Run("a cross-origin request from a preview is read from the primary deployment", func(t *testing.T) {
		t.Parallel()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+client.PathPrefix+"/projects/"+project.ID+"/users/me/password", nil)
		require.NoError(t, err)
		req.AddCookie(cookie)
		req.Header.Set("Origin", previewOriginForTests)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		assert.False(t, helpers.MustUnmarshal[api.UserPasswordState](t, body).Enabled)
	})

	t.Run("a direct request is read from the newest primary deployment", func(t *testing.T) {
		t.Parallel()
		status, body := readState(t, project.ID, cookie, "")
		require.Equal(t, http.StatusOK, status, body)
		assert.False(t, helpers.MustUnmarshal[api.UserPasswordState](t, []byte(body)).Enabled)
	})

	t.Run("a request from an admitted origin nothing is deployed to is read from the primary deployment", func(t *testing.T) {
		t.Parallel()
		status, body := readState(t, project.ID, cookie, unservedOriginForTests)
		require.Equal(t, http.StatusOK, status, body)
		assert.False(t, helpers.MustUnmarshal[api.UserPasswordState](t, []byte(body)).Enabled)
	})

	t.Run("a project with no deployment reads password sign-in as on", func(t *testing.T) {
		t.Parallel()
		undeployed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		userID, _ := harness.CreateUserOwnedByTeam(t, undeployed.ID)
		status, body := readState(t, undeployed.ID, sessionCookieIn(t, undeployed, userID), "")
		require.Equal(t, http.StatusOK, status, body)
		assert.True(t, helpers.MustUnmarshal[api.UserPasswordState](t, []byte(body)).Enabled)
	})

	changeOwnPassword := func(t *testing.T, projectID string, cookie *http.Cookie, forwardedOrigin string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, server.URL+client.PathPrefix+"/projects/"+projectID+"/users/me/password", strings.NewReader(`{"new_password":"the-first-password"}`))
		require.NoError(t, err)
		req.AddCookie(cookie)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(internalapi.CSRFHeader, internalapi.CSRFToken(cookie.Value))
		if forwardedOrigin != "" {
			u, err := url.Parse(forwardedOrigin)
			require.NoError(t, err)
			req.Header.Set("X-Forwarded-Proto", u.Scheme)
			req.Header.Set("X-Forwarded-Host", u.Host)
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(body)
	}

	t.Run("a proxied change from a preview is judged by the primary deployment", func(t *testing.T) {
		t.Parallel()
		userID, _ := harness.CreateUserOwnedByTeam(t, project.ID)
		status, body := changeOwnPassword(t, project.ID, sessionCookieIn(t, project, userID), previewOriginForTests)
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasswordDisabled().Code), helpers.MustUnmarshal[api.ErrorDetails](t, []byte(body)).Code)
	})

	t.Run("a change in a project with no primary deployment is refused", func(t *testing.T) {
		t.Parallel()
		undeployed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		userID, _ := harness.CreateUserOwnedByTeam(t, undeployed.ID)
		status, body := changeOwnPassword(t, undeployed.ID, sessionCookieIn(t, undeployed, userID), "")
		require.Equal(t, http.StatusConflict, status, body)
		assert.Equal(t, api.ErrorCode(domain.ErrReleaseNoDefault().Code), helpers.MustUnmarshal[api.ErrorDetails](t, []byte(body)).Code)
	})
}

// TestSelfAccessReads: a person reads their own schema, roster, sign-in methods
// and password state with only their session, and anything short of a
// user-bound session gets the 401 the contract declares.
func TestSelfAccessReads(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	userID, teamID := harness.CreateUserOwnedByTeam(t, project.ID)
	cookie := sessionCookieIn(t, project, userID)

	t.Run("own schema, without a grant", func(t *testing.T) {
		t.Parallel()
		status, body := cookieRequest(t, cookie, http.MethodGet, "/projects/"+project.ID+"/users/me", "", nil)
		require.Equal(t, http.StatusOK, status, body)
		me := helpers.MustUnmarshal[api.User](t, []byte(body))

		status, body = cookieRequest(t, cookie, http.MethodGet, "/projects/"+project.ID+"/users/me/schema", "", nil)
		require.Equal(t, http.StatusOK, status, body)
		assert.Equal(t, me.Schema, helpers.MustUnmarshal[api.Schema](t, []byte(body)).ID)
	})

	t.Run("own teams, without a grant", func(t *testing.T) {
		t.Parallel()
		status, body := cookieRequest(t, cookie, http.MethodGet, "/projects/"+project.ID+"/users/me/teams", "", nil)
		require.Equal(t, http.StatusOK, status, body)
		teams := helpers.MustUnmarshal[api.ListUserTeamsResponse](t, []byte(body)).Teams
		require.Len(t, teams, 1)
		assert.Equal(t, teamID, string(teams[0].ID))
	})

	t.Run("own passkeys, without a grant", func(t *testing.T) {
		t.Parallel()
		harness.RegisterPasskey(t, project.ID, userID, "laptop")
		status, body := cookieRequest(t, cookie, http.MethodGet, "/projects/"+project.ID+"/users/me/passkeys", "", nil)
		require.Equal(t, http.StatusOK, status, body)
		passkeys := helpers.MustUnmarshal[api.ListUserPasskeysResponse](t, []byte(body)).Passkeys
		require.Len(t, passkeys, 1)
		assert.Equal(t, "laptop", passkeys[0].Name)
	})

	t.Run("own password state, without a grant", func(t *testing.T) {
		t.Parallel()
		// The user signs in with a cookie, not a password, so they have none.
		status, body := cookieRequest(t, cookie, http.MethodGet, "/projects/"+project.ID+"/users/me/password", "", nil)
		require.Equal(t, http.StatusOK, status, body)
		assert.False(t, helpers.MustUnmarshal[api.UserPasswordState](t, []byte(body)).SetAt.IsSet())
	})

	t.Run("own identity links, without a grant", func(t *testing.T) {
		t.Parallel()
		status, body := cookieRequest(t, cookie, http.MethodGet, "/projects/"+project.ID+"/users/me/identity_links", "", nil)
		require.Equal(t, http.StatusOK, status, body)
		assert.Empty(t, helpers.MustUnmarshal[api.ListUserIdentityLinksResponse](t, []byte(body)).IdentityLinks)
	})

	session := harness.CreateSession(t, project.ID, time.Hour)
	crypter, err := harness.EnsureKeyService(t).GetProjectCrypter(t.Context(), project.ID, domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)
	anonymous, err := session.Token(crypter)
	require.NoError(t, err)

	for _, path := range []string{"/users/me", "/users/me/schema", "/users/me/teams", "/users/me/passkeys", "/users/me/identity_links", "/users/me/password"} {
		for name, cookie := range map[string]*http.Cookie{
			"anonymous session": {Name: "__Host-zitadel_session", Value: anonymous},
			"no cookie":         nil,
		} {
			t.Run(path+" "+name, func(t *testing.T) {
				t.Parallel()
				status, body := cookieRequest(t, cookie, http.MethodGet, "/projects/"+project.ID+path, "", nil)
				assert.Equal(t, http.StatusUnauthorized, status, body)
				details := helpers.MustUnmarshal[api.ErrorDetails](t, []byte(body))
				assert.Equal(t, api.ErrorCode("auth.unauthorized"), details.Code)
				assert.Equal(t, "Missing or invalid session token.", details.Message)
			})
		}
	}
}

func TestListUserIdentityLinks(t *testing.T) {
	t.Parallel()

	dependencies := func(t *testing.T) (fixture idpFixture, user *domain.User) {
		fixture = newIdpFixture(t)
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  fixture.project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "linked@example.com"),
		})
		require.NoError(t, err)
		return fixture, user
	}

	link := func(t *testing.T, projectID, connectionID, subject, userID string) *domain.IDPIdentityLink {
		t.Helper()
		link := &domain.IDPIdentityLink{ProjectID: projectID, ConnectionID: connectionID, Subject: subject, UserID: userID}
		require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateIDPIdentityLink(t.Context(), link))
		return link
	}

	t.Run("lists the linked accounts oldest first, without the subject", func(t *testing.T) {
		t.Parallel()

		fixture, user := dependencies(t)
		google := fixture.create(t, helpers.OIDCConnection("google"))
		github := fixture.create(t, helpers.OIDCConnection("github"))
		first := link(t, fixture.project.ID, google.ID, "google-subject", user.ID)
		second := link(t, fixture.project.ID, github.ID, "github-subject", user.ID)

		resp, err := fixture.client.ListUserIdentityLinks(t.Context(), api.ListUserIdentityLinksParams{ProjectID: api.ProjectID(fixture.project.ID), UserID: api.UserID(user.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserIdentityLinksResponse{}, resp, helpers.MustMarshal(t, resp))
		links := resp.(*api.ListUserIdentityLinksResponse).IdentityLinks
		require.Len(t, links, 2)
		assert.Equal(t, first.ID, links[0].ID)
		assert.Equal(t, google.ID, links[0].ConnectionID)
		assert.Equal(t, second.ID, links[1].ID)
		assert.Equal(t, github.ID, links[1].ConnectionID)
		assert.False(t, links[0].CreatedAt.IsZero())
		assert.NotContains(t, helpers.MustMarshal(t, resp), "google-subject")
	})

	t.Run("pages", func(t *testing.T) {
		t.Parallel()

		fixture, user := dependencies(t)
		google := fixture.create(t, helpers.OIDCConnection("google"))
		github := fixture.create(t, helpers.OIDCConnection("github"))
		link(t, fixture.project.ID, google.ID, "google-subject", user.ID)
		link(t, fixture.project.ID, github.ID, "github-subject", user.ID)

		resp, err := fixture.client.ListUserIdentityLinks(t.Context(), api.ListUserIdentityLinksParams{
			ProjectID: api.ProjectID(fixture.project.ID),
			UserID:    api.UserID(user.ID),
			Limit:     api.NewOptLimit(1),
		})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserIdentityLinksResponse{}, resp, helpers.MustMarshal(t, resp))
		page := resp.(*api.ListUserIdentityLinksResponse)
		require.Len(t, page.IdentityLinks, 1)
		require.True(t, page.NextPageToken.IsSet())

		resp, err = fixture.client.ListUserIdentityLinks(t.Context(), api.ListUserIdentityLinksParams{
			ProjectID: api.ProjectID(fixture.project.ID),
			UserID:    api.UserID(user.ID),
			Limit:     api.NewOptLimit(1),
			PageToken: api.NewOptPageToken(page.NextPageToken.Value),
		})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserIdentityLinksResponse{}, resp, helpers.MustMarshal(t, resp))
		next := resp.(*api.ListUserIdentityLinksResponse)
		require.Len(t, next.IdentityLinks, 1)
		assert.NotEqual(t, page.IdentityLinks[0].ID, next.IdentityLinks[0].ID)
		assert.False(t, next.NextPageToken.IsSet())
	})

	t.Run("no links", func(t *testing.T) {
		t.Parallel()

		fixture, user := dependencies(t)
		resp, err := fixture.client.ListUserIdentityLinks(t.Context(), api.ListUserIdentityLinksParams{ProjectID: api.ProjectID(fixture.project.ID), UserID: api.UserID(user.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserIdentityLinksResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Empty(t, resp.(*api.ListUserIdentityLinksResponse).IdentityLinks)
	})

	t.Run("unknown user returns 404", func(t *testing.T) {
		t.Parallel()

		fixture := newIdpFixture(t)
		resp, err := fixture.client.ListUserIdentityLinks(t.Context(), api.ListUserIdentityLinksParams{ProjectID: api.ProjectID(fixture.project.ID), UserID: "user_does_not_exist"})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserIdentityLinksNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("user.not_found"), api.ErrorCode(resp.(*api.ListUserIdentityLinksNotFound).Type))
	})

	t.Run("a malformed page token is the caller's error", func(t *testing.T) {
		t.Parallel()

		fixture, user := dependencies(t)
		resp, err := fixture.client.ListUserIdentityLinks(t.Context(), api.ListUserIdentityLinksParams{
			ProjectID: api.ProjectID(fixture.project.ID),
			UserID:    api.UserID(user.ID),
			PageToken: api.NewOptPageToken("not-a-token"),
		})
		require.NoError(t, err)
		require.IsType(t, &api.BadRequestResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("req.invalid"), api.ErrorCode(resp.(*api.BadRequestResponse).Type))
	})
}
