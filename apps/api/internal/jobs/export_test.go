package jobs

import "time"

// SwapSinceForTest replaces the post-Take elapsed helper. Restore with the
// returned function (typically via t.Cleanup).
func SwapSinceForTest(fn func(time.Time) time.Duration) (restore func()) {
	prev := since
	since = fn
	return func() { since = prev }
}
