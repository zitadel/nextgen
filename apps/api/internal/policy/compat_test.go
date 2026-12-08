package policy_test

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"cel.dev/cel-go/cel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/policy"
)

// normalizedExpression parses a CEL expression and prints it back, so
// whitespace and redundant parentheses do not count as a change. Macro calls
// are tracked, so an expression with one (`all`, `exists`) prints back as it
// was written.
func normalizedExpression(t *testing.T, expr string) string {
	t.Helper()
	env, err := cel.NewEnv(cel.EnableMacroCallTracking())
	require.NoError(t, err)
	parsed, iss := env.Parse(expr)
	require.NoError(t, iss.Err(), expr)
	out, err := cel.AstToString(parsed)
	require.NoError(t, err, expr)
	return out
}

func TestNormalizedExpression(t *testing.T) {
	assert.Equal(t,
		normalizedExpression(t, "config.min_length <= config.max_length"),
		normalizedExpression(t, "(config.min_length)  <=\n config.max_length"))
	assert.NotEqual(t,
		normalizedExpression(t, "config.min_length <= config.max_length"),
		normalizedExpression(t, "config.min_length < config.max_length"))
	assert.Equal(t,
		normalizedExpression(t, "config.hosts.all(h, h.matches('^[a-z]+$'))"),
		normalizedExpression(t, "config.hosts.all( h,  (h.matches('^[a-z]+$')) )"))
	assert.NotEqual(t,
		normalizedExpression(t, "config.hosts.all(h, h.matches('^[a-z]+$'))"),
		normalizedExpression(t, "config.hosts.all(h, h.matches('^[a-z0-9]+$'))"))
}

// compatRecord is what stored instances may depend on, per policy.
type compatRecord struct {
	Operations  map[string][]string       `json:"operations"`
	Settings    map[string]policy.Setting `json:"settings"`
	ConfigRules map[string]string         `json:"config_rules"`
}

// TestTemplates_StayCompatible guards stored instances across server
// upgrades. An instance is validated when it is published and bound again
// whenever it is resolved, so a template that removes a setting, changes its
// type, narrows its bounds, drops a value from its enum, lets an array hold
// less, or adds or changes a config rule would turn an instance that was
// valid into one that fails every evaluation of its policy.
//
// testdata/settings_compat.json records the settings an instance may hold and
// the config rules it was checked against, and must equal the templates, so
// every template change shows up as a change to the record. A template that
// rejects more than the record fails here. A test cannot see history, so a
// change that narrows the template and shrinks the record together passes:
// a record diff that narrows a bound, removes or retypes a setting, or adds
// or changes a config rule is the review signal that stored instances need a
// migration first.
func TestTemplates_StayCompatible(t *testing.T) {
	data, err := os.ReadFile("testdata/settings_compat.json")
	require.NoError(t, err)
	var recorded map[string]compatRecord
	require.NoError(t, json.Unmarshal(data, &recorded))

	e, err := policy.New()
	require.NoError(t, err)

	for pol, record := range recorded {
		tpl, err := e.Template(pol)
		require.NoError(t, err, "policy %q was removed", pol)
		for name, was := range record.Settings {
			now, ok := tpl.Config[name]
			if !assert.True(t, ok, "%s: setting %q was removed", pol, name) {
				continue
			}
			assert.Equal(t, was.Type, now.Type, "%s: setting %q changed type", pol, name)
			if was.Minimum == nil {
				assert.Nil(t, now.Minimum, "%s: setting %q gained a minimum", pol, name)
			} else if now.Minimum != nil {
				assert.LessOrEqual(t, *now.Minimum, *was.Minimum, "%s: minimum of %q was raised", pol, name)
			}
			if was.Maximum == nil {
				assert.Nil(t, now.Maximum, "%s: setting %q gained a maximum", pol, name)
			} else if now.Maximum != nil {
				assert.GreaterOrEqual(t, *now.Maximum, *was.Maximum, "%s: maximum of %q was lowered", pol, name)
			}
			for _, value := range was.Enum {
				assert.Contains(t, now.Enum, value, "%s: value %q of %q was removed", pol, value, name)
			}
			// An array that held more entries, or longer ones, than the
			// template now takes no longer binds.
			if was.MaxItems != nil && assert.NotNil(t, now.MaxItems, "%s: setting %q lost max_items", pol, name) {
				assert.GreaterOrEqual(t, *now.MaxItems, *was.MaxItems, "%s: max_items of %q was lowered", pol, name)
			}
			if was.MaxLength != nil && assert.NotNil(t, now.MaxLength, "%s: setting %q lost max_length", pol, name) {
				assert.GreaterOrEqual(t, *now.MaxLength, *was.MaxLength, "%s: max_length of %q was lowered", pol, name)
			}
		}
		for _, rule := range tpl.ConfigRules {
			was, ok := record.ConfigRules[rule.Name]
			if assert.True(t, ok, "%s: config rule %q is new and may reject stored instances", pol, rule.Name) {
				assert.Equal(t, normalizedExpression(t, was), normalizedExpression(t, rule.Expression),
					"%s: config rule %q changed and may reject stored instances", pol, rule.Name)
			}
		}
	}

	// The record must also be current: a widening, a new setting or a
	// dropped config rule updates it in the same change. Otherwise the
	// baseline falls behind what stored instances hold, and a later
	// narrowing (6 back to 5 after an unrecorded widening from 4 to 6) or a
	// re-added rule passes the checks above.
	assert.ElementsMatch(t, e.Names(), slices.Collect(maps.Keys(recorded)), "policies differ from testdata/settings_compat.json")
	for _, pol := range e.Names() {
		tpl, err := e.Template(pol)
		require.NoError(t, err)
		record := recorded[pol]
		// A rule added to an operation's list starts to deny requests that
		// stored instances let through, so every change to a list shows up
		// as a change to the record.
		assert.Equal(t, tpl.Operations, record.Operations, "%s: operations differ from testdata/settings_compat.json", pol)
		assert.Equal(t, tpl.Config, record.Settings, "%s: settings differ from testdata/settings_compat.json", pol)
		// The loop above checks that every template rule is recorded
		// unchanged, so equal counts also catch a rule dropped from the
		// template.
		assert.Len(t, record.ConfigRules, len(tpl.ConfigRules), "%s: config rules differ from testdata/settings_compat.json", pol)
	}
}
