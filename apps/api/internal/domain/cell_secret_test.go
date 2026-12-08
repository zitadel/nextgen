package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitCellSecret(t *testing.T) {
	for _, tc := range []struct {
		in, cell, project, jwe string
		ok                     bool
	}{
		// A secret names its project, not its cell.
		{"zsk_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e", "", "proj_01M97AR369CZ7DE2926434HH4H", "eyJhbGc.a_b.c.d.e", true},
		{"zsk_proj_1.", "", "", "zsk_proj_1.", false},
		{"zsk_proj_1", "", "", "zsk_proj_1", false},
		{"zsk_proj_a/b.x", "", "", "zsk_proj_a/b.x", false},
		// Older POC secrets named their cell.
		{"zsk_eu1_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e", "eu1", "proj_01M97AR369CZ7DE2926434HH4H", "eyJhbGc.a_b.c.d.e", true},
		// The first POC secrets carried no project.
		{"zsk_eu1_eyJhbGc.a_b.c.d.e", "eu1", "", "eyJhbGc.a_b.c.d.e", true},
		{"zsk_eu1_proj_1.", "", "", "zsk_eu1_proj_1.", false},
		{"zsk_eu1_proj_1", "eu1", "", "proj_1", true},
		{"eyJhbGc.a.b.c.d", "", "", "eyJhbGc.a.b.c.d", false},
		{"zsk_EU1_x", "", "", "zsk_EU1_x", false},
		{"zsk_eu1_", "", "", "zsk_eu1_", false},
		{"zsk_eu1", "", "", "zsk_eu1", false},
		{"zpat_abc", "", "", "zpat_abc", false},
	} {
		s, ok := SplitCellSecret(tc.in)
		assert.Equal(t, tc.ok, ok, tc.in)
		assert.Equal(t, tc.cell, s.Cell, tc.in)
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
