// Package roaming holds the adaptive update interval used while a vendor is
// roaming. The vendor app runs the same rules (vendor/src/logic/interval.ts);
// the simulator uses this Go version.
package roaming

import "time"

// Growth is how much the interval grows after an update in the same cell.
const Growth = 1.5

// Limits are the configured lower and upper bounds.
type Limits struct {
	Min, Max time.Duration
}

// NextInterval returns the wait before the next update. Moving to a new cell
// resets the wait to Min; staying in the same cell stretches it toward Max.
func NextInterval(prev time.Duration, movedCell bool, l Limits) time.Duration {
	if movedCell || prev <= 0 {
		return l.Min
	}
	next := time.Duration(float64(prev) * Growth)
	if next < l.Min {
		return l.Min
	}
	if next > l.Max {
		return l.Max
	}
	return next
}

// ShouldSend reports whether a new position should be sent now. A cell change
// is sent as soon as Min has passed; otherwise the current interval applies.
func ShouldSend(sinceLast, interval time.Duration, cellChanged bool, l Limits) bool {
	if cellChanged {
		return sinceLast >= l.Min
	}
	return sinceLast >= interval
}
