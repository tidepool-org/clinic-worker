package redox

import "time"

// SetUserSettingsTimeout sets userSettingsTimeout and returns a function
// that restores the previous value.
func SetUserSettingsTimeout(d time.Duration) (restore func()) {
	old := userSettingsTimeout
	userSettingsTimeout = d
	return func() { userSettingsTimeout = old }
}
