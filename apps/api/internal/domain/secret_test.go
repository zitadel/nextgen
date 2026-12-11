package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const secretCanary = "csec_canary-plain-secret"

// The plain text leaves the type through Reveal only: every way a value can be
// printed prints Redacted, also from an unexported field fmt cannot call into.
func TestSecret_NeverPrintsItsValue(t *testing.T) {
	t.Parallel()
	s := NewSecret(secretCanary)
	type holder struct {
		Secret Secret
		Ptr    *Secret
		hidden Secret
	}
	hold := holder{Secret: s, Ptr: &s, hidden: s}

	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("text", slog.Any("secret", s), slog.Any("holder", hold))
	slog.New(slog.NewTextHandler(&logged, nil)).Info("text", "secret", s, "holder", hold)
	marshaled, err := json.Marshal(hold)
	require.NoError(t, err)

	for name, out := range map[string]string{
		"%v":            fmt.Sprintf("%v", s),
		"%s":            fmt.Sprintf("%s", s),
		"%q":            fmt.Sprintf("%q", s),
		"%x":            fmt.Sprintf("%x", s),
		"%+v of struct": fmt.Sprintf("%+v", hold),
		"%#v of struct": fmt.Sprintf("%#v", hold),
		"String":        s.String(),
		"error":         fmt.Errorf("failed with %v", s).Error(),
		"slog":          logged.String(),
		"json":          string(marshaled),
	} {
		assert.NotContains(t, out, "canary", name)
		assert.Contains(t, out, Redacted, name)
	}
}

func TestSecret_Reveal(t *testing.T) {
	t.Parallel()
	assert.Equal(t, secretCanary, NewSecret(secretCanary).Reveal())
	assert.Empty(t, Secret{}.Reveal())
}

// A missing secret prints empty, so a log line still tells it from a present
// one, and the empty string is no secret.
func TestSecret_Zero(t *testing.T) {
	t.Parallel()
	var s Secret
	assert.True(t, s.IsZero())
	assert.True(t, NewSecret("").IsZero())
	assert.Empty(t, s.String())
	assert.Empty(t, fmt.Sprint(s))
	assert.True(t, s.Hash().IsZero(), "no secret hashes to no hash")
}

func TestSecret_Equal(t *testing.T) {
	t.Parallel()
	assert.True(t, NewSecret("a").Equal(NewSecret("a")))
	assert.False(t, NewSecret("a").Equal(NewSecret("b")))
	assert.False(t, Secret{}.Equal(Secret{}), "a missing secret matches nothing")
	assert.False(t, NewSecret("a").Equal(Secret{}))
	// Tests and mocks compare by reflect.DeepEqual, which follows the pointer.
	assert.Equal(t, NewSecret("a"), NewSecret("a"))
}

func TestSecret_Hash(t *testing.T) {
	t.Parallel()
	assert.True(t, NewSecret(secretCanary).Hash().Matches(secretCanary))
	assert.True(t, NewSecret(secretCanary).Hash().Equal(HashOf(secretCanary)))
}
