package visibility

import (
	"testing"
	"time"
)

var (
	now   = time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	rules = Rules{RoamingStaleHide: 10 * time.Minute}
	anon  = Viewer{}
	fan   = Viewer{Follows: true}
)

func base() Candidate {
	return Candidate{
		Status: StatusApproved, Visibility: Everyone, State: StateActive, Mode: ModeRoaming,
		HasCell: true, ExpiresAt: now.Add(time.Hour), LastUpdateAt: now.Add(-time.Minute),
	}
}

func TestVisibleMatrix(t *testing.T) {
	cases := []struct {
		name   string
		edit   func(*Candidate)
		viewer Viewer
		want   bool
	}{
		{"approved everyone, anonymous", func(*Candidate) {}, anon, true},
		{"followers only, anonymous", func(c *Candidate) { c.Visibility = Followers }, anon, false},
		{"followers only, follower", func(c *Candidate) { c.Visibility = Followers }, fan, true},
		{"pending, anonymous", func(c *Candidate) { c.Status = StatusPending }, anon, false},
		{"pending, follower", func(c *Candidate) { c.Status = StatusPending }, fan, false},
		{"rejected, follower", func(c *Candidate) { c.Status = StatusRejected }, fan, false},
		{"paused", func(c *Candidate) { c.State = StatePaused }, fan, false},
		{"finished", func(c *Candidate) { c.State = StateFinished }, fan, false},
		{"expired state", func(c *Candidate) { c.State = StateExpired }, fan, false},
		{"past expires_at before cleanup", func(c *Candidate) { c.ExpiresAt = now }, fan, false},
		{"no position yet", func(c *Candidate) { c.HasCell = false }, fan, false},
		{"roaming stale", func(c *Candidate) { c.LastUpdateAt = now.Add(-11 * time.Minute) }, fan, false},
		{"roaming at stale limit", func(c *Candidate) { c.LastUpdateAt = now.Add(-10 * time.Minute) }, fan, true},
		{"staying with old update stays visible", func(c *Candidate) {
			c.Mode = ModeStaying
			c.LastUpdateAt = now.Add(-50 * time.Minute)
		}, anon, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cand := base()
			c.edit(&cand)
			if got := Visible(cand, c.viewer, now, rules); got != c.want {
				t.Fatalf("Visible = %v, want %v", got, c.want)
			}
		})
	}
}

func TestCanSetVisibility(t *testing.T) {
	cases := []struct {
		status, value string
		want          bool
	}{
		{StatusPending, Followers, true},
		{StatusPending, Everyone, false},
		{StatusRejected, Everyone, false},
		{StatusApproved, Everyone, true},
		{StatusApproved, "public", false},
	}
	for _, c := range cases {
		if got := CanSetVisibility(c.status, c.value); got != c.want {
			t.Errorf("CanSetVisibility(%q, %q) = %v, want %v", c.status, c.value, got, c.want)
		}
	}
}
