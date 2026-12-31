//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

func TestCreateFlowDefinitionUnauthenticated(t *testing.T) {
	t.Parallel()

	userSchemaURI := "https://some-tenant.com/schemas/unknown-user-schema.yaml"

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)

	resp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: api.FlowDefinition{
			Name:       "login-flow",
			UserSchema: userSchemaURI,
			Purposes:   map[string]string{"login": "step_1"},
			Audience: api.OptFlowAudience{
				Value: api.FlowAudience{
					TeamIds: []string{"team-1", "team-2"},
					AppIds:  []string{"app-1", "app-2"},
				},
			},
			Steps: validSteps(),
		},
	}, api.PublishFlowDefinitionParams{ProjectID: "proj_1234"})
	assertFlowDefinitionResponse(t, &api.ErrorDetailsStatusCode{
		StatusCode: http.StatusUnauthorized,
		Response: api.ErrorDetails{
			Code:    "auth.unauthorized",
			Message: "The request lacks valid authentication credentials.",
		},
	}, resp)
}

func TestCreateFlowDefinition(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.CreateUserSchema(t, project, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)

	userSchemaURI := "https://raw.githubusercontent.com/zitadel/nextgen/refs/heads/main/api/openapi/endpoints/schemas/examples/user-schema-example.yaml"
	// The objectType that schema declares, which a definition stores.
	const userSchemaObjectType = "example-user"

	unknownUserSchemaURI := "https://some-tenant.com/schemas/unknown-user-schema.yaml"

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	existingResp, err := client.PublishFlowDefinition(
		t.Context(),
		newCreateFlowDefinitionRequest(newFlowDefinitionFixture("existing-flow", userSchemaURI)),
		api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)},
	)
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, existingResp, helpers.MustMarshal(t, existingResp))
	existing := existingResp.(*api.FlowDefinitionResponse)

	tests := []struct {
		name     string
		req      *api.CreateFlowDefinitionRequest
		wantResp api.PublishFlowDefinitionRes
	}{
		{
			name: "flow definition created successfully",
			req:  newCreateFlowDefinitionRequest(newFlowDefinitionFixture("login-flow", userSchemaURI)),
			wantResp: &api.FlowDefinitionResponse{
				ProjectID: project.ID,
				FlowDefinition: api.FlowDefinition{
					Name:       "login-flow",
					UserSchema: userSchemaObjectType,
					Purposes:   map[string]string{"login": "step_1"},
					Audience: api.OptFlowAudience{
						Value: api.FlowAudience{
							TeamIds: []string{"team-1", "team-2"},
							AppIds:  []string{"app-1", "app-2"},
						},
						Set: true,
					},
					Steps: validSteps(),
				},
			},
		},
		{
			name: "user schema named by objectType",
			req:  newCreateFlowDefinitionRequest(newFlowDefinitionFixture("handle-flow", userSchemaObjectType)),
			wantResp: &api.FlowDefinitionResponse{
				ProjectID:      project.ID,
				FlowDefinition: newFlowDefinitionFixture("handle-flow", userSchemaObjectType),
			},
		},
		{
			name: "unknown user schema objectType",
			req:  newCreateFlowDefinitionRequest(newFlowDefinitionFixture("login-flow-3", "unknown-user")),
			wantResp: &api.PublishFlowDefinitionBadRequest{Type: api.FlowdefInvalidPublishFlowDefinitionBadRequest, FlowdefInvalid: api.FlowdefInvalid{
				Code:    "flowdef.invalid",
				Message: "flow definition: invalid",
				Details: api.OptFlowdefInvalidDetails{
					Value: api.FlowdefInvalidDetails{
						"details": jx.Raw(`"user schema \"unknown-user\" not found"`),
					},
					Set: true,
				},
			}},
		},
		{
			name: "unknown user schema",
			req:  newCreateFlowDefinitionRequest(newFlowDefinitionFixture("login-flow-2", unknownUserSchemaURI)),
			wantResp: &api.PublishFlowDefinitionBadRequest{Type: api.FlowdefInvalidPublishFlowDefinitionBadRequest, FlowdefInvalid: api.FlowdefInvalid{
				Code:    "flowdef.invalid",
				Message: "flow definition: invalid",
				Details: api.OptFlowdefInvalidDetails{
					Value: api.FlowdefInvalidDetails{
						"details": jx.Raw(`"user schema \"https://some-tenant.com/schemas/unknown-user-schema.yaml\" not found"`),
					},
					Set: true,
				},
			}},
		},
		{
			name: "a step offering team connections keeps its switch",
			req:  newCreateFlowDefinitionRequest(teamConnectionFlowFixture("team-flow", userSchemaURI)),
			wantResp: &api.FlowDefinitionResponse{
				ProjectID:      project.ID,
				FlowDefinition: teamConnectionFlowFixture("team-flow", userSchemaObjectType),
			},
		},
		{
			name: "same name publishes a new revision",
			req:  newCreateFlowDefinitionRequest(newFlowDefinitionFixture("existing-flow", userSchemaURI)),
			wantResp: &api.FlowDefinitionResponse{
				ProjectID:      project.ID,
				FlowDefinition: newFlowDefinitionFixture("existing-flow", userSchemaObjectType),
			},
		},
		{
			name: "invalid flow definition - entry step unknown",
			req: &api.CreateFlowDefinitionRequest{
				FlowDefinition: api.FlowDefinition{
					Name:       "invalid-flow",
					UserSchema: userSchemaURI,
					Purposes:   map[string]string{"login": "collect_identifier"},
					Audience: api.OptFlowAudience{
						Value: api.FlowAudience{
							TeamIds: []string{"team-1", "team-2"},
							AppIds:  []string{"app-1", "app-2"},
						},
						Set: true,
					},
					Steps: []api.FlowDefinitionStep{
						{
							Name:   "step_1",
							Fields: []string{"email"},
							Transitions: api.NewOptFlowDefinitionStepTransitions(map[string]api.FlowDefinitionStepTransitionsItem{
								"submit": {
									Target: api.NewOptString("step_2"),
								},
							}),
							Actions: []api.StepAction{
								{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
							},
						},
						{
							Name:     "step_2",
							Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteRedirect),
						},
					},
				},
			},
			wantResp: &api.PublishFlowDefinitionBadRequest{Type: api.FlowdefInvalidPublishFlowDefinitionBadRequest, FlowdefInvalid: api.FlowdefInvalid{
				Code:    "flowdef.invalid",
				Message: "flow definition: invalid",
				Details: api.OptFlowdefInvalidDetails{
					Value: api.FlowdefInvalidDetails{
						"details": jx.Raw(`"purpose \"login\" targets unknown entry-point step \"collect_identifier\""`),
					},
					Set: true,
				},
			}},
		},
		{
			name: "invalid flow definition - user fields not defined in user schema",
			req: &api.CreateFlowDefinitionRequest{
				FlowDefinition: api.FlowDefinition{
					Name:       "invalid-flow",
					UserSchema: userSchemaURI,
					Purposes:   map[string]string{"login": "step_1"},
					Audience: api.OptFlowAudience{
						Value: api.FlowAudience{
							TeamIds: []string{"team-1", "team-2"},
							AppIds:  []string{"app-1", "app-2"},
						},
						Set: true,
					},
					Steps: []api.FlowDefinitionStep{
						{
							Name:   "step_1",
							Fields: []string{"email", "username"},
							Transitions: api.NewOptFlowDefinitionStepTransitions(map[string]api.FlowDefinitionStepTransitionsItem{
								"submit": {
									Target: api.NewOptString("step_2"),
								},
							}),
							Actions: []api.StepAction{
								{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
							},
						},
						{
							Name:     "step_2",
							Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteRedirect),
						},
					},
				},
			},
			wantResp: &api.PublishFlowDefinitionBadRequest{Type: api.FlowdefInvalidPublishFlowDefinitionBadRequest, FlowdefInvalid: api.FlowdefInvalid{
				Code:    "flowdef.invalid",
				Message: "flow definition: invalid",
				Details: api.OptFlowdefInvalidDetails{
					Value: api.FlowdefInvalidDetails{
						"details": jx.Raw(`"step \"step_1\": flow field: not a property in the user schema: \"username\""`),
					},
					Set: true,
				},
			}},
		},
		{
			name: "invalid flow definition - missing required fields per user schema",
			req: &api.CreateFlowDefinitionRequest{
				FlowDefinition: api.FlowDefinition{
					Name:       "invalid-flow",
					UserSchema: userSchemaURI,
					Purposes:   map[string]string{"login": "step_1"},
					Audience: api.OptFlowAudience{
						Value: api.FlowAudience{
							TeamIds: []string{"team-1", "team-2"},
							AppIds:  []string{"app-1", "app-2"},
						},
						Set: true,
					},
					Steps: []api.FlowDefinitionStep{
						{
							Name:   "step_1",
							Fields: []string{"username"},
							Transitions: api.NewOptFlowDefinitionStepTransitions(map[string]api.FlowDefinitionStepTransitionsItem{
								"submit": {
									Target: api.NewOptString("step_2"),
								},
							}),
							Actions: []api.StepAction{
								{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
							},
						},
						{
							Name:     "step_2",
							Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteRedirect),
						},
					},
				},
			},
			wantResp: &api.PublishFlowDefinitionBadRequest{Type: api.FlowdefInvalidPublishFlowDefinitionBadRequest, FlowdefInvalid: api.FlowdefInvalid{
				Code:    "flowdef.invalid",
				Message: "flow definition: invalid",
				Details: api.OptFlowdefInvalidDetails{
					Value: api.FlowdefInvalidDetails{
						"details": jx.Raw(`"required fields [email] in user schema are missing in the flow definition steps"`),
					},
					Set: true,
				},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp, err := client.PublishFlowDefinition(t.Context(), tt.req, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
			assert.NoError(t, err)
			assertFlowDefinitionResponse(t, tt.wantResp, resp)
			if created, ok := resp.(*api.FlowDefinitionResponse); ok {
				assert.NotEqual(t, existing.ID, created.ID, "every create allocates a new revision id")
			}
		})
	}
}

func newCreateFlowDefinitionRequest(definition api.FlowDefinition) *api.CreateFlowDefinitionRequest {
	return &api.CreateFlowDefinitionRequest{FlowDefinition: definition}
}

func newFlowDefinitionFixture(name string, userSchemaURI string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       name,
		UserSchema: userSchemaURI,
		Purposes:   map[string]string{"login": "step_1"},
		Audience: api.OptFlowAudience{
			Value: api.FlowAudience{
				TeamIds: []string{"team-1", "team-2"},
				AppIds:  []string{"app-1", "app-2"},
			},
			Set: true,
		},
		Steps: validSteps(),
	}
}

// teamConnectionFlowFixture is newFlowDefinitionFixture whose first step also
// offers the Team's connection (ADR 102 §3).
func teamConnectionFlowFixture(name string, userSchemaURI string) api.FlowDefinition {
	flow := newFlowDefinitionFixture(name, userSchemaURI)
	flow.Steps[0].SSOTeamConnection = api.NewOptBool(true)
	flow.Steps[0].Transitions.Value["sso_authenticated"] = api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("step_2")}
	return flow
}

func assertFlowDefinitionResponse(t *testing.T, want, got any) {
	t.Helper()

	// An expectation written as the generic *api.ErrorDetailsStatusCode says
	// "this status with this code" and nothing about which Go type carries it.
	// Operations wired to an operation-specific default response answer with
	// their own wrapper, so compare those structurally instead of by type —
	// otherwise every such expectation would have to be restated as a sum-type
	// literal to assert the same two fields.
	if expected, isGeneric := want.(*api.ErrorDetailsStatusCode); isGeneric {
		if status, code, message, ok := errorResponseParts(t, got); ok {
			assert.Equal(t, expected.StatusCode, status, helpers.MustMarshal(t, got))
			assert.Equal(t, string(expected.Response.Code), code, helpers.MustMarshal(t, got))
			assert.Equal(t, expected.Response.Message, message, helpers.MustMarshal(t, got))
			return
		}
	}

	if !assert.IsType(t, want, got) {
		return
	}

	switch expected := want.(type) {
	case *api.FlowDefinitionResponse:
		require.IsType(t, &api.FlowDefinitionResponse{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.FlowDefinitionResponse)

		assert.NotEmpty(t, actual.ID)
		assert.Equal(t, expected.ProjectID, actual.ProjectID)
		assert.Equal(t, expected.FlowDefinition, actual.FlowDefinition)
		assert.False(t, actual.CreatedAt.IsZero())
		assert.False(t, actual.UpdatedAt.IsZero())
	case *api.PublishFlowDefinitionBadRequest:
		require.IsType(t, &api.PublishFlowDefinitionBadRequest{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.PublishFlowDefinitionBadRequest)

		assert.Equal(t, expected, actual)
	case *api.ErrorDetailsStatusCode:
		require.IsType(t, &api.ErrorDetailsStatusCode{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.ErrorDetailsStatusCode)

		assert.Equal(t, expected.StatusCode, actual.StatusCode)
		assert.Equal(t, expected.Response.Code, actual.Response.Code)
		assert.Equal(t, expected.Response.Message, actual.Response.Message)
	// The operation-specific error responses are discriminated unions, so the
	// variant is the assertion: matching on Type proves the server sent the
	// code this case expects, and the payload compare covers message and
	// details.
	case *api.GetFlowDefinitionNotFound:
		require.IsType(t, &api.GetFlowDefinitionNotFound{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.GetFlowDefinitionNotFound)

		assert.Equal(t, expected.Type, actual.Type)
		assert.Equal(t, expected, actual)
	default:
		assert.Fail(t, "unexpected response type", helpers.MustMarshal(t, got))
	}
}

func validSteps() []api.FlowDefinitionStep {
	return []api.FlowDefinitionStep{
		{
			Name:   "step_1",
			Fields: []string{"email"},
			Transitions: api.NewOptFlowDefinitionStepTransitions(map[string]api.FlowDefinitionStepTransitionsItem{
				"submit": {
					Target: api.NewOptString("step_2"),
				},
			}),
			Actions: []api.StepAction{
				{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
			},
		},
		{
			Name:     "step_2",
			Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteRedirect),
		},
	}
}

func TestGetFlowDefinitionUnauthenticated(t *testing.T) {
	t.Parallel()
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)

	getResp, err := client.GetFlowDefinition(t.Context(), api.GetFlowDefinitionParams{ProjectID: "proj_unauthenticated",
		FlowDefinitionID: "flowDef_1234",
	})

	require.NoError(t, err)
	assertFlowDefinitionResponse(t, &api.ErrorDetailsStatusCode{
		StatusCode: http.StatusUnauthorized,
		Response: api.ErrorDetails{
			Code:    "auth.unauthorized",
			Message: "The request lacks valid authentication credentials.",
		},
	}, getResp)
}

func TestGetFlowDefinition(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	harness.CreateUserSchema(t, project, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)
	userSchemaURI := "https://raw.githubusercontent.com/zitadel/nextgen/refs/heads/main/api/openapi/endpoints/schemas/examples/user-schema-example.yaml"

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	createResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: api.FlowDefinition{
			Name:       "existing-flow",
			UserSchema: userSchemaURI,
			Purposes:   map[string]string{"login": "step_1"},
			Audience: api.OptFlowAudience{
				Value: api.FlowAudience{
					TeamIds: []string{"team-1", "team-2"},
					AppIds:  []string{"app-1", "app-2"},
				},
				Set: true,
			},
			Steps: validSteps(),
		},
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.IsType(t, &api.FlowDefinitionResponse{}, createResp, helpers.MustMarshal(t, createResp))
	flowDef := createResp.(*api.FlowDefinitionResponse)

	emptyCollections := newFlowDefinitionFixture("empty-collections", userSchemaURI)
	emptyCollections.Audience.Value.AppIds = []string{}
	emptyCollections.Steps[1].Actions = []api.StepAction{}
	emptyCollections.Steps[1].Fields = []string{}
	createResp, err = client.PublishFlowDefinition(t.Context(), newCreateFlowDefinitionRequest(emptyCollections), api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, createResp, helpers.MustMarshal(t, createResp))
	emptyCollectionsDef := createResp.(*api.FlowDefinitionResponse)

	tests := []struct {
		name     string
		req      api.GetFlowDefinitionParams
		wantResp api.GetFlowDefinitionRes
	}{
		{
			name: "get flow definition by id succeeds",
			req: api.GetFlowDefinitionParams{
				ProjectID:        api.ProjectID(project.ID),
				FlowDefinitionID: flowDef.ID,
			},
			wantResp: flowDef,
		},
		{
			name: "create response matches get for empty collections",
			req: api.GetFlowDefinitionParams{
				ProjectID:        api.ProjectID(project.ID),
				FlowDefinitionID: emptyCollectionsDef.ID,
			},
			wantResp: emptyCollectionsDef,
		},
		{
			name: "non-existing flow definition",
			req: api.GetFlowDefinitionParams{
				ProjectID:        api.ProjectID(project.ID),
				FlowDefinitionID: "non-existing-id",
			},
			wantResp: &api.GetFlowDefinitionNotFound{
				Type: api.FlowdefNotFoundGetFlowDefinitionNotFound,
				FlowdefNotFound: api.FlowdefNotFound{
					Code:    "flowdef.not_found",
					Message: "flow definition: not found",
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp, err := client.GetFlowDefinition(t.Context(), tt.req)
			assert.NoError(t, err)
			assertFlowDefinitionResponse(t, tt.wantResp, resp)
		})
	}
}

func TestListFlowDefinitionsUnauthenticated(t *testing.T) {
	t.Parallel()

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)

	getResp, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
		ProjectID: "proj_1234",
	})
	require.NoError(t, err)

	assertFlowDefinitionResponse(t, &api.ErrorDetailsStatusCode{
		StatusCode: http.StatusUnauthorized,
		Response: api.ErrorDetails{
			Code:    "auth.unauthorized",
			Message: "The request lacks valid authentication credentials.",
		},
	}, getResp)
}

const (
	// createdFlowDefinitions overruns the default page on purpose: a fixture
	// that fits in one page cannot tell a bounded list from an unbounded one.
	createdFlowDefinitions = 25
	// Creating a project seeds it with a default flow definition, so the
	// project holds one row more than the fixture loop creates.
	totalFlowDefinitions = createdFlowDefinitions + 1
	// Mirrors service.defaultListLimit, which is unexported.
	defaultFlowDefinitionPageSize = 20
)

func TestListFlowDefinitionsPagination(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	userSchemaURI := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
	for i := range createdFlowDefinitions {
		resp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
			FlowDefinition: api.FlowDefinition{
				Name:       fmt.Sprintf("paged-flow-%d", i),
				UserSchema: userSchemaURI,
				Purposes:   map[string]string{"login": "step_1"},
				Steps:      validSteps(),
			},
		}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.FlowDefinitionResponse{}, resp, helpers.MustMarshal(t, resp))
	}

	t.Run("happy", func(t *testing.T) {
		listFlowDefinitions := func(t *testing.T, params api.ListFlowDefinitionsParams) *api.FlowDefinitionListResponse {
			t.Helper()
			params.ProjectID = api.ProjectID(project.ID)
			res, err := client.ListFlowDefinitions(t.Context(), params)
			require.NoError(t, err)
			require.IsType(t, &api.FlowDefinitionListResponse{}, res, helpers.MustMarshal(t, res))
			return res.(*api.FlowDefinitionListResponse)
		}

		// A request that omits limit must bound its page at the server default
		// instead of returning every flow definition in the project.
		first := listFlowDefinitions(t, api.ListFlowDefinitionsParams{ProjectID: api.ProjectID(project.ID)})
		require.Len(t, first.FlowDefinitions, defaultFlowDefinitionPageSize)
		firstToken, ok := first.NextPageToken.Get()
		require.True(t, ok, "a full page carries a cursor")

		// The remainder is shorter than a page, so it closes the walk.
		rest := listFlowDefinitions(t, api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			PageToken: api.NewOptPageToken(firstToken),
		})
		require.Len(t, rest.FlowDefinitions, totalFlowDefinitions-defaultFlowDefinitionPageSize)
		assert.False(t, rest.NextPageToken.IsSet(), "a partial page ends the walk")

		wantIDs := make([]string, 0, totalFlowDefinitions)
		for _, page := range [][]api.FlowDefinitionResponse{first.FlowDefinitions, rest.FlowDefinitions} {
			for _, item := range page {
				wantIDs = append(wantIDs, item.ID)
			}
		}

		var gotIDs []string
		var pageToken api.OptPageToken
		for range totalFlowDefinitions {
			// iterate over all pages (with size one)
			page := listFlowDefinitions(t, api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project.ID),
				Limit:     api.NewOptLimit(1),
				PageToken: pageToken,
			})
			require.Len(t, page.FlowDefinitions, 1)

			gotIDs = append(gotIDs, page.FlowDefinitions[0].ID)
			token, ok := page.NextPageToken.Get()
			if len(gotIDs) == totalFlowDefinitions {
				assert.False(t, ok, "the final page carries no cursor (#849)")
				break
			}
			require.True(t, ok, "a non-final full page carries a cursor")
			pageToken = api.NewOptPageToken(token)
		}
		assert.Equal(t, wantIDs, gotIDs, "paging must cover the list in order, each row exactly once")
	})

	t.Run("malformed page token", func(t *testing.T) {
		res, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			PageToken: api.NewOptPageToken("not-a-cursor"),
		})
		require.NoError(t, err)
		// The operation declares its own 400, so the client hands back that
		// status's type: the decoded variant is what carries the status here.
		require.IsType(t, &api.ListFlowDefinitionsBadRequest{}, res, helpers.MustMarshal(t, res))
		errRes := res.(*api.ListFlowDefinitionsBadRequest)
		invalid := domain.ErrRequestInvalid()
		assert.Equal(t, api.ErrorCode(invalid.Code), api.ErrorCode(errRes.Type))
		assert.Equal(t, invalid.Message, errRes.ReqInvalid.Message)
	})
}

// GET /flow_definitions answers two cardinalities from one endpoint, mirroring
// GET /schemas (#923): `all` is the revision history, `latest` is one row per
// flow. Which one is being asked for is a parameter of its own, so both stay
// reachable with or without a name filter.
func TestListFlowDefinitionsRevisions(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	userSchemaURI := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
	createRevision := func(t *testing.T, name string) string {
		t.Helper()
		resp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
			FlowDefinition: api.FlowDefinition{
				Name:       name,
				UserSchema: userSchemaURI,
				Purposes:   map[string]string{"login": "step_1"},
				Steps:      validSteps(),
			},
		}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.FlowDefinitionResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.FlowDefinitionResponse).ID
	}

	loginV1 := createRevision(t, "revisions-login")
	loginV2 := createRevision(t, "revisions-login")
	registerV1 := createRevision(t, "revisions-register")

	list := func(t *testing.T, params api.ListFlowDefinitionsParams) *api.FlowDefinitionListResponse {
		t.Helper()
		params.ProjectID = api.ProjectID(project.ID)
		res, err := client.ListFlowDefinitions(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.FlowDefinitionListResponse{}, res, helpers.MustMarshal(t, res))
		return res.(*api.FlowDefinitionListResponse)
	}
	ids := func(resp *api.FlowDefinitionListResponse) []string {
		out := make([]string, 0, len(resp.FlowDefinitions))
		for _, item := range resp.FlowDefinitions {
			out = append(out, item.ID)
		}
		return out
	}

	latestParam := api.NewOptListFlowDefinitionsRevisions(api.ListFlowDefinitionsRevisionsLatest)

	t.Run("all is the default and keeps every revision", func(t *testing.T) {
		got := ids(list(t, api.ListFlowDefinitionsParams{ProjectID: api.ProjectID(project.ID), Name: api.NewOptString("revisions-login")}))
		assert.Equal(t, []string{loginV2, loginV1}, got, "newest first")

		explicit := ids(list(t, api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			Name:      api.NewOptString("revisions-login"),
			Revisions: api.NewOptListFlowDefinitionsRevisions(api.ListFlowDefinitionsRevisionsAll),
		}))
		assert.Equal(t, got, explicit, "the default and the explicit value are the same request")
	})

	t.Run("latest keeps one revision per name", func(t *testing.T) {
		got := ids(list(t, api.ListFlowDefinitionsParams{ProjectID: api.ProjectID(project.ID), Revisions: latestParam}))
		assert.Contains(t, got, loginV2)
		assert.Contains(t, got, registerV1)
		assert.NotContains(t, got, loginV1, "a superseded revision is not current")
	})

	t.Run("latest narrows to one row when a name is given", func(t *testing.T) {
		got := ids(list(t, api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			Name:      api.NewOptString("revisions-login"),
			Revisions: latestParam,
		}))
		assert.Equal(t, []string{loginV2}, got)
	})

	t.Run("paging latest visits each flow exactly once", func(t *testing.T) {
		var got []string
		var pageToken api.OptPageToken
		for pages := 0; ; pages++ {
			require.Less(t, pages, 20, "paging did not terminate")
			page := list(t, api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project.ID),
				Revisions: latestParam,
				Limit:     api.NewOptLimit(1),
				PageToken: pageToken,
			})
			got = append(got, ids(page)...)
			token, ok := page.NextPageToken.Get()
			if !ok {
				break
			}
			pageToken = api.NewOptPageToken(token)
		}
		assert.Equal(t, 1, countOccurrences(got, loginV2))
		assert.Equal(t, 1, countOccurrences(got, registerV1))
		assert.Zero(t, countOccurrences(got, loginV1))
	})

	// Both modes sort by the same columns, so the keyset predicate alone cannot
	// tell that the row set underneath it changed. The token carries the mode.
	t.Run("a token from the other mode is rejected", func(t *testing.T) {
		first := list(t, api.ListFlowDefinitionsParams{ProjectID: api.ProjectID(project.ID), Limit: api.NewOptLimit(1)})
		token, ok := first.NextPageToken.Get()
		require.True(t, ok, "a full page carries a cursor")

		res, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			Revisions: latestParam,
			Limit:     api.NewOptLimit(1),
			PageToken: api.NewOptPageToken(token),
		})
		require.NoError(t, err)
		require.IsType(t, &api.ListFlowDefinitionsBadRequest{}, res, helpers.MustMarshal(t, res))
		errRes := res.(*api.ListFlowDefinitionsBadRequest)
		invalid := domain.ErrRequestInvalid()
		assert.Equal(t, api.ErrorCode(invalid.Code), api.ErrorCode(errRes.Type))
		assert.Equal(t, invalid.Message, errRes.ReqInvalid.Message)
	})
}

func TestListFlowDefinitions(t *testing.T) {
	t.Parallel()

	project1, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.CreateUserSchema(t, project1, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)

	project2, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.CreateUserSchema(t, project2, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)

	project3, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	userSchemaURI := "https://raw.githubusercontent.com/zitadel/nextgen/refs/heads/main/api/openapi/endpoints/schemas/examples/user-schema-example.yaml"

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)

	harness.SetProjectSecretOnApiClient(t, client, project1)
	resp1, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: api.FlowDefinition{
			Name:       "flow-1",
			UserSchema: userSchemaURI,
			Purposes:   map[string]string{"login": "step_1"},
			Audience: api.OptFlowAudience{
				Value: api.FlowAudience{
					TeamIds: []string{"team-1", "team-2"},
					AppIds:  []string{"app-1", "app-2"},
				},
				Set: true,
			},
			Steps: validSteps(),
		},
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project1.ID)})
	require.IsType(t, &api.FlowDefinitionResponse{}, resp1, helpers.MustMarshal(t, resp1))
	flowDef1 := resp1.(*api.FlowDefinitionResponse)

	//harness.SetProjectSecretOnApiClient(t, client, project2) // TODO CHECK
	resp2, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: api.FlowDefinition{
			Name:       "flow-2",
			UserSchema: userSchemaURI,
			Purposes:   map[string]string{"profiling": "step_1"},
			Audience: api.OptFlowAudience{
				Value: api.FlowAudience{
					TeamIds: []string{"team-1", "team-2"},
					AppIds:  []string{"app-1", "app-2"},
				},
				Set: true,
			},
			Steps: validSteps(),
		},
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project1.ID)})
	require.IsType(t, &api.FlowDefinitionResponse{}, resp2, helpers.MustMarshal(t, resp2))
	flowDef2 := resp2.(*api.FlowDefinitionResponse)

	// A second revision of flow-1: same name, new id, created last.
	resp1b, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: api.FlowDefinition{
			Name:       "flow-1",
			UserSchema: userSchemaURI,
			Purposes:   map[string]string{"login": "step_1"},
			Steps:      validSteps(),
		},
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project1.ID)})
	require.IsType(t, &api.FlowDefinitionResponse{}, resp1b, helpers.MustMarshal(t, resp1b))
	flowDef1b := resp1b.(*api.FlowDefinitionResponse)
	require.NotEqual(t, flowDef1.ID, flowDef1b.ID)

	harness.SetProjectSecretOnApiClient(t, client, project2)
	resp3, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: api.FlowDefinition{
			Name:       "flow-3",
			UserSchema: userSchemaURI,
			Purposes:   map[string]string{"login": "step_1"},
			Audience: api.OptFlowAudience{
				Value: api.FlowAudience{
					TeamIds: []string{"team-1", "team-2"},
					AppIds:  []string{"app-1", "app-2"},
				},
				Set: true,
			},
			Steps: validSteps(),
		},
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project2.ID)})
	require.IsType(t, &api.FlowDefinitionResponse{}, resp3, helpers.MustMarshal(t, resp3))
	flowDef3 := resp3.(*api.FlowDefinitionResponse)

	tests := []struct {
		name    string
		project *domain.Project
		req     api.ListFlowDefinitionsParams
		// The server seeds default-login into every project; its id,
		// document and timestamps are not knowable here.
		wantDefault bool
		// Newest first, as documented; order is part of the contract.
		want []api.FlowDefinitionResponse
	}{
		{
			name:    "list all flow definitions in a project",
			project: project1,
			req: api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project1.ID),
			},
			wantDefault: true,
			want: []api.FlowDefinitionResponse{
				*flowDef1b,
				*flowDef2,
				*flowDef1,
			},
		},
		{
			name:    "list all flow definitions in project 2",
			project: project2,
			req: api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project2.ID),
			},
			wantDefault: true,
			want: []api.FlowDefinitionResponse{
				*flowDef3,
			},
		},
		{
			name:    "list all flow definitions by purpose register",
			project: project1,
			req: api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project1.ID),
				Purpose: api.OptListFlowDefinitionsPurpose{
					Value: "profiling",
					Set:   true,
				},
			},
			wantDefault: false,
			want: []api.FlowDefinitionResponse{
				*flowDef2,
			},
		},
		{
			name:    "list all flow definitions by purpose login",
			project: project1,
			req: api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project1.ID),
				Purpose: api.OptListFlowDefinitionsPurpose{
					Value: "login",
					Set:   true,
				},
			},
			wantDefault: true,
			want: []api.FlowDefinitionResponse{
				*flowDef1b,
				*flowDef1,
			},
		},
		{
			name:    "revisions of one flow, newest first",
			project: project1,
			req: api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project1.ID),
				Name:      api.NewOptString("flow-1"),
			},
			want: []api.FlowDefinitionResponse{
				*flowDef1b,
				*flowDef1,
			},
		},
		{
			name:    "name combined with a purpose the flow does not serve",
			project: project1,
			req: api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project1.ID),
				Name:      api.NewOptString("flow-1"),
				Purpose: api.OptListFlowDefinitionsPurpose{
					Value: "profiling",
					Set:   true,
				},
			},
		},
		{
			name:    "unknown name",
			project: project1,
			req: api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project1.ID),
				Name:      api.NewOptString("no-such-flow"),
			},
		},
		{
			name:    "only default flow definition",
			project: project3,
			req: api.ListFlowDefinitionsParams{
				ProjectID: api.ProjectID(project3.ID),
			},
			wantDefault: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Fresh client per subtest: the management API is bound to the
			// token's project, and mutating a shared client's token inside
			// parallel subtests would race.
			client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, client, tt.project)

			resp, err := client.ListFlowDefinitions(t.Context(), tt.req)
			assert.NoError(t, err)

			require.IsType(t, &api.FlowDefinitionListResponse{}, resp, helpers.MustMarshal(t, resp))
			actual := resp.(*api.FlowDefinitionListResponse)

			var others []api.FlowDefinitionResponse
			gotDefault := false
			for _, flowDef := range actual.FlowDefinitions {
				if flowDef.FlowDefinition.Name == "default-login" {
					gotDefault = true
					assert.Equal(t, tt.project.ID, flowDef.ProjectID)
					continue
				}
				others = append(others, flowDef)
			}
			assert.Equal(t, tt.wantDefault, gotDefault)
			// The list and the by-id read describe a flow definition the
			// same way (#939): document, purposes, audience, steps and
			// timestamps all match the create response.
			assert.Equal(t, tt.want, others)
		})
	}
}

// TestListFlowDefinitionsExpandUserSchema covers `expand=user_schema`
// (ADR 059 applied to a one-to-one relation): opt-in embedding of the flow's
// user schema as the same object GET /schemas/{schema_id} returns, off the wire
// entirely when not requested, and orthogonal to pagination.
func TestListFlowDefinitionsExpandUserSchema(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	schemaURI := harness.CreateUserSchema(t, project, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	created, err := client.PublishFlowDefinition(t.Context(),
		newCreateFlowDefinitionRequest(newFlowDefinitionFixture("expand-flow", schemaURI)), api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, created, helpers.MustMarshal(t, created))
	flowID := created.(*api.FlowDefinitionResponse).ID

	schemaRes, err := client.GetSchema(t.Context(), api.GetSchemaParams{ProjectID: api.ProjectID(project.ID), SchemaID: schemaURI})
	require.NoError(t, err)
	require.IsType(t, &api.Schema{}, schemaRes, helpers.MustMarshal(t, schemaRes))
	wantSchema := *schemaRes.(*api.Schema)

	listFlows := func(t *testing.T, params api.ListFlowDefinitionsParams) *api.FlowDefinitionListResponse {
		t.Helper()
		res, err := client.ListFlowDefinitions(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.FlowDefinitionListResponse{}, res, helpers.MustMarshal(t, res))
		return res.(*api.FlowDefinitionListResponse)
	}

	t.Run("expand embeds the sub-resource item", func(t *testing.T) {
		t.Parallel()
		list := listFlows(t, api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			Expand:    []api.FlowDefinitionExpand{api.FlowDefinitionExpandUserSchema},
		})
		require.NotEmpty(t, list.FlowDefinitions)
		var found bool
		for _, def := range list.FlowDefinitions {
			// Every row was asked for the expansion, and both the fixture's
			// schema and the seeded default-login's resolve.
			require.True(t, def.UserSchema.Set, helpers.MustMarshal(t, &def))
			require.False(t, def.UserSchema.Null, helpers.MustMarshal(t, &def))
			if def.ID == flowID {
				found = true
				assert.Equal(t, wantSchema, def.UserSchema.Value)
			}
		}
		require.True(t, found)
	})

	t.Run("no expand keeps the property off the wire", func(t *testing.T) {
		t.Parallel()
		list := listFlows(t, api.ListFlowDefinitionsParams{ProjectID: api.ProjectID(project.ID)})
		require.NotEmpty(t, list.FlowDefinitions)
		for _, def := range list.FlowDefinitions {
			assert.False(t, def.UserSchema.Set, helpers.MustMarshal(t, &def))
		}
	})

	t.Run("unknown expand value is rejected", func(t *testing.T) {
		t.Parallel()
		res, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			Expand:    []api.FlowDefinitionExpand{"teams"},
		})
		require.NoError(t, err)
		// The endpoint's 400 response is its own type; the matched
		// status branch implies the code path, so there is no wrapper to read
		// a StatusCode from.
		require.IsType(t, &api.ListFlowDefinitionsBadRequest{}, res, helpers.MustMarshal(t, res))
		errRes := res.(*api.ListFlowDefinitionsBadRequest)
		assert.Equal(t, api.ErrorCode(domain.ErrRequestInvalid().Code), api.ErrorCode(errRes.Type))
	})

	// The single hydrate query in expandUserSchemas is complete only while a
	// flow page cannot reference more distinct schemas than one schema query
	// returns; this pins the flow page cap that guarantees it.
	t.Run("a flow page cannot outgrow one hydrate query", func(t *testing.T) {
		t.Parallel()
		res, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			Limit:     api.NewOptLimit(101),
			Expand:    []api.FlowDefinitionExpand{api.FlowDefinitionExpandUserSchema},
		})
		require.NoError(t, err)
		require.IsType(t, &api.ListFlowDefinitionsBadRequest{}, res, helpers.MustMarshal(t, res))
		assert.Equal(t, api.ErrorCode(domain.ErrRequestInvalid().Code), api.ErrorCode(res.(*api.ListFlowDefinitionsBadRequest).Type))
	})

	t.Run("page token means the same with and without expand", func(t *testing.T) {
		t.Parallel()
		first := listFlows(t, api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			Limit:     api.NewOptLimit(1),
		})
		require.Len(t, first.FlowDefinitions, 1)
		token, ok := first.NextPageToken.Get()
		require.True(t, ok)

		second := listFlows(t, api.ListFlowDefinitionsParams{
			ProjectID: api.ProjectID(project.ID),
			Limit:     api.NewOptLimit(1),
			PageToken: api.NewOptPageToken(token),
			Expand:    []api.FlowDefinitionExpand{api.FlowDefinitionExpandUserSchema},
		})
		require.Len(t, second.FlowDefinitions, 1)
		assert.NotEqual(t, first.FlowDefinitions[0].ID, second.FlowDefinitions[0].ID)
		require.True(t, second.FlowDefinitions[0].UserSchema.Set, helpers.MustMarshal(t, second))
	})
}

// TestFlowDefinitionFollowsSchemaRevisions covers a flow naming its user
// schema by objectType: it runs against the newest revision.
func TestFlowDefinitionFollowsSchemaRevisions(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	base := harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema
	harness.CreateUserSchema(t, project, base)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	created, err := client.PublishFlowDefinition(t.Context(),
		newCreateFlowDefinitionRequest(newFlowDefinitionFixture("revision-flow", "example-user")), api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, created, helpers.MustMarshal(t, created))
	flowID := created.(*api.FlowDefinitionResponse).ID

	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(base), &doc))
	doc["$id"] = "https://example.com/schemas/example-user-v2.json"
	doc["properties"].(map[string]any)["nickname"] = map[string]any{"type": "string"}
	v2doc, err := json.Marshal(doc)
	require.NoError(t, err)
	v2 := harness.CreateUserSchema(t, project, string(v2doc))

	res, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
		ProjectID: api.ProjectID(project.ID),
		Name:      api.NewOptString("revision-flow"),
		Expand:    []api.FlowDefinitionExpand{api.FlowDefinitionExpandUserSchema},
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionListResponse{}, res, helpers.MustMarshal(t, res))
	list := res.(*api.FlowDefinitionListResponse).FlowDefinitions
	require.Len(t, list, 1)
	assert.Equal(t, flowID, list[0].ID)
	assert.Equal(t, "example-user", list[0].FlowDefinition.UserSchema)
	require.True(t, list[0].UserSchema.Set, helpers.MustMarshal(t, &list[0]))
	assert.Equal(t, v2, list[0].UserSchema.Value.ID, "the newest revision")
}
