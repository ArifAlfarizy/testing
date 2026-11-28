package session

import (
	"testing"
	"time"

	"kakilima/api/internal/visibility"
)

var (
	t0     = time.Date(2026, 11, 27, 1, 0, 0, 0, time.UTC)
	limits = Limits{MaxDuration: 10 * time.Hour, StaleExpire: 30 * time.Minute, StayingSteps: []int{30, 60, 120, 180}}
)

func TestExpiresAt(t *testing.T) {
	if got := ExpiresAt(visibility.ModeRoaming, t0, t0, 0, limits); !got.Equal(t0.Add(10 * time.Hour)) {
		t.Fatalf("roaming: %v", got)
	}
	if got := ExpiresAt(visibility.ModeStaying, t0, t0, 60, limits); !got.Equal(t0.Add(time.Hour)) {
		t.Fatalf("staying: %v", got)
	}
	// Switching to staying late in the day is capped by the session maximum.
	late := t0.Add(9*time.Hour + 30*time.Minute)
	if got := ExpiresAt(visibility.ModeStaying, t0, late, 120, limits); !got.Equal(t0.Add(10 * time.Hour)) {
		t.Fatalf("capped staying: %v", got)
	}
}

func TestValidStayMinutes(t *testing.T) {
	if !ValidStayMinutes(60, limits) || ValidStayMinutes(45, limits) || ValidStayMinutes(0, limits) {
		t.Fatal("unexpected stay minute validation")
	}
}

func TestShouldExpire(t *testing.T) {
	roaming := Open{State: visibility.StateActive, Mode: visibility.ModeRoaming, StartedAt: t0, ExpiresAt: t0.Add(10 * time.Hour), LastUpdateAt: t0}
	staying := Open{State: visibility.StateActive, Mode: visibility.ModeStaying, StartedAt: t0, ExpiresAt: t0.Add(time.Hour), LastUpdateAt: t0}
	cases := []struct {
		name string
		s    Open
		now  time.Time
		want bool
	}{
		{"fresh roaming", roaming, t0.Add(5 * time.Minute), false},
		{"roaming at stale limit", roaming, t0.Add(30 * time.Minute), false},
		{"roaming silent too long", roaming, t0.Add(31 * time.Minute), true},
		{"roaming never sent a position", Open{State: visibility.StateActive, Mode: visibility.ModeRoaming, StartedAt: t0, ExpiresAt: t0.Add(10 * time.Hour)}, t0.Add(31 * time.Minute), true},
		{"staying before expiry, no updates", staying, t0.Add(59 * time.Minute), false},
		{"staying at expiry", staying, t0.Add(time.Hour), true},
		{"paused roaming does not go stale", Open{State: visibility.StatePaused, Mode: visibility.ModeRoaming, StartedAt: t0, ExpiresAt: t0.Add(10 * time.Hour)}, t0.Add(2 * time.Hour), false},
		{"paused past max duration", Open{State: visibility.StatePaused, Mode: visibility.ModeRoaming, StartedAt: t0, ExpiresAt: t0.Add(10 * time.Hour)}, t0.Add(10 * time.Hour), true},
		{"finished is left alone", Open{State: visibility.StateFinished, Mode: visibility.ModeRoaming, StartedAt: t0, ExpiresAt: t0}, t0.Add(48 * time.Hour), false},
		{"expired is left alone", Open{State: visibility.StateExpired, Mode: visibility.ModeStaying, StartedAt: t0, ExpiresAt: t0}, t0.Add(48 * time.Hour), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ShouldExpire(c.s, c.now, limits); got != c.want {
				t.Fatalf("ShouldExpire = %v, want %v", got, c.want)
			}
		})
	}
}
