package notify

import (
	"testing"
	"time"
)

// jkt builds a Jakarta wall-clock time.
func jkt(h, m int) time.Time {
	return time.Date(2026, 11, 27, h, m, 0, 0, Jakarta)
}

func TestQuietHoursSameDay(t *testing.T) {
	q := QuietHours{StartMinute: 12 * 60, EndMinute: 13 * 60}
	cases := map[time.Time]bool{
		jkt(11, 59): false,
		jkt(12, 0):  true,
		jkt(12, 59): true,
		jkt(13, 0):  false,
	}
	for at, want := range cases {
		if got := q.Contains(at); got != want {
			t.Errorf("%s: got %v want %v", at.Format("15:04"), got, want)
		}
	}
}

func TestQuietHoursAcrossMidnight(t *testing.T) {
	q := QuietHours{StartMinute: 21 * 60, EndMinute: 6 * 60}
	cases := map[time.Time]bool{
		jkt(20, 59): false,
		jkt(21, 0):  true,
		jkt(23, 59): true,
		jkt(0, 0):   true,
		jkt(5, 59):  true,
		jkt(6, 0):   false,
		jkt(12, 0):  false,
	}
	for at, want := range cases {
		if got := q.Contains(at); got != want {
			t.Errorf("%s: got %v want %v", at.Format("15:04"), got, want)
		}
	}
}

func TestQuietHoursUsesJakartaNotUTC(t *testing.T) {
	q := QuietHours{StartMinute: 21 * 60, EndMinute: 6 * 60}
	// 15:00 UTC is 22:00 in Jakarta.
	if !q.Contains(time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)) {
		t.Fatal("22:00 WIB should be quiet")
	}
	// 23:00 UTC is 06:00 WIB the next day, the window has ended.
	if q.Contains(time.Date(2026, 11, 27, 23, 0, 0, 0, time.UTC)) {
		t.Fatal("06:00 WIB should not be quiet")
	}
}

func TestDecide(t *testing.T) {
	now := jkt(10, 0)
	ok := Candidate{SessionState: "active", HasSubscription: true, DailyLimit: 5, DistanceMeters: 300, RadiusMeters: 500}
	quietNow := &QuietHours{StartMinute: 9 * 60, EndMinute: 11 * 60}
	quietLater := &QuietHours{StartMinute: 21 * 60, EndMinute: 6 * 60}
	cases := []struct {
		name string
		edit func(*Candidate)
		want Reason
	}{
		{"all conditions met", func(*Candidate) {}, Send},
		{"paused vendor", func(c *Candidate) { c.SessionState = "paused" }, NotActive},
		{"finished vendor", func(c *Candidate) { c.SessionState = "finished" }, NotActive},
		{"outside radius", func(c *Candidate) { c.DistanceMeters = 501 }, TooFar},
		{"at radius edge", func(c *Candidate) { c.DistanceMeters = 500 }, Send},
		{"muted", func(c *Candidate) { c.Muted = true }, MutedVendor},
		{"quiet hours now", func(c *Candidate) { c.Quiet = quietNow }, InQuietHours},
		{"quiet hours later tonight", func(c *Candidate) { c.Quiet = quietLater }, Send},
		{"no subscription", func(c *Candidate) { c.HasSubscription = false }, NoSubscription},
		{"already notified this session", func(c *Candidate) { c.AlreadyNotified = true }, AlreadySent},
		{"daily limit reached", func(c *Candidate) { c.SentToday = 5 }, DailyLimitReached},
		{"one below daily limit", func(c *Candidate) { c.SentToday = 4 }, Send},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cand := ok
			c.edit(&cand)
			if got := Decide(cand, now); got != c.want {
				t.Fatalf("Decide = %q, want %q", got, c.want)
			}
		})
	}
}

func TestStartOfLocalDay(t *testing.T) {
	// 18:00 UTC on the 26th is 01:00 WIB on the 27th.
	got := StartOfLocalDay(time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC))
	want := time.Date(2026, 11, 26, 17, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestLocalClock(t *testing.T) {
	if got := LocalClock(time.Date(2026, 11, 27, 7, 5, 0, 0, time.UTC)); got != "14:05" {
		t.Fatalf("got %q", got)
	}
}
