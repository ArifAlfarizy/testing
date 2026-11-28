package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"kakilima/api/internal/geo"
)

// Session errors.
var (
	ErrSessionEnded   = errors.New("session ended")
	ErrSessionPaused  = errors.New("session paused")
	ErrSessionExpired = errors.New("session past expiry")
	ErrSessionNotOpen = errors.New("session not active or paused")
)

// Session is a vendor selling session.
type Session struct {
	ID           string
	VendorID     string
	Mode         string
	State        string
	Cell         *geo.Point
	LastSeq      int64
	ExpiresAt    time.Time
	LastUpdateAt *time.Time
	StartedAt    time.Time
	EndedAt      *time.Time
}

const sessionCols = `id, vendor_id, mode, state, cell_lat, cell_lng, last_seq, expires_at, last_update_at, started_at, ended_at`

func scanSession(row pgx.Row) (Session, error) {
	var s Session
	var lat, lng *float64
	err := row.Scan(&s.ID, &s.VendorID, &s.Mode, &s.State, &lat, &lng, &s.LastSeq, &s.ExpiresAt, &s.LastUpdateAt, &s.StartedAt, &s.EndedAt)
	if err != nil {
		return s, notFound(err)
	}
	if lat != nil && lng != nil {
		s.Cell = &geo.Point{Lat: *lat, Lng: *lng}
	}
	return s, nil
}

// CreateSession starts a session. It fails with ErrSessionExists when the
// vendor already has an active or paused session (enforced by a unique index,
// so two simultaneous starts cannot both succeed).
func (s *Store) CreateSession(ctx context.Context, vendorID, mode string, startedAt, expiresAt time.Time) (Session, error) {
	sess, err := scanSession(s.Pool.QueryRow(ctx, `
		INSERT INTO vendor_sessions (vendor_id, mode, expires_at, started_at, last_update_at)
		VALUES ($1, $2, $3, $4, $4) RETURNING `+sessionCols, vendorID, mode, expiresAt, startedAt))
	if uniqueViolation(err, "vendor_sessions_one_open") {
		return Session{}, ErrSessionExists
	}
	return sess, err
}

// OpenSession returns the vendor's active or paused session.
func (s *Store) OpenSession(ctx context.Context, vendorID string) (Session, error) {
	return scanSession(s.Pool.QueryRow(ctx, `SELECT `+sessionCols+` FROM vendor_sessions WHERE vendor_id = $1 AND state IN ('active', 'paused')`, vendorID))
}

// SessionByID returns a session that belongs to vendorID.
func (s *Store) SessionByID(ctx context.Context, vendorID, id string) (Session, error) {
	return scanSession(s.Pool.QueryRow(ctx, `SELECT `+sessionCols+` FROM vendor_sessions WHERE id = $1 AND vendor_id = $2`, id, vendorID))
}

// classify explains why a conditional update on an open session matched no row.
func classify(ctx context.Context, tx pgx.Tx, vendorID, id string, now time.Time) (Session, error) {
	cur, err := scanSession(tx.QueryRow(ctx, `SELECT `+sessionCols+` FROM vendor_sessions WHERE id = $1 AND vendor_id = $2`, id, vendorID))
	if err != nil {
		return cur, err
	}
	switch {
	case cur.State == "finished" || cur.State == "expired":
		return cur, ErrSessionEnded
	case !now.Before(cur.ExpiresAt):
		return cur, ErrSessionExpired
	case cur.State == "paused":
		return cur, ErrSessionPaused
	}
	return cur, nil
}

// ApplyLocation records a new grid cell for an active session. The update is
// conditional on the session still being active, not past expiry, and seq
// being newer than the last one, all in one statement holding the row lock.
// This makes it safe against concurrent updates and against updates arriving
// after Finish: those match no row and change nothing.
//
// applied is false (with a nil error) when seq is not newer than the last
// accepted one, which makes retries of the same update idempotent.
func (s *Store) ApplyLocation(ctx context.Context, vendorID, id string, cell geo.Point, seq int64, recordedAt, now time.Time) (sess Session, applied bool, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var uerr error
		sess, uerr = scanSession(tx.QueryRow(ctx, `
			UPDATE vendor_sessions
			SET cell_lat = $3, cell_lng = $4, last_seq = $5, last_update_at = $6
			WHERE id = $1 AND vendor_id = $2 AND state = 'active' AND expires_at > $6 AND last_seq < $5
			RETURNING `+sessionCols, id, vendorID, cell.Lat, cell.Lng, seq, now))
		if uerr == nil {
			applied = true
			_, uerr = tx.Exec(ctx, `
				INSERT INTO session_positions (session_id, seq, cell_lat, cell_lng, recorded_at, received_at)
				VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (session_id, seq) DO NOTHING`,
				id, seq, cell.Lat, cell.Lng, recordedAt, now)
			return uerr
		}
		if !errors.Is(uerr, ErrNotFound) {
			return uerr
		}
		sess, uerr = classify(ctx, tx, vendorID, id, now)
		return uerr
	})
	return sess, applied, err
}

// Pause stops sharing. The last cell is cleared because only active sessions may keep one.
func (s *Store) Pause(ctx context.Context, vendorID, id string, now time.Time) (Session, error) {
	return s.transition(ctx, vendorID, id, now, func(tx pgx.Tx) pgx.Row {
		return tx.QueryRow(ctx, `
			UPDATE vendor_sessions SET state = 'paused', cell_lat = NULL, cell_lng = NULL, last_update_at = $3
			WHERE id = $1 AND vendor_id = $2 AND state = 'active' AND expires_at > $3
			RETURNING `+sessionCols, id, vendorID, now)
	})
}

// Resume restarts sharing. last_update_at is refreshed so a long pause does not
// count as silence; the session stays off the map until a new cell arrives.
func (s *Store) Resume(ctx context.Context, vendorID, id string, now time.Time) (Session, error) {
	return s.transition(ctx, vendorID, id, now, func(tx pgx.Tx) pgx.Row {
		return tx.QueryRow(ctx, `
			UPDATE vendor_sessions SET state = 'active', last_update_at = $3
			WHERE id = $1 AND vendor_id = $2 AND state = 'paused' AND expires_at > $3
			RETURNING `+sessionCols, id, vendorID, now)
	})
}

// transition runs a conditional state change. When nothing matched, it
// returns the current session with the reason. A request that asks for the
// state the session is already in returns the session unchanged.
func (s *Store) transition(ctx context.Context, vendorID, id string, now time.Time, update func(pgx.Tx) pgx.Row) (Session, error) {
	var sess Session
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var terr error
		sess, terr = scanSession(update(tx))
		if !errors.Is(terr, ErrNotFound) {
			return terr
		}
		sess, terr = classify(ctx, tx, vendorID, id, now)
		return terr
	})
	return sess, err
}

// ChangeMode switches between roaming and staying with a new expiry.
func (s *Store) ChangeMode(ctx context.Context, vendorID, id, mode string, expiresAt, now time.Time) (Session, error) {
	var sess Session
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var terr error
		sess, terr = scanSession(tx.QueryRow(ctx, `
			UPDATE vendor_sessions SET mode = $3, expires_at = $4, last_update_at = $5
			WHERE id = $1 AND vendor_id = $2 AND state IN ('active', 'paused') AND expires_at > $5
			RETURNING `+sessionCols, id, vendorID, mode, expiresAt, now))
		if !errors.Is(terr, ErrNotFound) {
			return terr
		}
		sess, terr = classify(ctx, tx, vendorID, id, now)
		if terr == nil {
			terr = ErrSessionNotOpen
		}
		return terr
	})
	return sess, err
}

// Finish ends an open session, clears its cell and deletes its detailed positions.
func (s *Store) Finish(ctx context.Context, vendorID, id string, now time.Time) (Session, error) {
	var sess Session
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var ferr error
		sess, ferr = scanSession(tx.QueryRow(ctx, `
			UPDATE vendor_sessions SET state = 'finished', ended_at = $3, cell_lat = NULL, cell_lng = NULL
			WHERE id = $1 AND vendor_id = $2 AND state IN ('active', 'paused')
			RETURNING `+sessionCols, id, vendorID, now))
		if errors.Is(ferr, ErrNotFound) {
			sess, ferr = scanSession(tx.QueryRow(ctx, `SELECT `+sessionCols+` FROM vendor_sessions WHERE id = $1 AND vendor_id = $2`, id, vendorID))
			if ferr == nil {
				ferr = ErrSessionEnded
			}
			return ferr
		}
		if ferr != nil {
			return ferr
		}
		_, ferr = tx.Exec(ctx, `DELETE FROM session_positions WHERE session_id = $1`, id)
		return ferr
	})
	return sess, err
}

// OpenSessions lists every active or paused session for the cleaner.
func (s *Store) OpenSessions(ctx context.Context) ([]Session, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+sessionCols+` FROM vendor_sessions WHERE state IN ('active', 'paused')`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Session, error) { return scanSession(r) })
}

// ExpireIfUnchanged marks a session expired only if its state and
// last_update_at still match what the cleaner observed. A location update that
// raced in between leaves the session alone.
func (s *Store) ExpireIfUnchanged(ctx context.Context, observed Session, now time.Time) (bool, error) {
	var expired bool
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE vendor_sessions SET state = 'expired', ended_at = $4, cell_lat = NULL, cell_lng = NULL
			WHERE id = $1 AND state = $2 AND last_update_at IS NOT DISTINCT FROM $3`,
			observed.ID, observed.State, observed.LastUpdateAt, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		expired = true
		_, err = tx.Exec(ctx, `DELETE FROM session_positions WHERE session_id = $1`, observed.ID)
		return err
	})
	return expired, err
}

// PurgeEndedPositions deletes detailed positions left behind by any ended
// session. It is a backstop for Finish and ExpireIfUnchanged.
func (s *Store) PurgeEndedPositions(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM session_positions p USING vendor_sessions s
		WHERE p.session_id = s.id AND s.state IN ('finished', 'expired')`)
	return tag.RowsAffected(), err
}

// MapRow is a session candidate for the public map.
type MapRow struct {
	VendorID     string
	Code         string
	ShopName     string
	Goods        string
	Status       string
	Visibility   string
	Synthetic    bool
	SessionID    string
	Mode         string
	State        string
	Cell         geo.Point
	ExpiresAt    time.Time
	LastUpdateAt *time.Time
}

// MapCandidates returns active sessions of approved vendors whose cell is in
// box. Final visibility is decided in Go by visibility.Visible.
func (s *Store) MapCandidates(ctx context.Context, box geo.BBox, now time.Time) ([]MapRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT v.id, v.code, v.shop_name, v.goods, v.status, v.visibility, v.is_synthetic,
		       s.id, s.mode, s.state, s.cell_lat, s.cell_lng, s.expires_at, s.last_update_at
		FROM vendor_sessions s
		JOIN vendors v ON v.id = s.vendor_id
		WHERE s.state = 'active' AND v.status = 'approved'
		  AND s.cell_lat BETWEEN $1 AND $2 AND s.cell_lng BETWEEN $3 AND $4
		  AND s.expires_at > $5
		ORDER BY v.code
		LIMIT 500`, box.MinLat, box.MaxLat, box.MinLng, box.MaxLng, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (MapRow, error) {
		var m MapRow
		err := r.Scan(&m.VendorID, &m.Code, &m.ShopName, &m.Goods, &m.Status, &m.Visibility, &m.Synthetic,
			&m.SessionID, &m.Mode, &m.State, &m.Cell.Lat, &m.Cell.Lng, &m.ExpiresAt, &m.LastUpdateAt)
		return m, err
	})
}

// SessionWithVendor loads a session and its vendor for the notifier.
func (s *Store) SessionWithVendor(ctx context.Context, id string) (Session, Vendor, error) {
	sess, err := scanSession(s.Pool.QueryRow(ctx, `SELECT `+sessionCols+` FROM vendor_sessions WHERE id = $1`, id))
	if err != nil {
		return sess, Vendor{}, err
	}
	v, err := s.VendorByID(ctx, sess.VendorID)
	return sess, v, err
}

// CountPositions returns the number of detailed positions kept for a session.
func (s *Store) CountPositions(ctx context.Context, sessionID string) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM session_positions WHERE session_id = $1`, sessionID).Scan(&n)
	return n, err
}
