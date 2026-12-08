//go:build linux

package instance

import "testing"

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

func TestBootTime(t *testing.T) {
	got, ok := bootTime([]byte("cpu  1 2 3\nintr 5\nbtime 1765000000\nprocesses 9\n"))
	if !ok || got != 1765000000 {
		t.Fatalf("bootTime = %d, %v", got, ok)
	}
	if _, ok := bootTime([]byte("cpu 1\n")); ok {
		t.Fatal("bootTime read a file without btime")
	}
}

func TestReadProcessStartHere(t *testing.T) {
	if _, ok := readProcessStart(); !ok {
		t.Skip("this system does not say when the process started")
	}
}
