// Package visibility decides which vendor sessions a viewer may see. It is the
// single source of truth for the map; SQL only pre-filters by bounding box.
package visibility

import "time"

// Vendor statuses and visibility values as stored in the database.
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"

	Followers = "followers"
	Everyone  = "everyone"
)

// Session modes and states.
const (
	ModeRoaming = "roaming"
	ModeStaying = "staying"

	StateActive   = "active"
	StatePaused   = "paused"
	StateFinished = "finished"
	StateExpired  = "expired"
)

// Candidate is a vendor session that might be shown on the map.
type Candidate struct {
	Status       string
	Visibility   string
	State        string
	Mode         string
	HasCell      bool
	ExpiresAt    time.Time
	LastUpdateAt time.Time // zero when no position has arrived
}

// Viewer describes who is looking. Anonymous viewers have Follows == false.
type Viewer struct {
	Follows bool
}

// Rules holds the time limits that affect visibility.
type Rules struct {
	RoamingStaleHide time.Duration
}

// Visible reports whether v may see c at now.
//
//   - Pending and rejected vendors are never visible to residents.
//   - The session must be active (not paused), have a cell, and not be past expires_at.
//   - A roaming session without a recent update is hidden (app closed or offline).
//   - Followers see vendors they follow; everyone else sees only "everyone" vendors.
func Visible(c Candidate, v Viewer, now time.Time, r Rules) bool {
	if c.Status != StatusApproved {
		return false
	}
	if c.State != StateActive || !c.HasCell || !now.Before(c.ExpiresAt) {
		return false
	}
	if c.Mode == ModeRoaming && (c.LastUpdateAt.IsZero() || now.Sub(c.LastUpdateAt) > r.RoamingStaleHide) {
		return false
	}
	if v.Follows {
		return true
	}
	return c.Visibility == Everyone
}

// CanSetVisibility reports whether a vendor with status may choose value.
// "Everyone nearby" stays locked until the team approves the account.
func CanSetVisibility(status, value string) bool {
	switch value {
	case Followers:
		return true
	case Everyone:
		return status == StatusApproved
	default:
		return false
	}
}
