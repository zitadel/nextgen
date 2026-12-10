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

// processStart reads when this process started: its start after boot
// (/proc/self/stat, field 22) against the time since boot now
// (/proc/uptime). Both count from the same boot to the hundredth of a
// second; /proc/stat's btime would not do, being whole seconds, which puts
// every start up to a second early.
func processStart() time.Time {
	if t, ok := readProcessStart(); ok {
		return t
	}
	return time.Now()
}

func readProcessStart() (time.Time, bool) {
	return readStart("/proc/self/stat")
}

// readStart reads when the process whose stat file is at path started.
func readStart(path string) (time.Time, bool) {
	stat, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, false
	}
	ticks, ok := startTicks(stat)
	if !ok {
		return time.Time{}, false
	}
	now := time.Now()
	up, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return time.Time{}, false
	}
	uptime, ok := uptimeSince(up)
	if !ok {
		return time.Time{}, false
	}
	age := uptime - time.Duration(ticks)*time.Second/clockTicks
	// Read once, as the process starts: an age that is negative or long is
	// arithmetic gone wrong, not a process that old.
	if age < 0 || age > time.Hour {
		return time.Time{}, false
	}
	return now.Add(-age), true
}

// uptimeSince is the first field of /proc/uptime, the time since boot, in
// seconds with two decimals.
func uptimeSince(uptime []byte) (time.Duration, bool) {
	fields := bytes.Fields(uptime)
	if len(fields) == 0 {
		return 0, false
	}
	whole, frac, _ := bytes.Cut(fields[0], []byte("."))
	secs, err := strconv.ParseInt(string(whole), 10, 64)
	if err != nil || secs < 0 {
		return 0, false
	}
	d := time.Duration(secs) * time.Second
	if len(frac) > 0 {
		if len(frac) > 9 {
			frac = frac[:9]
		}
		n, err := strconv.ParseInt(string(frac), 10, 64)
		if err != nil {
			return 0, false
		}
		for range 9 - len(frac) {
			n *= 10
		}
		d += time.Duration(n)
	}
	return d, true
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
