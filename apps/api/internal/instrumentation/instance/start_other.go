//go:build !linux

package instance

import "time"

// processStart is when this package started: elsewhere than Linux the
// process's own start is not read.
func processStart() time.Time { return time.Now() }
