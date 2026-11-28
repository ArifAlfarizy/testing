// Package session holds the pure rules for vendor session lifetime.
package session

import (
	"time"

	"kakilima/api/internal/visibility"
)

// Limits are the configured session time limits.
type Limits struct {
	MaxDuration  time.Duration
	StaleExpire  time.Duration // roaming without updates
	StayingSteps []int         // allowed staying durations in minutes
}

// ExpiresAt returns when a session must end. Roaming sessions run until the
// maximum duration; staying sessions end after the chosen duration, capped by
// the maximum duration counted from the session start.
func ExpiresAt(mode string, startedAt, now time.Time, stayMinutes int, l Limits) time.Time {
	hardStop := startedAt.Add(l.MaxDuration)
	if mode != visibility.ModeStaying {
		return hardStop
	}
	end := now.Add(time.Duration(stayMinutes) * time.Minute)
	if end.After(hardStop) {
		return hardStop
	}
	return end
}

// ValidStayMinutes reports whether m is one of the offered durations.
func ValidStayMinutes(m int, l Limits) bool {
	for _, s := range l.StayingSteps {
		if s == m {
			return true
		}
	}
	return false
}

// Open is the part of a session the cleaner looks at.
type Open struct {
	State        string
	Mode         string
	StartedAt    time.Time
	ExpiresAt    time.Time
	LastUpdateAt time.Time // zero when no position has arrived
}

// ShouldExpire reports whether an active or paused session is over at now.
// Finished and expired sessions are never touched again.
func ShouldExpire(s Open, now time.Time, l Limits) bool {
	if s.State != visibility.StateActive && s.State != visibility.StatePaused {
		return false
	}
	if !now.Before(s.ExpiresAt) || !now.Before(s.StartedAt.Add(l.MaxDuration)) {
		return true
	}
	if s.State == visibility.StateActive && s.Mode == visibility.ModeRoaming {
		last := s.LastUpdateAt
		if last.IsZero() {
			last = s.StartedAt
		}
		return now.Sub(last) > l.StaleExpire
	}
	return false
}
