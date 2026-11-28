package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"kakilima/api/internal/geo"
)

// Follow links a resident to a vendor. created is false when it already existed.
func (s *Store) Follow(ctx context.Context, residentID, vendorID string) (created bool, err error) {
	tag, err := s.Pool.Exec(ctx, `INSERT INTO follows (resident_id, vendor_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, residentID, vendorID)
	return tag.RowsAffected() == 1, err
}

// Unfollow removes the link. Removing a missing link is not an error.
func (s *Store) Unfollow(ctx context.Context, residentID, vendorID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM follows WHERE resident_id = $1 AND vendor_id = $2`, residentID, vendorID)
	return err
}

// SetMuted mutes or unmutes notifications from one vendor.
func (s *Store) SetMuted(ctx context.Context, residentID, vendorID string, muted bool) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE follows SET muted = $3 WHERE resident_id = $1 AND vendor_id = $2`, residentID, vendorID, muted)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// FollowedVendor is one entry of a resident's follow list.
type FollowedVendor struct {
	Vendor  Vendor
	Muted   bool
	Session *Session // the open session, if any
}

// Follows lists the vendors a resident follows, with their open session.
func (s *Store) Follows(ctx context.Context, residentID string) ([]FollowedVendor, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT v.id, v.code, v.shop_name, v.goods, v.password_hash, v.status, v.visibility, v.is_synthetic, v.created_at,
		       f.muted, s.id
		FROM follows f
		JOIN vendors v ON v.id = f.vendor_id
		LEFT JOIN vendor_sessions s ON s.vendor_id = v.id AND s.state IN ('active', 'paused')
		WHERE f.resident_id = $1
		ORDER BY f.created_at`, residentID)
	if err != nil {
		return nil, err
	}
	type pair struct {
		fv  FollowedVendor
		sid *string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pair, error) {
		var p pair
		v := &p.fv.Vendor
		err := r.Scan(&v.ID, &v.Code, &v.ShopName, &v.Goods, &v.PasswordHash, &v.Status, &v.Visibility, &v.Synthetic, &v.CreatedAt, &p.fv.Muted, &p.sid)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	out := make([]FollowedVendor, 0, len(list))
	for _, p := range list {
		if p.sid != nil {
			sess, err := s.SessionByID(ctx, p.fv.Vendor.ID, *p.sid)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
			if err == nil {
				p.fv.Session = &sess
			}
		}
		out = append(out, p.fv)
	}
	return out, nil
}

// FollowedVendorIDs returns the set of vendor ids a resident follows.
func (s *Store) FollowedVendorIDs(ctx context.Context, residentID string) (map[string]bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT vendor_id FROM follows WHERE resident_id = $1`, residentID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set, nil
}

// HomeArea is a resident's saved home cell.
type HomeArea struct {
	Cell      geo.Point
	RadiusM   int
	UpdatedAt time.Time
}

// SetHomeArea stores the home cell (already snapped by the caller).
func (s *Store) SetHomeArea(ctx context.Context, residentID string, cell geo.Point, radius int, now time.Time) (HomeArea, error) {
	var h HomeArea
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO home_areas (resident_id, cell_lat, cell_lng, radius_m, updated_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (resident_id) DO UPDATE SET cell_lat = EXCLUDED.cell_lat, cell_lng = EXCLUDED.cell_lng,
		    radius_m = EXCLUDED.radius_m, updated_at = EXCLUDED.updated_at
		RETURNING cell_lat, cell_lng, radius_m, updated_at`, residentID, cell.Lat, cell.Lng, radius, now).
		Scan(&h.Cell.Lat, &h.Cell.Lng, &h.RadiusM, &h.UpdatedAt)
	return h, err
}

// GetHomeArea returns the resident's home cell.
func (s *Store) GetHomeArea(ctx context.Context, residentID string) (HomeArea, error) {
	var h HomeArea
	err := s.Pool.QueryRow(ctx, `SELECT cell_lat, cell_lng, radius_m, updated_at FROM home_areas WHERE resident_id = $1`, residentID).
		Scan(&h.Cell.Lat, &h.Cell.Lng, &h.RadiusM, &h.UpdatedAt)
	return h, notFound(err)
}

// Quiet is a stored quiet-hours window.
type Quiet struct {
	StartMinute int
	EndMinute   int
	Timezone    string
}

// SetQuietHours stores the window.
func (s *Store) SetQuietHours(ctx context.Context, residentID string, q Quiet) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO quiet_hours (resident_id, start_minute, end_minute, timezone) VALUES ($1, $2, $3, $4)
		ON CONFLICT (resident_id) DO UPDATE SET start_minute = EXCLUDED.start_minute,
		    end_minute = EXCLUDED.end_minute, timezone = EXCLUDED.timezone`,
		residentID, q.StartMinute, q.EndMinute, q.Timezone)
	return err
}

// GetQuietHours returns the window.
func (s *Store) GetQuietHours(ctx context.Context, residentID string) (Quiet, error) {
	var q Quiet
	err := s.Pool.QueryRow(ctx, `SELECT start_minute, end_minute, timezone FROM quiet_hours WHERE resident_id = $1`, residentID).
		Scan(&q.StartMinute, &q.EndMinute, &q.Timezone)
	return q, notFound(err)
}

// DeleteQuietHours turns quiet hours off.
func (s *Store) DeleteQuietHours(ctx context.Context, residentID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM quiet_hours WHERE resident_id = $1`, residentID)
	return err
}

// PushSubscription is a browser push endpoint.
type PushSubscription struct {
	ID       string
	Endpoint string
	P256dh   string
	Auth     string
}

// SavePushSubscription upserts by endpoint. If the same browser was
// registered by another account, it moves to this resident.
func (s *Store) SavePushSubscription(ctx context.Context, residentID string, sub PushSubscription, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO push_subscriptions (resident_id, endpoint, p256dh, auth, created_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (endpoint) DO UPDATE SET resident_id = EXCLUDED.resident_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth`,
		residentID, sub.Endpoint, sub.P256dh, sub.Auth, now)
	return err
}

// DeletePushSubscription removes a resident's endpoint.
func (s *Store) DeletePushSubscription(ctx context.Context, residentID, endpoint string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE resident_id = $1 AND endpoint = $2`, residentID, endpoint)
	return err
}

// DeletePushSubscriptionByID removes a dead endpoint (404/410 from the push service).
func (s *Store) DeletePushSubscriptionByID(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = $1`, id)
	return err
}

// MarkPushSuccess records a successful delivery to the push service.
func (s *Store) MarkPushSuccess(ctx context.Context, id string, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE push_subscriptions SET last_success_at = $2 WHERE id = $1`, id, now)
	return err
}

// PushSubscriptions lists a resident's endpoints.
func (s *Store) PushSubscriptions(ctx context.Context, residentID string) ([]PushSubscription, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, endpoint, p256dh, auth FROM push_subscriptions WHERE resident_id = $1 ORDER BY created_at`, residentID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PushSubscription, error) {
		var p PushSubscription
		err := r.Scan(&p.ID, &p.Endpoint, &p.P256dh, &p.Auth)
		return p, err
	})
}

// CountPushSubscriptions returns how many endpoints a resident has.
func (s *Store) CountPushSubscriptions(ctx context.Context, residentID string) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM push_subscriptions WHERE resident_id = $1`, residentID).Scan(&n)
	return n, err
}

// Follower is a follower of a vendor with what the notifier needs. It is used
// only inside the server and never serialized to a vendor.
type Follower struct {
	ResidentID        string
	Muted             bool
	Home              geo.Point
	RadiusM           int
	Quiet             *Quiet
	SubscriptionCount int
}

// FollowersWithHome lists followers of vendorID that have saved a home area.
func (s *Store) FollowersWithHome(ctx context.Context, vendorID string) ([]Follower, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT f.resident_id, f.muted, h.cell_lat, h.cell_lng, h.radius_m,
		       q.start_minute, q.end_minute, q.timezone,
		       (SELECT count(*) FROM push_subscriptions p WHERE p.resident_id = f.resident_id)
		FROM follows f
		JOIN home_areas h ON h.resident_id = f.resident_id
		LEFT JOIN quiet_hours q ON q.resident_id = f.resident_id
		WHERE f.vendor_id = $1`, vendorID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Follower, error) {
		var f Follower
		var qs, qe *int
		var tz *string
		err := r.Scan(&f.ResidentID, &f.Muted, &f.Home.Lat, &f.Home.Lng, &f.RadiusM, &qs, &qe, &tz, &f.SubscriptionCount)
		if qs != nil && qe != nil && tz != nil {
			f.Quiet = &Quiet{StartMinute: *qs, EndMinute: *qe, Timezone: *tz}
		}
		return f, err
	})
}

// NotificationState is what the notifier checks inside the reservation lock.
type NotificationState struct {
	AlreadyNotified bool
	SentToday       int
}

// ReserveNotification serializes per resident (advisory lock), reads the
// duplicate and daily-limit state, lets decide judge it, and inserts a pending
// log row only when decide returns true. The unique index on
// (resident_id, session_id) for pending/sent rows is the final guard.
func (s *Store) ReserveNotification(ctx context.Context, residentID, vendorID, sessionID string, now, dayStart time.Time,
	decide func(NotificationState) bool) (logID int64, reserved bool, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "notify:"+residentID); err != nil {
			return err
		}
		var st NotificationState
		if err := tx.QueryRow(ctx, `
			SELECT
			  EXISTS (SELECT 1 FROM notification_log WHERE resident_id = $1 AND session_id = $2 AND result IN ('pending', 'sent')),
			  (SELECT count(*) FROM notification_log WHERE resident_id = $1 AND result IN ('pending', 'sent') AND sent_at >= $3)`,
			residentID, sessionID, dayStart).Scan(&st.AlreadyNotified, &st.SentToday); err != nil {
			return err
		}
		if !decide(st) {
			return nil
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO notification_log (resident_id, vendor_id, session_id, sent_at, result)
			VALUES ($1, $2, $3, $4, 'pending') RETURNING id`, residentID, vendorID, sessionID, now).Scan(&logID)
		if uniqueViolation(err, "notification_log_once") {
			return nil
		}
		reserved = err == nil
		return err
	})
	return logID, reserved, err
}

// FinishNotification records the outcome of a reserved notification.
func (s *Store) FinishNotification(ctx context.Context, logID int64, result string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE notification_log SET result = $2 WHERE id = $1`, logID, result)
	return err
}

// NotificationCount counts log rows for a resident and session with result.
func (s *Store) NotificationCount(ctx context.Context, residentID, sessionID, result string) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM notification_log WHERE resident_id = $1 AND session_id = $2 AND result = $3`,
		residentID, sessionID, result).Scan(&n)
	return n, err
}

// Probe is a test push used to measure delivery delay.
type Probe struct {
	ID               string
	ResidentID       string
	Label            string
	SentAt           time.Time
	SendResult       string
	ReceivedAt       *time.Time
	ClientReceivedAt *time.Time
}

// CreateProbe inserts a pending probe.
func (s *Store) CreateProbe(ctx context.Context, residentID, label string, now time.Time) (Probe, error) {
	p := Probe{ResidentID: residentID, Label: label, SentAt: now, SendResult: "pending"}
	err := s.Pool.QueryRow(ctx, `INSERT INTO push_probes (resident_id, label, sent_at) VALUES ($1, $2, $3) RETURNING id`,
		residentID, label, now).Scan(&p.ID)
	return p, err
}

// SetProbeResult stores whether the push service accepted the probe.
func (s *Store) SetProbeResult(ctx context.Context, id, result string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE push_probes SET send_result = $2 WHERE id = $1`, id, result)
	return err
}

// ReceiveProbe records the first receipt from a service worker.
func (s *Store) ReceiveProbe(ctx context.Context, id string, now time.Time, clientAt *time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE push_probes SET received_at = $2, client_received_at = $3 WHERE id = $1 AND received_at IS NULL`,
		id, now, clientAt)
	return tag.RowsAffected() == 1, err
}

// RecentProbes lists the latest probes, newest first.
func (s *Store) RecentProbes(ctx context.Context, limit int) ([]Probe, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, resident_id, label, sent_at, send_result, received_at, client_received_at
		FROM push_probes ORDER BY sent_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Probe, error) {
		var p Probe
		err := r.Scan(&p.ID, &p.ResidentID, &p.Label, &p.SentAt, &p.SendResult, &p.ReceivedAt, &p.ClientReceivedAt)
		return p, err
	})
}
