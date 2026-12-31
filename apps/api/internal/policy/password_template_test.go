package policy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

const passwordSet = "password"

func passwordInstance(t *testing.T, config string) *policy.Instance {
	t.Helper()
	inst, err := policy.ParseInstance([]byte(`{"kind":"policy","policy":"password","config":` + config + `}`))
	require.NoError(t, err)
	return inst
}

func passwordContext(length int, historyMatches ...bool) map[string]any {
	if historyMatches == nil {
		historyMatches = []bool{}
	}
	return map[string]any{
		"candidate":       map[string]any{"length": length},
		"self_service":    true,
		"history_matches": historyMatches,
	}
}

func TestEmbeddedCatalog(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)
	assert.Equal(t, []string{authentication, clientAdmit, factorEnrollment, passwordSet, userCreate}, e.Names())
}

// The template's bounds are the server's technical limits. Raising one in the
// domain without the template, or the other way round, would let a policy
// ask for something the server does not do.
func TestPasswordTemplate_BoundsMatchDomain(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)
	tpl, err := e.Template(passwordSet)
	require.NoError(t, err)

	require.NotNil(t, tpl.Config["max_length"].Maximum)
	assert.EqualValues(t, domain.MaxPasswordLength, *tpl.Config["max_length"].Maximum)

	// A minimum has to leave room for a password every hashing method takes.
	bcrypt, err := (&crypto.HashConfig{
		Hasher: crypto.HasherConfig{Algorithm: crypto.HashNameBcrypt, Params: map[string]any{"cost": 4}},
	}).NewHasher()
	require.NoError(t, err)
	require.NotNil(t, tpl.Config["min_length"].Maximum)
	assert.LessOrEqual(t, *tpl.Config["min_length"].Maximum, int64(bcrypt.PasswordByteLimit()))

	// history_depth counts the current password; UserPasswordHistoryDepth
	// counts the previous ones storage returns, without the current one. The
	// gate reads the current password plus those, so the template may ask
	// for at most one more than the constant.
	require.NotNil(t, tpl.Config["history_depth"].Maximum)
	assert.LessOrEqual(t, *tpl.Config["history_depth"].Maximum, int64(domain.UserPasswordHistoryDepth)+1)
}

func TestPasswordSet_Evaluate(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)

	tests := []struct {
		name           string
		config         string // nil instance when empty
		context        map[string]any
		wantViolations map[string]any
	}{
		{
			name:    "no instance enforces nothing and needs no context",
			context: nil,
		},
		{
			name:    "empty config enforces nothing",
			config:  `{}`,
			context: nil,
		},
		{
			name:           "too short",
			config:         `{"min_length":12}`,
			context:        passwordContext(11),
			wantViolations: map[string]any{"min_length": int64(12)},
		},
		{
			name:    "exactly the minimum",
			config:  `{"min_length":12}`,
			context: passwordContext(12),
		},
		{
			name:    "minimum alone does not cap the length",
			config:  `{"min_length":12}`,
			context: passwordContext(500),
		},
		{
			name:    "history off needs no history matches",
			config:  `{"min_length":1}`,
			context: map[string]any{"candidate": map[string]any{"length": 10}},
		},
		{
			name:           "too long",
			config:         `{"max_length":32}`,
			context:        passwordContext(33),
			wantViolations: map[string]any{"max_length": int64(32)},
		},
		{
			name:    "history off ignores matches",
			config:  `{"min_length":1}`,
			context: passwordContext(10, true),
		},
		{
			name:           "matches a kept password",
			config:         `{"history_depth":4}`,
			context:        passwordContext(10, false, true),
			wantViolations: map[string]any{"history_depth": int64(4)},
		},
		{
			name:    "history is ignored unless the user sets their own password",
			config:  `{"history_depth":4}`,
			context: map[string]any{"candidate": map[string]any{"length": 10}, "self_service": false, "history_matches": []bool{}},
		},
		{
			name:    "no kept password matches",
			config:  `{"history_depth":4}`,
			context: passwordContext(10, false, false, false, false),
		},
		{
			name:    "only the newest depth entries count",
			config:  `{"history_depth":2}`,
			context: passwordContext(10, false, false, true, true),
		},
		{
			name:           "a match within the depth denies when more entries are sent",
			config:         `{"history_depth":2}`,
			context:        passwordContext(10, false, true, false),
			wantViolations: map[string]any{"history_depth": int64(2)},
		},
		{
			name:           "every active rule reports, no short-circuit",
			config:         `{"min_length":12,"max_length":32,"history_depth":4}`,
			context:        passwordContext(3, true),
			wantViolations: map[string]any{"min_length": int64(12), "history_depth": int64(4)},
		},
		{
			name:   "json-decoded context values are accepted",
			config: `{"min_length":12}`,
			context: map[string]any{
				"candidate":       map[string]any{"length": float64(16)},
				"self_service":    true,
				"history_matches": []any{false},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var inst *policy.Instance
			if tt.config != "" {
				inst = passwordInstance(t, tt.config)
			}
			b, err := e.Bind(t.Context(), passwordSet, inst)
			require.NoError(t, err)
			d, err := b.Evaluate(t.Context(), tt.context)
			require.NoError(t, err)
			assert.Equal(t, tt.wantViolations == nil, d.Allow)
			assert.Equal(t, tt.wantViolations, d.Violations)
		})
	}
}

func TestPasswordSet_Constraints(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)

	none, err := e.Bind(t.Context(), passwordSet, nil)
	require.NoError(t, err)
	noneConstraints, err := none.Constraints()
	require.NoError(t, err)
	assert.Empty(t, noneConstraints.Rules)
	assert.False(t, mustActive(t, none, "history_depth"))

	b, err := e.Bind(t.Context(), passwordSet, passwordInstance(t, `{"min_length":12,"history_depth":4}`))
	require.NoError(t, err)
	got, err := b.Constraints()
	require.NoError(t, err)
	assert.Equal(t, policy.Constraints{
		Name:  passwordSet,
		Rules: map[string]any{"min_length": int64(12), "history_depth": int64(4)},
	}, got)
	assert.True(t, mustActive(t, b, "history_depth"))
}

func TestPasswordSet_ValidateInstance(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)

	valid := []string{
		`{}`,
		`{"min_length":1}`,
		`{"min_length":64,"max_length":200}`,
		`{"min_length":12,"max_length":32,"history_depth":4}`,
		`{"max_length":8}`,
	}
	for _, config := range valid {
		t.Run("valid "+config, func(t *testing.T) {
			require.NoError(t, e.ValidateInstance(t.Context(), passwordInstance(t, config)))
		})
	}

	invalid := map[string]string{
		"unknown setting":           `{"min_lenght":12}`,
		"min below the bound":       `{"min_length":0}`,
		"min above the bound":       `{"min_length":65}`,
		"max above the domain cap":  `{"max_length":201}`,
		"history above the cap":     `{"history_depth":5}`,
		"history zero":              `{"history_depth":0}`,
		"not an integer":            `{"min_length":"12"}`,
		"fractional":                `{"min_length":12.5}`,
		"min above max":             `{"min_length":20,"max_length":10}`,
		"several problems reported": `{"min_length":0,"max_length":999}`,
	}
	for name, config := range invalid {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, e.ValidateInstance(t.Context(), passwordInstance(t, config)), policy.ErrInvalidInstance)
		})
	}

	err = e.ValidateInstance(t.Context(), passwordInstance(t, `{"min_length":0,"max_length":999}`))
	assert.ErrorContains(t, err, `"min_length"`)
	assert.ErrorContains(t, err, `"max_length"`)
}

// Every violation is reported at once, typed, so the API can list them: the
// settings by name, then the config rules with the settings they read. A rule
// whose settings are themselves invalid is not evaluated.
func TestPasswordSet_Violations(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)

	err = e.ValidateInstance(t.Context(), passwordInstance(t, `{"min_length":30,"max_length":10,"history_depth":9,"min_lenght":1}`))
	require.ErrorIs(t, err, policy.ErrInvalidInstance)
	violations := policy.Violations(err)
	require.Len(t, violations, 3)
	assert.Equal(t, "history_depth", violations[0].Setting)
	assert.Equal(t, "min_lenght", violations[1].Setting)
	assert.Equal(t, policy.Violation{
		ConfigRule: "min_length_not_above_max_length",
		Settings:   []string{"max_length", "min_length"},
		Reason:     `config rule "min_length_not_above_max_length" does not hold`,
	}, violations[2])

	err = e.ValidateInstance(t.Context(), passwordInstance(t, `{"min_length":0,"max_length":10}`))
	violations = policy.Violations(err)
	require.Len(t, violations, 1, "the rule does not run while min_length is out of bounds")
	assert.Equal(t, "min_length", violations[0].Setting)

	assert.Nil(t, policy.Violations(e.ValidateInstance(t.Context(), nil)), "a missing instance names no setting or rule")
}

func TestBound_Settings(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)
	b, err := e.Bind(t.Context(), passwordSet, passwordInstance(t, `{"min_length":12.0,"history_depth":4}`))
	require.NoError(t, err)

	got := b.Settings()
	assert.Equal(t, map[string]any{"min_length": int64(12), "history_depth": int64(4)}, got)
	got["min_length"] = int64(1)
	assert.Equal(t, int64(12), b.Settings()["min_length"], "Settings returns a copy")

	var zero policy.Bound
	assert.Nil(t, zero.Settings())
}
