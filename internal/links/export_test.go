package links

import "time"

// SetClock replaces the clock stamping link rows until restore runs.
func SetClock(f func() time.Time) (restore func()) {
	old := now
	now = f
	return func() { now = old }
}
