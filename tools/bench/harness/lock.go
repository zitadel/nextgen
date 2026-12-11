package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// RunLock marks a target as in use by this harness: a sweep holds it for its
// whole duration and bootstrap holds it while it provisions, so `clean`
// cannot delete the fixtures a run is measuring. It is an flock on a file
// next to the manifest, which also names the holder; the kernel drops the
// lock when its process is gone, so a crashed run never blocks the target.
type RunLock struct {
	f *os.File
}

type lockInfo struct {
	PID     int       `json:"pid"`
	Command string    `json:"command"`
	Since   time.Time `json:"since"`
}

// LockPath is where the lock for the manifest at manifestPath lives.
func LockPath(manifestPath string) string { return manifestPath + ".lock" }

// ErrRunInFlight is returned when another live process holds the lock.
var ErrRunInFlight = errors.New("a run is in flight")

// AcquireRunLock takes the lock for command, failing with ErrRunInFlight
// when a live process already holds it.
func AcquireRunLock(manifestPath, command string) (*RunLock, error) {
	path := LockPath(manifestPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := flock(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	body, err := json.Marshal(lockInfo{PID: os.Getpid(), Command: command, Since: time.Now().UTC()})
	if err == nil {
		err = f.Truncate(0)
	}
	if err == nil {
		_, err = f.WriteAt(body, 0)
	}
	if err != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
		return nil, err
	}
	return &RunLock{f: f}, nil
}

// CheckNoRun returns ErrRunInFlight when a live process holds the lock for
// manifestPath, without taking it. `clean` uses it for the dry run, which
// changes nothing and so does not need to exclude anyone.
func CheckNoRun(manifestPath string) error {
	f, err := os.Open(LockPath(manifestPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	if err := flock(f); err != nil {
		return err
	}
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

// Release drops the lock. The file stays: removing it would let a process
// that opened it meanwhile lock an unlinked file while another creates a
// fresh one.
func (l *RunLock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	f := l.f
	l.f = nil
	return errors.Join(syscall.Flock(int(f.Fd()), syscall.LOCK_UN), f.Close())
}

// flock takes the exclusive lock on f without waiting; a held lock is
// ErrRunInFlight naming the holder the file records.
func flock(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		return err
	}
	var info lockInfo
	if b, rerr := os.ReadFile(f.Name()); rerr != nil || json.Unmarshal(b, &info) != nil || info.PID <= 0 {
		return fmt.Errorf("%w: another process holds %s", ErrRunInFlight, f.Name())
	}
	return fmt.Errorf("%w: `%s` (pid %d) has held %s since %s",
		ErrRunInFlight, info.Command, info.PID, f.Name(), info.Since.Format(time.RFC3339))
}
