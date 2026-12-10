package domain_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

var (
	humanUserDocument = []byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": {"password": {"enabled": true}},
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`)
	humanUserWithoutEmail = []byte(`{
  "type": "object",
  "x-auth-methods": {"password": {"enabled": true}},
  "properties": {"name": {"type": "string"}}
}`)
	humanUserWithGoogle = []byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": {"password": {"enabled": true}, "sso": {"enabled": true, "providers": ["google"]}},
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`)
)

func loginFlow() *domain.FlowDefinition {
	return &domain.FlowDefinition{
		ID:         "flowdef_1",
		Name:       "default-login",
		UserSchema: "human-user",
		Purposes:   map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:        "identify",
				Fields:      []domain.Field{"email"},
				Actions:     []domain.FlowStepAction{{Name: "submit", Kind: domain.FlowActionKindSubmit, Primary: true}},
				Transitions: map[string]domain.FlowStepTransition{"submit": {Target: "done"}},
			},
			{Name: "done", Complete: new(domain.FlowStepCompleteRedirect)},
		},
	}
}

func humanUser(document []byte) *domain.JSONSchema {
	return &domain.JSONSchema{URL: "sch_1", ObjectType: new("human-user"), Schema: document}
}

var google = &domain.IDPConnection{ID: "idp_1", Slug: "google", RevisionID: "idprev_1"}

func requireUnresolved(t *testing.T, err error, message string) {
	t.Helper()
	require.Error(t, err)
	domErr, ok := errors.AsType[domain.Error](err)
	require.True(t, ok)
	assert.Equal(t, domain.ErrReleaseUnresolvedReference().Code, domErr.Code)
	assert.Equal(t, message, domErr.Message)
}

func TestNewReleaseFromEveryKind(t *testing.T) {
	t.Parallel()

	release, err := domain.NewRelease("proj_1", domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument)},
		FlowDefinitions: []*domain.FlowDefinition{loginFlow()},
		IDPConnections:  []*domain.IDPConnection{google},
		Branding:        &domain.Branding{ID: "brnd_1"},
	}, domain.ReleaseMetadata{})
	require.NoError(t, err)
	assert.Equal(t, []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindBranding, Handle: "default", RevisionID: "brnd_1"},
		{Kind: domain.ReleasePointerKindFlowDefinition, Handle: "default-login", RevisionID: "flowdef_1"},
		{Kind: domain.ReleasePointerKindIDP, Handle: "google", RevisionID: "idprev_1"},
		{Kind: domain.ReleasePointerKindSchema, Handle: "human-user", RevisionID: "sch_1"},
	}, release.Pointers)
}

// Safe without NewRelease first: two revisions of one schema are refused,
// not silently collapsed.
func TestValidateReleaseRejectsSameSchemaTwice(t *testing.T) {
	t.Parallel()

	later := humanUser(humanUserWithoutEmail)
	later.URL = "sch_2"
	err := domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument), later},
		FlowDefinitions: []*domain.FlowDefinition{loginFlow()},
	})
	assert.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
}

func TestValidateRelease(t *testing.T) {
	t.Parallel()

	err := domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument)},
		FlowDefinitions: []*domain.FlowDefinition{loginFlow()},
	})
	assert.NoError(t, err)
}

func TestValidateReleaseUnresolvedUserSchema(t *testing.T) {
	t.Parallel()

	err := domain.ValidateRelease(domain.ReleaseContent{FlowDefinitions: []*domain.FlowDefinition{loginFlow()}})
	requireUnresolved(t, err, "flow_definition default-login: user_schema human-user not found")
}

// A flow named human-user is not the schema.
func TestValidateReleaseMatchesKind(t *testing.T) {
	t.Parallel()

	sameName := loginFlow()
	sameName.Name = "human-user"

	err := domain.ValidateRelease(domain.ReleaseContent{FlowDefinitions: []*domain.FlowDefinition{loginFlow(), sameName}})
	assert.ErrorIs(t, err, domain.ErrReleaseUnresolvedReference())
}

func TestValidateReleaseUnresolvedFlowSSOProvider(t *testing.T) {
	t.Parallel()

	flow := loginFlow()
	flow.Steps[0].SSOProviders = []string{"google"}

	err := domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument)},
		FlowDefinitions: []*domain.FlowDefinition{flow},
	})
	requireUnresolved(t, err, "flow_definition default-login: step identify sso_providers google not found")
}

func TestValidateReleaseSchemaSSOProviders(t *testing.T) {
	t.Parallel()

	content := domain.ReleaseContent{Schemas: []*domain.JSONSchema{humanUser(humanUserWithGoogle)}}
	requireUnresolved(t, domain.ValidateRelease(content),
		"schema human-user: x-auth-methods.sso.providers google not found")

	content.IDPConnections = []*domain.IDPConnection{google}
	assert.NoError(t, domain.ValidateRelease(content))
}

// An identity assertion connection is no sign-in provider: a flow or a
// schema that offers it as one names something nobody can sign in with.
func TestValidateReleaseAssertionConnectionIsNoSSOProvider(t *testing.T) {
	t.Parallel()
	assertions := &domain.IDPConnection{
		ID: "idp_2", Slug: "google", RevisionID: "idprev_2",
		Document: []byte(`{"slug":"google","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i"},"teams":[{"team":"team_staff"}]}`),
	}
	notSignIn := func(t *testing.T, err error) {
		t.Helper()
		domErr, ok := errors.AsType[domain.Error](err)
		require.True(t, ok, "%v", err)
		assert.Equal(t, domain.ErrIDPNotSignIn("").Code, domErr.Code)
	}

	notSignIn(t, domain.ValidateRelease(domain.ReleaseContent{
		Schemas:        []*domain.JSONSchema{humanUser(humanUserWithGoogle)},
		IDPConnections: []*domain.IDPConnection{assertions},
	}))

	flow := loginFlow()
	flow.Steps[0].SSOProviders = []string{"google"}
	notSignIn(t, domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument)},
		FlowDefinitions: []*domain.FlowDefinition{flow},
		IDPConnections:  []*domain.IDPConnection{assertions},
	}))
}

// A release trusts an issuer of identity assertions through one connection:
// two would leave the token endpoint to choose between their teams.
func TestValidateReleaseAssertionIssuerOnce(t *testing.T) {
	t.Parallel()
	connection := func(slug, issuer string) *domain.IDPConnection {
		return &domain.IDPConnection{
			ID: "idp_" + slug, Slug: slug, RevisionID: "idprev_" + slug,
			Document: []byte(`{"slug":"` + slug + `","protocol":"identity_assertion","identity_assertion":{"issuer":"` + issuer + `"},"teams":[{"team":"team_staff"}]}`),
		}
	}

	assert.NoError(t, domain.ValidateRelease(domain.ReleaseContent{IDPConnections: []*domain.IDPConnection{
		connection("one", "https://assertions.example/issuers/org-1"),
		connection("two", "https://assertions.example/issuers/org-2"),
		google,
	}}))

	err := domain.ValidateRelease(domain.ReleaseContent{IDPConnections: []*domain.IDPConnection{
		connection("two", "https://assertions.example/issuers/org-1"),
		connection("one", "https://assertions.example/issuers/org-1"),
	}})
	domErr, ok := errors.AsType[domain.Error](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, domain.ErrIDPIssuerTaken(nil).Code, domErr.Code)
	assert.Equal(t, map[string]any{"slugs": []string{"one", "two"}}, domErr.Details)
}

func TestValidateReleaseIgnoresDisabledSSOProviders(t *testing.T) {
	t.Parallel()

	disabled := humanUser([]byte(`{
  "type": "object",
  "x-auth-methods": {"sso": {"enabled": false, "providers": ["google"]}}
}`))
	assert.NoError(t, domain.ValidateRelease(domain.ReleaseContent{Schemas: []*domain.JSONSchema{disabled}}))
}

func TestValidateReleaseFlowMustFitItsSchema(t *testing.T) {
	t.Parallel()

	err := domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserWithoutEmail)},
		FlowDefinitions: []*domain.FlowDefinition{loginFlow()},
	})
	require.Error(t, err)

	domErr, ok := errors.AsType[domain.Error](err)
	require.True(t, ok)
	assert.Equal(t, domain.ErrReleaseInvalid(nil, nil).Code, domErr.Code)
	assert.Equal(t, "flow_definition default-login: invalid", domErr.Message)
	assert.NotEmpty(t, domErr.Details, "the details carry the flow validator's reason")
	assert.ErrorIs(t, err, domain.ErrFlowDefinitionInvalid(nil, nil))
}
