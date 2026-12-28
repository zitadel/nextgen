package build

import (
	"testing"
	"time"
)

func TestStampCommit(t *testing.T) {
	for _, tc := range []struct{ name, stamped, deployed, want string }{
		{"no stamp", "none", "3f2c1ab", "3f2c1ab"},
		{"a build that could not tell", "unknown", "3f2c1ab", "3f2c1ab"},
		{"the stamp stays", "0123456", "3f2c1ab", "0123456"},
		{"a host that names none", "unknown", "", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := commit
			t.Cleanup(func() { commit = before })
			commit = tc.stamped
			StampCommit(tc.deployed)
			if got := Commit(); got != tc.want {
				t.Fatalf("Commit() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnstampedBuildDefaults(t *testing.T) {
	if got := Version(); got != "dev" {
		t.Fatalf("Version() = %q, want dev", got)
	}
	if got := Commit(); got != "none" {
		t.Fatalf("Commit() = %q, want none", got)
	}
	if got := Date(); !got.Equal(time.Time{}) {
		t.Fatalf("Date() = %s, want zero time", got)
	}
}
