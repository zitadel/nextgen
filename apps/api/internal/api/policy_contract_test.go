package api

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

const policySpecDir = "../../api/openapi/endpoints/policies"

// policyUnion is a oneOf keyed on `operation`, as the publish request and the
// policy response both are.
type policyUnion struct {
	Discriminator struct {
		PropertyName string            `yaml:"propertyName"`
		Mapping      map[string]string `yaml:"mapping"`
	} `yaml:"discriminator"`
}

// policyBranch is one policy's branch of a union.
type policyBranch struct {
	Properties struct {
		Policy struct {
			Ref string `yaml:"$ref"`
		} `yaml:"policy"`
		Config struct {
			Ref string `yaml:"$ref"`
		} `yaml:"config"`
	} `yaml:"properties"`
}

// policyConfig is a policy's typed config.
type policyConfig struct {
	AdditionalProperties *bool `yaml:"additionalProperties"`
	Properties           map[string]struct {
		Type     string   `yaml:"type"`
		Minimum  *int64   `yaml:"minimum"`
		Maximum  *int64   `yaml:"maximum"`
		Enum     []string `yaml:"enum"`
		MaxItems *int64   `yaml:"maxItems"`
		// UniqueItems and Items describe a list setting.
		UniqueItems bool `yaml:"uniqueItems"`
		Items       struct {
			Type      string `yaml:"type"`
			MinLength *int64 `yaml:"minLength"`
			MaxLength *int64 `yaml:"maxLength"`
			Pattern   string `yaml:"pattern"`
		} `yaml:"items"`
	} `yaml:"properties"`
}

func readPolicySpec[T any](t *testing.T, name string) T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(policySpecDir, name))
	require.NoError(t, err)
	var doc T
	require.NoError(t, yaml.Unmarshal(raw, &doc), name)
	return doc
}

// The publish request types each policy's config, and the template checks
// it again, so the two must agree: a setting the spec offers and the template
// lacks fails every publish that uses it, and one the template has and the
// spec lacks cannot be set. This pins both unions, the publish request and
// the policy response, to the catalogued policies, and each policy's
// typed config to exactly the template's settings, with the same types,
// bounds and values.
func TestPolicySpec_MatchesTemplates(t *testing.T) {
	engine, err := policy.New()
	require.NoError(t, err)

	for _, union := range []string{"publish-policy-request.yaml", "policy.yaml"} {
		t.Run(union, func(t *testing.T) {
			doc := readPolicySpec[policyUnion](t, union)
			require.Equal(t, "policy", doc.Discriminator.PropertyName)
			require.Equal(t, engine.Names(), slices.Sorted(maps.Keys(doc.Discriminator.Mapping)),
				"the union and the catalog list different policies")

			for name, file := range doc.Discriminator.Mapping {
				t.Run(name, func(t *testing.T) {
					template, err := engine.Template(name)
					require.NoError(t, err)

					branch := readPolicySpec[policyBranch](t, file)
					assert.Equal(t, []string{name}, readPolicySpec[struct {
						Enum []string `yaml:"enum"`
					}](t, branch.Properties.Policy.Ref).Enum)
					require.NotEmpty(t, branch.Properties.Config.Ref, "%s has no typed config", file)

					config := readPolicySpec[policyConfig](t, branch.Properties.Config.Ref)
					require.NotNil(t, config.AdditionalProperties, "the config must state additionalProperties")
					assert.False(t, *config.AdditionalProperties, "the config must refuse settings the template lacks")
					require.Equal(t, slices.Sorted(maps.Keys(template.Config)), slices.Sorted(maps.Keys(config.Properties)),
						"the spec's settings differ from the template's")
					for name, setting := range template.Config {
						property := config.Properties[name]
						assert.Equal(t, string(setting.Type), property.Type, "%s: type", name)
						assert.Equal(t, setting.Minimum, property.Minimum, "%s: minimum", name)
						assert.Equal(t, setting.Maximum, property.Maximum, "%s: maximum", name)
						assert.Equal(t, setting.Enum, property.Enum, "%s: enum", name)
						// A list setting holds distinct, non-empty strings
						// within the template's two bounds.
						assert.Equal(t, setting.MaxItems, property.MaxItems, "%s: max_items", name)
						assert.Equal(t, setting.MaxLength, property.Items.MaxLength, "%s: max_length", name)
						if setting.Type == policy.SettingTypeArray {
							assert.True(t, property.UniqueItems, "%s: the template refuses a repeated entry", name)
							assert.Equal(t, "string", property.Items.Type, "%s: entries are strings", name)
							if assert.NotNil(t, property.Items.MinLength, "%s: the template refuses an empty entry", name) {
								assert.EqualValues(t, 1, *property.Items.MinLength, "%s: the template refuses an empty entry", name)
							}
						}
					}
				})
			}
		})
	}
}

// The spec says what an entry of the admitted hosts must look like, and the
// template's config rule checks it again for every other way a policy
// arrives (a release build, the platform's own settings), so the two must
// hold the same pattern.
func TestPolicySpec_ClientAdmitHostsMatchTheTemplate(t *testing.T) {
	engine, err := policy.New()
	require.NoError(t, err)
	template, err := engine.Template("client_admission")
	require.NoError(t, err)

	config := readPolicySpec[policyConfig](t, "client-admit-config.yaml")
	pattern := config.Properties["document_hosts"].Items.Pattern
	require.NotEmpty(t, pattern)
	require.Len(t, template.ConfigRules, 1)
	assert.Contains(t, template.ConfigRules[0].Expression, "h.matches('"+pattern+"')")
}

// A sign-up dry run names the challenge it solved, which can only be one the
// server issues: the challenges the template's `challenge` setting offers.
func TestPolicySpec_SolvedChallengesMatchTheTemplate(t *testing.T) {
	engine, err := policy.New()
	require.NoError(t, err)
	template, err := engine.Template("sign_up")
	require.NoError(t, err)

	input := readPolicySpec[policyConfig](t, "evaluate/user-create-evaluate-input.yaml")
	assert.Equal(t, template.Config["challenge"].Enum, input.Properties["solved_challenge"].Enum)
}

// An authentication dry run names its operation, which can only be one the
// template lists: the gate refuses any other as a server fault.
func TestPolicySpec_AuthenticationOperationsMatchTheTemplate(t *testing.T) {
	engine, err := policy.New()
	require.NoError(t, err)
	template, err := engine.Template("authentication")
	require.NoError(t, err)

	operation := readPolicySpec[struct {
		Enum []string `yaml:"enum"`
	}](t, "evaluate/authentication-evaluate-operation.yaml")
	assert.ElementsMatch(t, slices.Collect(maps.Keys(template.Operations)), operation.Enum)
}

func TestFromAPICompletedFactors(t *testing.T) {
	passkey := func(userVerified bool) api.CompletedFactor {
		return api.CompletedFactor{Method: api.FactorMethodPasskey, Payload: api.NewOptCompletedFactorPayload(api.CompletedFactorPayload{
			Type:                 api.PasskeyFactorPayloadCompletedFactorPayload,
			PasskeyFactorPayload: api.PasskeyFactorPayload{UserVerified: userVerified},
		})}
	}
	checks, err := fromAPICompletedFactors([]api.CompletedFactor{
		{Method: api.FactorMethodIdentifier},
		{Method: api.FactorMethodPassword},
		{Method: api.FactorMethodSSO},
		passkey(true),
		passkey(false),
		// With the payloads an attempt renders.
		{Method: api.FactorMethodIdentifier, Payload: api.NewOptCompletedFactorPayload(api.CompletedFactorPayload{Type: api.IdentifierFactorPayloadCompletedFactorPayload})},
		{Method: api.FactorMethodPassword, Payload: api.NewOptCompletedFactorPayload(api.CompletedFactorPayload{Type: api.PasswordFactorPayloadCompletedFactorPayload})},
	})
	require.NoError(t, err)
	assert.Equal(t, []domain.AuthCheck{
		&domain.AuthFactorUser{},
		&domain.AuthFactorPassword{},
		&domain.AuthFactorSSO{},
		&domain.AuthFactorPasskey{UserVerified: true},
		&domain.AuthFactorPasskey{},
		&domain.AuthFactorUser{},
		&domain.AuthFactorPassword{},
	}, checks)

	for name, tc := range map[string]struct {
		factor  api.CompletedFactor
		message string
	}{
		"a passkey without a payload": {
			factor:  api.CompletedFactor{Method: api.FactorMethodPasskey},
			message: "facts.completed_factors[0]: a passkey check needs a payload",
		},
		"a payload of another method": {
			factor:  api.CompletedFactor{Method: api.FactorMethodPassword, Payload: passkey(true).Payload},
			message: `facts.completed_factors[0]: payload.method "passkey" differs from method "password"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := fromAPICompletedFactors([]api.CompletedFactor{tc.factor})
			require.ErrorIs(t, err, domain.ErrRequestInvalid())
			assert.ErrorContains(t, err, tc.message)
		})
	}
}
