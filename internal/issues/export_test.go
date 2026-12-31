package issues

import "time"

// SetClock replaces the module's clock until restore runs.
func SetClock(f func() time.Time) (restore func()) {
	old := now
	now = f
	return func() { now = old }
}
