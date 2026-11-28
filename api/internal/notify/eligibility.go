// Package notify decides which followers get a push and sends it.
package notify

import (
	"time"
)

// Jakarta is the fixed time zone for quiet hours and local times shown to users.
var Jakarta = mustLoad("Asia/Jakarta")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		// Asia/Jakarta has had no DST since 1964; UTC+7 is exact for any date we use.
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

// QuietHours is a daily window in minutes after local midnight. The window
// may cross midnight (for example 21:00 to 06:00). Start is inclusive, end exclusive.
type QuietHours struct {
	StartMinute int
	EndMinute   int
	Location    *time.Location
}

// Contains reports whether t falls inside the quiet window.
func (q QuietHours) Contains(t time.Time) bool {
	loc := q.Location
	if loc == nil {
		loc = Jakarta
	}
	local := t.In(loc)
	m := local.Hour()*60 + local.Minute()
	if q.StartMinute == q.EndMinute {
		return false
	}
	if q.StartMinute < q.EndMinute {
		return m >= q.StartMinute && m < q.EndMinute
	}
	return m >= q.StartMinute || m < q.EndMinute
}

// Candidate is everything needed to decide one follower's notification.
type Candidate struct {
	SessionState    string
	Muted           bool
	Quiet           *QuietHours // nil when the follower set none
	HasSubscription bool
	AlreadyNotified bool // a pending or sent notification exists for this session
	SentToday       int  // sent notifications since local midnight
	DailyLimit      int
	DistanceMeters  float64
	RadiusMeters    float64
}

// Reason explains why a notification was or was not sent. Stable strings so
// they can be logged and asserted in tests.
type Reason string

// Possible reasons.
const (
	Send              Reason = "send"
	NotActive         Reason = "session_not_active"
	TooFar            Reason = "too_far"
	MutedVendor       Reason = "muted"
	InQuietHours      Reason = "quiet_hours"
	NoSubscription    Reason = "no_subscription"
	AlreadySent       Reason = "already_sent"
	DailyLimitReached Reason = "daily_limit"
)

// Decide applies every sending rule in a fixed order.
func Decide(c Candidate, now time.Time) Reason {
	switch {
	case c.SessionState != "active":
		return NotActive
	case c.DistanceMeters > c.RadiusMeters:
		return TooFar
	case c.Muted:
		return MutedVendor
	case c.Quiet != nil && c.Quiet.Contains(now):
		return InQuietHours
	case !c.HasSubscription:
		return NoSubscription
	case c.AlreadyNotified:
		return AlreadySent
	case c.SentToday >= c.DailyLimit:
		return DailyLimitReached
	default:
		return Send
	}
}

// StartOfLocalDay returns local midnight in Jakarta for t, as UTC.
func StartOfLocalDay(t time.Time) time.Time {
	local := t.In(Jakarta)
	y, m, d := local.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, Jakarta).UTC()
}

// LocalClock formats t as HH:MM in Jakarta time.
func LocalClock(t time.Time) string {
	return t.In(Jakarta).Format("15:04")
}
