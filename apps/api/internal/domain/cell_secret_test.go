package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitCellSecret(t *testing.T) {
	for _, tc := range []struct {
		in, cell, jwe string
		ok            bool
	}{
		{"zsk_eu1_eyJhbGc.a_b.c.d.e", "eu1", "eyJhbGc.a_b.c.d.e", true},
		{"eyJhbGc.a.b.c.d", "", "eyJhbGc.a.b.c.d", false},
		{"zsk_EU1_x", "", "zsk_EU1_x", false},
		{"zsk_eu1_", "", "zsk_eu1_", false},
		{"zsk_eu1", "", "zsk_eu1", false},
		{"zpat_abc", "", "zpat_abc", false},
	} {
		cell, jwe, ok := SplitCellSecret(tc.in)
		assert.Equal(t, tc.ok, ok, tc.in)
		assert.Equal(t, tc.cell, cell, tc.in)
		assert.Equal(t, tc.jwe, jwe, tc.in)
	}
}
