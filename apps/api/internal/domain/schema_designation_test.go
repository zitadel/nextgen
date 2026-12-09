package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIdentifierChanged(t *testing.T) {
	t.Parallel()
	byEmail := []byte(`{"x-identifier":"email"}`)
	byUsername := []byte(`{"x-identifier":"login.username"}`)
	none := []byte(`{}`)
	user := AttributesFromMap(map[string]any{"email": "a@example.com", "name": "A", "login": map[string]any{"username": "a"}})

	tests := []struct {
		name            string
		current, target []byte
		patched         map[string]any
		want            bool
	}{
		{name: "another value of the identifier", current: byEmail, target: byEmail, patched: map[string]any{"email": "b@example.com", "name": "A"}, want: true},
		{name: "the identifier removed", current: byEmail, target: byEmail, patched: map[string]any{"name": "A"}, want: true},
		{name: "another attribute only", current: byEmail, target: byEmail, patched: map[string]any{"email": "a@example.com", "name": "B"}},
		{name: "a nested identifier changed", current: byUsername, target: byUsername, patched: map[string]any{"login": map[string]any{"username": "b"}}, want: true},
		{name: "a nested identifier kept", current: byUsername, target: byUsername, patched: map[string]any{"login": map[string]any{"username": "a"}, "name": "B"}},
		{name: "a schema that designates another property", current: byEmail, target: byUsername, patched: map[string]any{"email": "a@example.com", "login": map[string]any{"username": "a"}}, want: true},
		{name: "a schema that designates none", current: byEmail, target: none, patched: map[string]any{"email": "a@example.com"}, want: true},
		{name: "no designation before or after", current: none, target: none, patched: map[string]any{"email": "b@example.com"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, IdentifierChanged(tt.current, tt.target, user, AttributesFromMap(tt.patched)))
		})
	}
}
