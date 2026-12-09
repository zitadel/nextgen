package cell

import (
	"context"
	"testing"
)

func TestJurisdictionIsTheCellsLetters(t *testing.T) {
	for cell, want := range map[string]string{"eu1": "EU", "us1": "US", "ch12": "CH", "": ""} {
		if got := Jurisdiction(cell); got != want {
			t.Errorf("Jurisdiction(%q) = %q, want %q", cell, got, want)
		}
	}
}

// TestTheDirectoryFollowsAMovedWriter: the control plane's connections to
// its own database are opened again within platformConnLifetime, so the
// heartbeat's writes reach a writer that moved region, not the old one, now
// read-only.
func TestTheDirectoryFollowsAMovedWriter(t *testing.T) {
	d := &Directory{dsn: "postgres://u:p@127.0.0.1:1/cp?sslmode=disable"}
	pool, err := d.open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if got := pool.Config().MaxConnLifetime; got <= 0 || got > platformConnLifetime {
		t.Errorf("a directory connection lives %s, want at most %s", got, platformConnLifetime)
	}
}
