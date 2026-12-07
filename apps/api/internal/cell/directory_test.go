package cell

import "testing"

func TestJurisdictionIsTheCellsLetters(t *testing.T) {
	for cell, want := range map[string]string{"eu1": "EU", "us1": "US", "ch12": "CH", "": ""} {
		if got := Jurisdiction(cell); got != want {
			t.Errorf("Jurisdiction(%q) = %q, want %q", cell, got, want)
		}
	}
}
