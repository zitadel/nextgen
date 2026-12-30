package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	apigen "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestToFlowField_OmitsValidationWhenAbsent(t *testing.T) {
	t.Parallel()

	got := toFlowField(domain.FlowField{
		Type:    domain.FlowFieldTypeText,
		TextKey: "step.field.x",
	})

	require.False(t, got.Validation.Set)
}

func TestToFlowField_EmitsFormatLengths(t *testing.T) {
	t.Parallel()

	got := toFlowField(domain.FlowField{
		Type:    domain.FlowFieldTypeEmail,
		TextKey: "step.field.email",
		Validation: &domain.FlowFieldValidation{
			Format:    "email",
			MinLength: 3,
			MaxLength: 200,
		},
	})

	require.True(t, got.Validation.Set)
	v := got.Validation.Value
	require.Equal(t, apigen.FieldValidationFormatEmail, v.Format.Value)
	require.Equal(t, 3, v.MinLength.Value)
	require.Equal(t, 200, v.MaxLength.Value)
}

// A must-accept checkbox reaches the client with `const: true`, the only
// signal that the box has to be ticked.
func TestToFlowField_EmitsConst(t *testing.T) {
	t.Parallel()

	got := toFlowField(domain.FlowField{
		Type:     domain.FlowFieldTypeCheckbox,
		TextKey:  "step.field.accept_terms",
		Required: true,
		Validation: &domain.FlowFieldValidation{
			Const: true,
		},
	})

	require.True(t, got.Validation.Set)
	require.JSONEq(t, "true", string(got.Validation.Value.Const))
}

func TestToFlowField_DropsUnknownFormat(t *testing.T) {
	t.Parallel()

	got := toFlowField(domain.FlowField{
		Type:    domain.FlowFieldTypeText,
		TextKey: "step.field.x",
		Validation: &domain.FlowFieldValidation{
			Format: "phone",
		},
	})

	require.False(t, got.Validation.Set, "validation block omitted when only key would be an unknown format")
}

func TestToFlowField_UUIDFormatSurfacesAsText(t *testing.T) {
	t.Parallel()

	got := toFlowField(domain.FlowField{
		Type:    domain.FlowFieldTypeText,
		TextKey: "step.field.id",
		Validation: &domain.FlowFieldValidation{
			Format: "uuid",
		},
	})

	require.Equal(t, apigen.FieldTypeText, got.Type)
	require.True(t, got.Validation.Set)
	require.Equal(t, apigen.FieldValidationFormatUUID, got.Validation.Value.Format.Value)
}

func TestToFlowField_EnumSurfaces(t *testing.T) {
	t.Parallel()

	got := toFlowField(domain.FlowField{
		Type:    domain.FlowFieldTypeSelect,
		TextKey: "step.field.maritalStatus",
		Validation: &domain.FlowFieldValidation{
			Enum: []string{"Single", "Married", "Divorced", "Widowed"},
		},
	})

	require.True(t, got.Validation.Set, "validation block emitted when only enum is set")
	require.Equal(t, []string{"Single", "Married", "Divorced", "Widowed"}, got.Validation.Value.Enum)
}

func TestToFlowField_CarriesAutocompleteWhenSet(t *testing.T) {
	t.Parallel()

	got := toFlowField(domain.FlowField{
		Name:         "x-auth-methods#password",
		Type:         domain.FlowFieldTypePassword,
		TextKey:      "password.field.password",
		Autocomplete: domain.AutocompleteCurrentPassword,
	})

	require.True(t, got.Autocomplete.Set)
	require.Equal(t, domain.AutocompleteCurrentPassword, got.Autocomplete.Value)
}

func TestToFlowField_OmitsAutocompleteWhenAbsent(t *testing.T) {
	t.Parallel()

	got := toFlowField(domain.FlowField{
		Name:    "given_name",
		Type:    domain.FlowFieldTypeText,
		TextKey: "register.field.given_name",
	})

	require.False(t, got.Autocomplete.Set)
}

func TestToFlowField_ReadOnly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		readOnly bool
		want     apigen.OptBool
	}{
		{name: "set", readOnly: true, want: apigen.NewOptBool(true)},
		{name: "omitted when false", readOnly: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := toFlowField(domain.FlowField{
				Name:     "email",
				Type:     domain.FlowFieldTypeEmail,
				TextKey:  "register.field.email",
				ReadOnly: tc.readOnly,
			})

			require.Equal(t, tc.want, got.ReadOnly)
		})
	}
}

func TestToFlowStep_EmitsSSOProvidersInOrder(t *testing.T) {
	t.Parallel()

	got := toFlowStep(&flowengine.Step{
		Name: "identifier",
		SSOProviders: []domain.FlowSSOProvider{
			{ID: "google", Name: "Google", Template: "google"},
			{ID: "github", Name: "GitHub", Template: "github"},
			{ID: "acme", Name: "Acme SSO"},
		},
	})

	require.Equal(t, []apigen.SSOProvider{
		{ID: "google", Name: "Google", Template: apigen.NewOptString("google")},
		{ID: "github", Name: "GitHub", Template: apigen.NewOptString("github")},
		{ID: "acme", Name: "Acme SSO"},
	}, got.SSOProviders)
}

func TestToFlowStep_NoSSOProvidersLeavesListEmpty(t *testing.T) {
	t.Parallel()

	got := toFlowStep(&flowengine.Step{Name: "identifier"})

	require.Empty(t, got.SSOProviders)
}

func TestToFlowStep_CarriesThePairedIdentifier(t *testing.T) {
	t.Parallel()

	got := toFlowStep(&flowengine.Step{
		Name: "password",
		Identifier: &flowengine.StepIdentifier{
			Value:        "alice@example.com",
			Autocomplete: domain.AutocompleteUsername,
		},
	})

	require.True(t, got.Identifier.Set)
	require.Equal(t, "alice@example.com", got.Identifier.Value.Value)
	require.Equal(t, domain.AutocompleteUsername, got.Identifier.Value.Autocomplete)
}

func TestToFlowStep_CarriesTheConsent(t *testing.T) {
	t.Parallel()

	got := toFlowStep(&flowengine.Step{
		Name: domain.FlowStepNameConsent,
		Consent: &flowengine.StepConsent{
			Client:   flowengine.ConsentClient{ID: "client_1", Name: "Acme Reports", RedirectHost: "reports.acme.example"},
			Resource: "https://zitadel.example/api/v1",
			Scopes:   []flowengine.ConsentScope{{Name: "user.read", TextKey: "consent.scope.user.read"}},
		},
	})

	require.True(t, got.Consent.Set)
	require.Equal(t, apigen.FlowStepConsent{
		Client:   apigen.FlowStepConsentClient{ClientID: "client_1", Name: "Acme Reports", RedirectHost: "reports.acme.example"},
		Resource: apigen.NewOptString("https://zitadel.example/api/v1"),
		Scopes:   []apigen.FlowStepConsentScopesItem{{Name: "user.read", TextKey: "consent.scope.user.read"}},
	}, got.Consent.Value)
}

// A request that names no API and asks for no scope still serializes: the
// scopes are an empty list, not null, and the resource is left out.
func TestToFlowStep_ConsentWithoutResourceOrScopes(t *testing.T) {
	t.Parallel()

	got := toFlowStep(&flowengine.Step{Name: domain.FlowStepNameConsent, Consent: &flowengine.StepConsent{}})

	require.True(t, got.Consent.Set)
	require.False(t, got.Consent.Value.Resource.Set)
	require.NotNil(t, got.Consent.Value.Scopes)
	require.Empty(t, got.Consent.Value.Scopes)
	require.False(t, toFlowStep(&flowengine.Step{Name: "identifier"}).Consent.Set)
}

// The cookie that binds an authorization request to its browser is named
// after the request, so the handler reads it through the request the
// middleware kept; a chain without the middleware reads none.
func TestAuthRequestBinding(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequest(http.MethodPost, "/api/v1/flows", nil)
	r.Host = "app.example.com"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.AddCookie(&http.Cookie{Name: "__Host-_zauth_authreq_1", Value: "nonce"})

	var got, other string
	WithAuthRequestBinding(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = authRequestBinding(r.Context(), "authreq_1")
		other = authRequestBinding(r.Context(), "authreq_2")
	})).ServeHTTP(httptest.NewRecorder(), r)

	require.Equal(t, "nonce", got)
	require.Empty(t, other)
	require.Empty(t, authRequestBinding(r.Context(), "authreq_1"))
}

func TestToFlowStep_OmitsThePairedIdentifierWhenAbsent(t *testing.T) {
	t.Parallel()

	got := toFlowStep(&flowengine.Step{Name: "identifier"})

	require.False(t, got.Identifier.Set)
}

func TestToFlowStep_CarriesPurposeAndNotice(t *testing.T) {
	t.Parallel()

	notice := flowengine.StepNoticeUserNotFound
	got := toFlowStep(&flowengine.Step{
		Name:    "register",
		Purpose: domain.FlowDefinitionPurposeRegister,
		Notice:  &notice,
	})

	require.Equal(t, apigen.NewOptFlowStepPurpose(apigen.FlowStepPurposeRegister), got.Purpose)
	require.Equal(t, apigen.NewOptNilString(flowengine.StepNoticeUserNotFound), got.Notice)
}

func TestToFlowStep_OmitsTheNoticeWhenAbsent(t *testing.T) {
	t.Parallel()

	got := toFlowStep(&flowengine.Step{Name: "identifier"})

	require.Equal(t, apigen.NewOptFlowStepPurpose(apigen.FlowStepPurposeLogin), got.Purpose)
	require.False(t, got.Notice.Set)
}

// A purpose the wire enum lacks would reach clients as a value they were
// never promised.
func TestToFlowStep_EveryPurposeIsAWirePurpose(t *testing.T) {
	t.Parallel()

	for _, purpose := range domain.FlowDefinitionPurposeValues() {
		got := toFlowStep(&flowengine.Step{Name: "step", Purpose: purpose})
		require.NoError(t, got.Purpose.Value.Validate(), purpose.String())
	}
}

// Explicit JSON `null` for a transition's action/purpose must map to "not
// set" — IsSet() alone is also true for ogen's explicit-null state, and
// reading .Value would silently yield the zero enum (switch / login).
func TestMapFlowDefinitionRequest_NullTransitionActionAndPurpose(t *testing.T) {
	t.Parallel()

	definition := apigen.FlowDefinition{
		Name:       "combined",
		UserSchema: "sch_test",
		Purposes:   apigen.FlowDefinitionPurposes{"login": "identifier"},
		Steps: []apigen.FlowDefinitionStep{
			{
				Name: "identifier",
				Transitions: apigen.NewOptFlowDefinitionStepTransitions(apigen.FlowDefinitionStepTransitions{
					"next": {
						Target:  apigen.NewOptString("identifier"),
						Action:  apigen.OptNilFlowDefinitionStepTransitionsItemAction{Set: true, Null: true},
						Purpose: apigen.OptNilFlowDefinitionStepTransitionsItemPurpose{Set: true, Null: true},
					},
					"purposed": {
						Target: apigen.NewOptString("identifier"),
						Purpose: apigen.NewOptNilFlowDefinitionStepTransitionsItemPurpose(
							apigen.FlowDefinitionStepTransitionsItemPurposeRegister,
						),
					},
				}),
			},
		},
	}

	svcReq, err := mapCreateRequestToService(&apigen.CreateFlowDefinitionRequest{FlowDefinition: definition}, "proj-1")
	require.NoError(t, err)
	require.Len(t, svcReq.Steps, 1)

	nullBoth := svcReq.Steps[0].Transitions["next"]
	require.Nil(t, nullBoth.Action, "explicit null action must not map to the zero enum")
	require.Nil(t, nullBoth.Purpose, "explicit null purpose must not map to login")

	purposed := svcReq.Steps[0].Transitions["purposed"]
	require.NotNil(t, purposed.Purpose)
	require.Equal(t, domain.FlowDefinitionPurposeRegister, *purposed.Purpose)
}

// A purpose-only transition reads back without a target, as its author wrote
// it, so the CLI's drift check sees no difference from the local file.
func TestMapTransitionsToAPI_PurposeOnlyHasNoTarget(t *testing.T) {
	t.Parallel()

	register := domain.FlowDefinitionPurposeRegister
	got := mapTransitionsToAPI(map[string]domain.FlowStepTransition{
		"register": {Purpose: &register},
		"submit":   {Target: "password"},
	})

	require.False(t, got["register"].Target.IsSet())
	require.Equal(t, apigen.FlowDefinitionStepTransitionsItemPurposeRegister, got["register"].Purpose.Value)
	require.Equal(t, apigen.NewOptString("password"), got["submit"].Target)
}

// An explicit "" would read back without a target and differ from the file it
// came from, so the request is refused rather than stored.
func TestFlowDefinitionTransition_EmptyTargetRejected(t *testing.T) {
	t.Parallel()

	purpose := apigen.NewOptNilFlowDefinitionStepTransitionsItemPurpose(apigen.FlowDefinitionStepTransitionsItemPurposeRegister)
	require.Error(t, (&apigen.FlowDefinitionStepTransitionsItem{Target: apigen.NewOptString(""), Purpose: purpose}).Validate())
	require.NoError(t, (&apigen.FlowDefinitionStepTransitionsItem{Purpose: purpose}).Validate())
}

// A request to start a flow names its project on the request event once the
// project serves it.
func TestCreateFlow_BindsTheResolvedProject(t *testing.T) {
	t.Parallel()

	const projectID = "proj_1"
	// Refused once the project is resolved, before a flow is started.
	req := &apigen.CreateFlowRequest{
		Purpose:       apigen.CreateFlowRequestPurposeLogin,
		RedirectURI:   apigen.NewOptString("https://app.example.test"),
		AuthRequestID: apigen.NewOptString("areq_1"),
	}

	t.Run("an unknown project is not bound", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		statements := servicemocks.NewMockAllStatements(ctrl)
		pool.EXPECT().Statements().Return(statements).AnyTimes()
		statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(nil, nil, nil, database.NewNoRowFoundError(nil))
		h := &Handler{runtime: service.NewRuntimeResolver(service.NewPool(pool))}
		ctx := audit.WithActorSlot(t.Context())

		_, err := h.CreateFlow(ctx, req, apigen.CreateFlowParams{ProjectID: projectID})

		require.ErrorIs(t, err, domain.ErrProjectNotFound())
		slot, ok := audit.ActorSlotFromContext(ctx)
		require.True(t, ok)
		assert.Empty(t, slot.ProjectID)
	})

	t.Run("a project without a deployment is not bound", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		statements := servicemocks.NewMockAllStatements(ctrl)
		pool.EXPECT().Statements().Return(statements).AnyTimes()
		statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(&domain.Project{ID: projectID}, nil, nil, nil)
		h := &Handler{runtime: service.NewRuntimeResolver(service.NewPool(pool))}
		ctx := audit.WithActorSlot(t.Context())

		_, err := h.CreateFlow(ctx, req, apigen.CreateFlowParams{ProjectID: projectID})

		require.ErrorIs(t, err, domain.ErrReleaseNoDefault())
		slot, ok := audit.ActorSlotFromContext(ctx)
		require.True(t, ok)
		assert.Empty(t, slot.ProjectID)
	})

	t.Run("a project that serves the request is bound", func(t *testing.T) {
		t.Parallel()
		pool, _ := newPrimaryRuntimePool(t, projectID, &domain.Release{ID: "rel_1", ProjectID: projectID})
		h := &Handler{runtime: service.NewRuntimeResolver(service.NewPool(pool))}
		ctx := audit.WithActorSlot(t.Context())

		_, err := h.CreateFlow(ctx, req, apigen.CreateFlowParams{ProjectID: projectID})

		require.ErrorIs(t, err, domain.ErrRequestInvalid())
		slot, ok := audit.ActorSlotFromContext(ctx)
		require.True(t, ok)
		assert.Equal(t, projectID, slot.ProjectID)
	})
}
