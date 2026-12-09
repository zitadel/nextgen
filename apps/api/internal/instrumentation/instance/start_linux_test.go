//go:build linux

package instance

import (
	"fmt"
	"os/exec"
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

// A process's start is read to the hundredth of a second, not up to a second
// early (the boot time's whole seconds). The test starts a child, so the
// bounds are measured around the fork, whatever the load: this process's own
// time from exec to its package init is not bounded on a busy runner.
func TestReadProcessStartHere(t *testing.T) {
	if _, ok := readProcessStart(); !ok {
		t.Skip("this system does not say when the process started")
	}
	// The kernel counts in ticks of 10 ms and /proc/uptime in hundredths;
	// reading the clock and the uptime one after the other adds a little.
	const slack = 50 * time.Millisecond
	var last string
	// A preemption between the clock read and the uptime read shifts one
	// reading; three in a row are not a busy runner but a wrong start.
	for range 3 {
		before := time.Now()
		cmd := exec.Command("sleep", "5")
		if err := cmd.Start(); err != nil {
			t.Skipf("cannot start a child: %v", err)
		}
		after := time.Now()
		got, ok := readStart(fmt.Sprintf("/proc/%d/stat", cmd.Process.Pid))
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if !ok {
			t.Fatal("the child's start could not be read")
		}
		if !got.Before(before.Add(-slack)) && !got.After(after.Add(slack)) {
			return
		}
		last = fmt.Sprintf("started at %s, forked between %s and %s", got.Format(time.StampMicro), before.Format(time.StampMicro), after.Format(time.StampMicro))
	}
	t.Fatalf("the child's start is off: %s", last)
}

func TestStartedIsBeforeThePackages(t *testing.T) {
	if _, ok := readProcessStart(); !ok {
		t.Skip("this system does not say when the process started")
	}
	if early := packageInit.Sub(Started()); early < 0 {
		t.Fatalf("the process started %s after its packages", -early)
	}
}
