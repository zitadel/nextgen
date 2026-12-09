//go:build linux

package instance

import (
	"testing"
	"time"
)

// packageInit is when this package's variables were set.
var packageInit = time.Now()

func TestStartTicksCountsFromTheLastParenthesis(t *testing.T) {
	// The command name holds a space and a parenthesis of its own.
	stat := []byte("4242 (we ird) n) S 1 4242 4242 0 -1 4194560 100 0 0 0 1 2 0 0 20 0 3 0 987654 1000 10 0 0 0")
	got, ok := startTicks(stat)
	if !ok || got != 987654 {
		t.Fatalf("startTicks = %d, %v; want 987654", got, ok)
	}
	if _, ok := startTicks([]byte("4242 (short) S 1")); ok {
		t.Fatal("startTicks read a line without field 22")
	}
}

func TestUptimeSince(t *testing.T) {
	got, ok := uptimeSince([]byte("12345.67 54321.00\n"))
	if !ok || got != 12345*time.Second+670*time.Millisecond {
		t.Fatalf("uptimeSince = %s, %v", got, ok)
	}
	if _, ok := uptimeSince([]byte("")); ok {
		t.Fatal("uptimeSince read an empty file")
	}
}

// The process started a moment before its packages did, not up to a second
// before (the boot time's whole seconds).
func TestReadProcessStartHere(t *testing.T) {
	if _, ok := readProcessStart(); !ok {
		t.Skip("this system does not say when the process started")
	}
	if early := packageInit.Sub(Started()); early < 0 || early > 100*time.Millisecond {
		t.Fatalf("the process started %s before its packages", early)
	}
}
