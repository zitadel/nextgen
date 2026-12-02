package flow_definitions

import (
	"embed"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

//go:embed examples/*/flow-definition.json
var exampleFlowDefinitions embed.FS

// exampleUserSchema covers every field referenced by examples/01..06 plus the
// default flow definition. Kept inline so the round-trip test does not depend
// on whatever the project's currently-shipped default schema looks like.
var exampleUserSchema = []byte(`{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://example.com/schemas/flow-engine-examples-user.json",
  "type": "object",
  "x-identifier": "email",
  "required": ["email"],
  "x-auth-methods": {
    "password": { "enabled": true },
    "passkey":  { "enabled": true }
  },
  "properties": {
    "email":       { "type": "string", "format": "email", "x-unique": "project" },
    "name":        { "type": "string" },
    "givenName":   { "type": "string" },
    "familyName":  { "type": "string" },
    "phoneNumber": { "type": "string" },
    "dateOfBirth": { "type": "string", "format": "date" }
  }
}`)

// TestExampleFlowDefinitions exercises every shipped example flow definition
// JSON end-to-end: substitution → API request decode + Validate → domain
// conversion + NewFlowDefinition → ValidateFlowDefinition against a user
// schema with every field the examples reference.
//
// Catches silent drift between the documented examples and what the engine
// will accept.
func TestExampleFlowDefinitions(t *testing.T) {
	t.Parallel()

	var userSchema jsonschema.Schema
	require.NoError(t, json.Unmarshal(exampleUserSchema, &userSchema))

	const projectID = "proj_example_round_trip"

	examples := []struct {
		name string
		path string
	}{
		{"01-password-login", "examples/01-password-login/flow-definition.json"},
		{"02-password-register", "examples/02-password-register/flow-definition.json"},
		{"03-passkey-login", "examples/03-passkey-login/flow-definition.json"},
		{"04-passkey-register", "examples/04-passkey-register/flow-definition.json"},
		{"05-combined-login-register", "examples/05-combined-login-register/flow-definition.json"},
		{"06-combined-password-passkey", "examples/06-combined-password-passkey/flow-definition.json"},
	}

	for _, ex := range examples {
		t.Run(ex.name, func(t *testing.T) {
			t.Parallel()

			raw, err := exampleFlowDefinitions.ReadFile(ex.path)
			require.NoError(t, err)

			content := string(raw)
			content = strings.ReplaceAll(content, "${PROJECT_ID}", projectID)

			req := &api.CreateFlowDefinitionRequest{}
			require.NoError(t, req.UnmarshalJSON([]byte(content)), "decode")
			require.NoError(t, req.Validate(), "api validate")

			purposes, err := domain.FlowDefinitionPurposesFromStrings(req.FlowDefinition.GetPurposes())
			require.NoError(t, err)

			steps, err := StepsFromAPI(req.FlowDefinition.GetSteps())
			require.NoError(t, err)

			schemaURI := url.URL(req.GetSchemaURI().Value)
			userSchemaRef := req.FlowDefinition.GetUserSchema()

			flowDef, err := domain.NewFlowDefinition(
				"",
				projectID,
				req.FlowDefinition.GetName(),
				schemaURI.String(),
				userSchemaRef,
				purposes,
				AudienceFromAPI(req.FlowDefinition.GetAudience()),
				steps,
			)
			require.NoError(t, err, "domain NewFlowDefinition")

			_, err = domain.ValidateFlowDefinition(&userSchema, *flowDef)
			require.NoError(t, err, "ValidateFlowDefinition")
		})
	}
}

// TestPresetFlowDefinitions maps every preset the CLI's setup offers through
// the default flow's loader and validates it against the preset's own schema.
func TestPresetFlowDefinitions(t *testing.T) {
	t.Parallel()

	// The presets live in the configdefaults module, which does not embed them,
	// so they are read from disk relative to this package.
	// TODO: embed presets/ in configdefaults and read them through it.
	const presets = "../../../../../../packages/config/defaults/presets"
	flows, err := filepath.Glob(filepath.Join(presets, "*", "login.json"))
	require.NoError(t, err)
	require.NotEmpty(t, flows, "no presets under %s", presets)

	for _, flowPath := range flows {
		preset := filepath.Base(filepath.Dir(flowPath))
		t.Run(preset, func(t *testing.T) {
			t.Parallel()

			document, err := os.ReadFile(flowPath)
			require.NoError(t, err)
			definition, err := fromDocument(document, "https://example.com", "proj_preset_round_trip")
			require.NoError(t, err)

			rawSchema, err := os.ReadFile(filepath.Join(filepath.Dir(flowPath), "human-user.json"))
			require.NoError(t, err)
			var userSchema jsonschema.Schema
			require.NoError(t, json.Unmarshal(rawSchema, &userSchema))

			_, err = domain.ValidateFlowDefinition(&userSchema, *definition)
			require.NoError(t, err)
		})
	}
}

// TestShippedFlowsUnderMFA deploys the shipped flows with mfa: true: the
// passkey-first preset passes, the default login flow has no passkey action
// under login and is refused.
func TestShippedFlowsUnderMFA(t *testing.T) {
	t.Parallel()

	const defaults = "../../../../../../packages/config/defaults"
	policies := []*domain.Policy{
		{RevisionID: "polrev_1", Operation: domain.PolicyOperationAttemptHandOff, Config: []byte(`{"mfa": true}`)},
		{RevisionID: "polrev_2", Operation: domain.PolicyOperationFactorEnroll, Config: []byte(`{"first_enrollment": "none"}`)},
	}
	release := func(t *testing.T, flowPath, schemaPath string) error {
		t.Helper()
		document, err := os.ReadFile(filepath.Join(defaults, flowPath))
		require.NoError(t, err)
		definition, err := fromDocument(document, "https://example.com", "proj_mfa_round_trip")
		require.NoError(t, err)
		definition.ID = "flowdef_1"
		schema, err := os.ReadFile(filepath.Join(defaults, schemaPath))
		require.NoError(t, err)
		return domain.ValidateRelease(domain.ReleaseContent{
			Policies:        policies,
			Schemas:         []*domain.JSONSchema{{URL: "sch_1", ObjectType: new(definition.UserSchema), Schema: schema}},
			FlowDefinitions: []*domain.FlowDefinition{definition},
		})
	}

	t.Run("row 12: the passkey-first preset is accepted", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, release(t, "presets/passkey-first/login.json", "presets/passkey-first/human-user.json"))
	})
	t.Run("row 13: the default login flow is refused", func(t *testing.T) {
		t.Parallel()
		err := release(t, "default-login.json", "default-human-user.json")
		require.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
		domErr, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		require.Equal(t, "flow_definition default-login: invalid", domErr.Message)
		details, ok := domErr.Details.(string)
		require.True(t, ok, "details is a sentence: %v", domErr.Details)
		require.Contains(t, details, "kind passkey to a step the login purpose reaches")
	})
}

// TestDefaultLoginFlowDefinition verifies the default-login flow the server
// embeds and installs into every new project survives the same round-trip.
func TestDefaultLoginFlowDefinition(t *testing.T) {
	t.Parallel()

	var userSchema jsonschema.Schema
	require.NoError(t, json.Unmarshal(exampleUserSchema, &userSchema))

	defs, err := DefaultLoginFlowDefinitions("https://example.com", "proj_default_round_trip")
	require.NoError(t, err)
	require.Len(t, defs, 1)

	_, err = domain.ValidateFlowDefinition(&userSchema, *defs[0])
	require.NoError(t, err)

	// Regression guard for #1084: StepsFromAPI must preserve each
	// transition's purpose through embedded default-flow seeding, or the
	// Sign Up / Sign In navigations lose their re-purposing and the engine
	// desyncs.
	var identifierStep, registerStep *domain.FlowDefinitionStep
	for i, step := range defs[0].Steps {
		switch step.Name {
		case "identifier":
			identifierStep = &defs[0].Steps[i]
		case "register":
			registerStep = &defs[0].Steps[i]
		}
	}
	require.NotNil(t, identifierStep, "default-login.json must have an identifier step")
	require.NotNil(t, registerStep, "default-login.json must have a register step")

	require.NotNil(t, identifierStep.Transitions["register"].Purpose, "identifier->register transition must preserve purpose")
	require.Equal(t, domain.FlowDefinitionPurposeRegister, *identifierStep.Transitions["register"].Purpose)

	require.NotNil(t, registerStep.Transitions["sign_in"].Purpose, "register->sign_in transition must preserve purpose")
	require.Equal(t, domain.FlowDefinitionPurposeLogin, *registerStep.Transitions["sign_in"].Purpose)
}
