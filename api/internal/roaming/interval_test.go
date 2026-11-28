package roaming

import (
	"testing"
	"time"
)

var limits = Limits{Min: 2 * time.Minute, Max: 5 * time.Minute}

func TestNextIntervalStretchesWhileStill(t *testing.T) {
	want := []time.Duration{
		2 * time.Minute,   // first update
		3 * time.Minute,   // 2m * 1.5
		270 * time.Second, // 3m * 1.5
		5 * time.Minute,   // capped
		5 * time.Minute,   // stays capped
	}
	var got time.Duration
	for i, w := range want {
		got = NextInterval(got, false, limits)
		if got != w {
			t.Fatalf("step %d: got %v, want %v", i, got, w)
		}
	}
}

func TestNextIntervalResetsOnMove(t *testing.T) {
	if got := NextInterval(5*time.Minute, true, limits); got != limits.Min {
		t.Fatalf("moving should reset to min, got %v", got)
	}
}

func TestNextIntervalClampsOutOfRangeInput(t *testing.T) {
	if got := NextInterval(10*time.Second, false, limits); got != limits.Min {
		t.Fatalf("got %v, want min", got)
	}
	if got := NextInterval(time.Hour, false, limits); got != limits.Max {
		t.Fatalf("got %v, want max", got)
	}
}

func TestShouldSend(t *testing.T) {
	cases := []struct {
		since, interval time.Duration
		changed, want   bool
	}{
		{90 * time.Second, 5 * time.Minute, true, false}, // moved, but min not reached
		{2 * time.Minute, 5 * time.Minute, true, true},   // moved and min reached
		{4 * time.Minute, 5 * time.Minute, false, false}, // still, interval not reached
		{5 * time.Minute, 5 * time.Minute, false, true},  // still, interval reached
	}
	for i, c := range cases {
		if got := ShouldSend(c.since, c.interval, c.changed, limits); got != c.want {
			t.Errorf("case %d: got %v, want %v", i, got, c.want)
		}
	}
}
