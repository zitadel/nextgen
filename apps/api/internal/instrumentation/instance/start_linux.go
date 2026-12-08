//go:build linux

package instance

import (
	"bytes"
	"os"
	"strconv"
	"time"
)

// clockTicks is the kernel's USER_HZ, the unit of a process's start time in
// /proc: 100 on every architecture Linux builds for today.
const clockTicks = 100

// processStart reads when this process started: its start time after boot
// (/proc/self/stat, field 22) on top of the boot time (/proc/stat, btime).
// The kernel counts in clock ticks, so it is right to ten milliseconds.
func processStart() time.Time {
	if t, ok := readProcessStart(); ok {
		return t
	}
	return time.Now()
}

func readProcessStart() (time.Time, bool) {
	stat, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return time.Time{}, false
	}
	ticks, ok := startTicks(stat)
	if !ok {
		return time.Time{}, false
	}
	system, err := os.ReadFile("/proc/stat")
	if err != nil {
		return time.Time{}, false
	}
	boot, ok := bootTime(system)
	if !ok {
		return time.Time{}, false
	}
	t := time.Unix(boot, 0).Add(time.Duration(ticks) * time.Second / clockTicks)
	// A clock that moved since boot (or a container that reports the
	// host's boot) can put the start in the future: then nothing is known.
	if now := time.Now(); t.After(now) || now.Sub(t) > 24*time.Hour {
		return time.Time{}, false
	}
	return t, true
}

// startTicks is field 22 of /proc/<pid>/stat. The second field, the command
// name in parentheses, may itself hold spaces and parentheses, so the fields
// are counted from the last ')'.
func startTicks(stat []byte) (int64, bool) {
	end := bytes.LastIndexByte(stat, ')')
	if end < 0 {
		return 0, false
	}
	// After the name: field 3 (state) onwards; field 22 is the 20th of them.
	fields := bytes.Fields(stat[end+1:])
	if len(fields) < 20 {
		return 0, false
	}
	ticks, err := strconv.ParseInt(string(fields[19]), 10, 64)
	return ticks, err == nil
}

func bootTime(stat []byte) (int64, bool) {
	for line := range bytes.Lines(stat) {
		if rest, ok := bytes.CutPrefix(line, []byte("btime ")); ok {
			boot, err := strconv.ParseInt(string(bytes.TrimSpace(rest)), 10, 64)
			return boot, err == nil
		}
	}
	return 0, false
}
