package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitCellSecret(t *testing.T) {
	for _, tc := range []struct {
		in, project, jwe string
		ok               bool
	}{
		{"zsk_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e", "proj_01M97AR369CZ7DE2926434HH4H", "eyJhbGc.a_b.c.d.e", true},
		{"zsk_proj_1.", "", "zsk_proj_1.", false},
		{"zsk_proj_1", "", "zsk_proj_1", false},
		{"zsk_proj_a/b.x", "", "zsk_proj_a/b.x", false},
		// A secret names its project, never a cell.
		{"zsk_eu1_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e", "", "zsk_eu1_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e", false},
		{"zsk_eu1_eyJhbGc.a_b.c.d.e", "", "zsk_eu1_eyJhbGc.a_b.c.d.e", false},
		{"zsk_api_proj_a.b.c.d.e", "", "zsk_api_proj_a.b.c.d.e", false},
		{"eyJhbGc.a.b.c.d", "", "eyJhbGc.a.b.c.d", false},
		{"zpat_abc", "", "zpat_abc", false},
	} {
		s, ok := SplitCellSecret(tc.in)
		assert.Equal(t, tc.ok, ok, tc.in)
		assert.Equal(t, tc.project, s.Project, tc.in)
		assert.Equal(t, tc.jwe, s.JWE, tc.in)
	}
}

func TestValidCellSecretProject(t *testing.T) {
	assert.True(t, ValidCellSecretProject("proj_01M97AR369CZ7DE2926434HH4H"))
	assert.True(t, ValidCellSecretProject("proj_eu1_01M97AR369CZ7DE2926434HH4H"))
	assert.False(t, ValidCellSecretProject("proj_"))
	assert.False(t, ValidCellSecretProject("team_01M97"))
	assert.False(t, ValidCellSecretProject("proj_a.b"))
	assert.False(t, ValidCellSecretProject("eyJhbGciOiJ"))
}
