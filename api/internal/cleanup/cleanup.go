// Package cleanup expires sessions and deletes detailed positions. All state
// lives in tables, so a restart loses nothing: the next run picks up where the
// last one stopped.
package cleanup

import (
	"context"
	"log/slog"
	"time"

	"kakilima/api/internal/session"
	"kakilima/api/internal/store"
)

// Cleaner runs the periodic cleanup.
type Cleaner struct {
	Store  *store.Store
	Limits session.Limits
	Log    *slog.Logger
	Now    func() time.Time
}

// Result summarizes one run.
type Result struct {
	Expired          int
	PositionsDeleted int64
}

// RunOnce expires overdue sessions and purges leftover positions. It is safe to
// run repeatedly and concurrently: each expiry is conditional on the session
// being unchanged since it was read, so an active session that just received
// an update is never touched.
func (c *Cleaner) RunOnce(ctx context.Context) (Result, error) {
	var res Result
	now := c.Now()
	open, err := c.Store.OpenSessions(ctx)
	if err != nil {
		return res, err
	}
	for _, s := range open {
		o := session.Open{State: s.State, Mode: s.Mode, StartedAt: s.StartedAt, ExpiresAt: s.ExpiresAt}
		if s.LastUpdateAt != nil {
			o.LastUpdateAt = *s.LastUpdateAt
		}
		if !session.ShouldExpire(o, now, c.Limits) {
			continue
		}
		ok, err := c.Store.ExpireIfUnchanged(ctx, s, now)
		if err != nil {
			return res, err
		}
		if ok {
			res.Expired++
		}
	}
	res.PositionsDeleted, err = c.Store.PurgeEndedPositions(ctx)
	if err != nil {
		return res, err
	}
	return res, c.Store.PruneAuth(ctx, now)
}

// Run calls RunOnce at start and then every interval until ctx ends.
func (c *Cleaner) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		res, err := c.RunOnce(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			c.Log.Error("cleanup failed", "err", err)
		case res.Expired > 0 || res.PositionsDeleted > 0:
			c.Log.Info("cleanup", "expired_sessions", res.Expired, "positions_deleted", res.PositionsDeleted)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
