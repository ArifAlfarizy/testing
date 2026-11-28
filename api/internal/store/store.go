// Package store is the only place that talks SQL. Every query is parameterized.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Errors returned by the store.
var (
	ErrNotFound      = errors.New("not found")
	ErrNameTaken     = errors.New("name taken")
	ErrSessionExists = errors.New("open session exists")
)

// Store wraps the connection pool.
type Store struct {
	Pool *pgxpool.Pool
}

// New returns a Store.
func New(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }

// Ping checks the database.
func (s *Store) Ping(ctx context.Context) error { return s.Pool.Ping(ctx) }

func uniqueViolation(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && (constraint == "" || pg.ConstraintName == constraint)
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Vendor is a vendor account.
type Vendor struct {
	ID           string
	Code         string
	ShopName     string
	Goods        string
	PasswordHash string
	Status       string
	Visibility   string
	Synthetic    bool
	CreatedAt    time.Time
}

const vendorCols = `id, code, shop_name, goods, password_hash, status, visibility, is_synthetic, created_at`

func scanVendor(row pgx.Row) (Vendor, error) {
	var v Vendor
	err := row.Scan(&v.ID, &v.Code, &v.ShopName, &v.Goods, &v.PasswordHash, &v.Status, &v.Visibility, &v.Synthetic, &v.CreatedAt)
	return v, notFound(err)
}

// codeAlphabet avoids look-alike characters (0/O, 1/I).
const codeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// NewVendorCode returns a random six-character share code.
func NewVendorCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b)
}

// CreateVendor inserts a pending vendor with followers-only visibility.
func (s *Store) CreateVendor(ctx context.Context, shopName, nameKey, goods, hash string, synthetic bool) (Vendor, error) {
	for range 5 {
		v, err := scanVendor(s.Pool.QueryRow(ctx, `
			INSERT INTO vendors (code, shop_name, shop_name_key, goods, password_hash, is_synthetic)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING `+vendorCols,
			NewVendorCode(), shopName, nameKey, goods, hash, synthetic))
		switch {
		case uniqueViolation(err, "vendors_shop_name_key_key"):
			return Vendor{}, ErrNameTaken
		case uniqueViolation(err, "vendors_code_key"):
			continue
		default:
			return v, err
		}
	}
	return Vendor{}, errors.New("could not allocate a unique vendor code")
}

// VendorByNameKey looks a vendor up by login name.
func (s *Store) VendorByNameKey(ctx context.Context, key string) (Vendor, error) {
	return scanVendor(s.Pool.QueryRow(ctx, `SELECT `+vendorCols+` FROM vendors WHERE shop_name_key = $1`, key))
}

// VendorByID looks a vendor up by id.
func (s *Store) VendorByID(ctx context.Context, id string) (Vendor, error) {
	return scanVendor(s.Pool.QueryRow(ctx, `SELECT `+vendorCols+` FROM vendors WHERE id = $1`, id))
}

// VendorByCode looks a vendor up by share code.
func (s *Store) VendorByCode(ctx context.Context, code string) (Vendor, error) {
	return scanVendor(s.Pool.QueryRow(ctx, `SELECT `+vendorCols+` FROM vendors WHERE code = $1`, code))
}

// SetVendorVisibility stores the visibility. The database CHECK rejects
// "everyone" for unapproved vendors as a second line of defense.
func (s *Store) SetVendorVisibility(ctx context.Context, id, value string) (Vendor, error) {
	return scanVendor(s.Pool.QueryRow(ctx, `UPDATE vendors SET visibility = $2 WHERE id = $1 RETURNING `+vendorCols, id, value))
}

// SetVendorStatus changes approval status. Leaving "approved" also resets
// visibility to followers only.
func (s *Store) SetVendorStatus(ctx context.Context, code, status string) (Vendor, error) {
	return scanVendor(s.Pool.QueryRow(ctx, `
		UPDATE vendors
		SET status = $2,
		    visibility = CASE WHEN $2 = 'approved' THEN visibility ELSE 'followers' END
		WHERE code = $1
		RETURNING `+vendorCols, code, status))
}

// PendingVendors lists vendors waiting for approval, oldest first.
func (s *Store) PendingVendors(ctx context.Context) ([]Vendor, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+vendorCols+` FROM vendors WHERE status = 'pending' ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Vendor, error) { return scanVendor(r) })
}

// SetVendorPassword replaces the password hash and revokes all tokens.
func (s *Store) SetVendorPassword(ctx context.Context, id, hash string, now time.Time) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE vendors SET password_hash = $2 WHERE id = $1`, id, hash)
		if err != nil {
			return err
		}
		return revokeAll(ctx, tx, tag.RowsAffected(), "vendor", id, now)
	})
}

// SetResidentPassword replaces the password hash and revokes all tokens.
func (s *Store) SetResidentPassword(ctx context.Context, id, hash string, now time.Time) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE residents SET password_hash = $2 WHERE id = $1`, id, hash)
		if err != nil {
			return err
		}
		return revokeAll(ctx, tx, tag.RowsAffected(), "resident", id, now)
	})
}

func revokeAll(ctx context.Context, tx pgx.Tx, updated int64, subject, id string, now time.Time) error {
	if updated == 0 {
		return ErrNotFound
	}
	_, err := tx.Exec(ctx, `UPDATE auth_tokens SET revoked_at = $3 WHERE subject_type = $1 AND subject_id = $2 AND revoked_at IS NULL`, subject, id, now)
	return err
}

// Resident is a resident account.
type Resident struct {
	ID           string
	Nickname     string
	PasswordHash string
	Synthetic    bool
	CreatedAt    time.Time
}

const residentCols = `id, nickname, password_hash, is_synthetic, created_at`

func scanResident(row pgx.Row) (Resident, error) {
	var r Resident
	err := row.Scan(&r.ID, &r.Nickname, &r.PasswordHash, &r.Synthetic, &r.CreatedAt)
	return r, notFound(err)
}

// CreateResident inserts a resident.
func (s *Store) CreateResident(ctx context.Context, nickname, key, hash string, synthetic bool) (Resident, error) {
	r, err := scanResident(s.Pool.QueryRow(ctx, `
		INSERT INTO residents (nickname, nickname_key, password_hash, is_synthetic)
		VALUES ($1, $2, $3, $4) RETURNING `+residentCols, nickname, key, hash, synthetic))
	if uniqueViolation(err, "residents_nickname_key_key") {
		return Resident{}, ErrNameTaken
	}
	return r, err
}

// ResidentByNameKey looks a resident up by login name.
func (s *Store) ResidentByNameKey(ctx context.Context, key string) (Resident, error) {
	return scanResident(s.Pool.QueryRow(ctx, `SELECT `+residentCols+` FROM residents WHERE nickname_key = $1`, key))
}

// ResidentByID looks a resident up by id.
func (s *Store) ResidentByID(ctx context.Context, id string) (Resident, error) {
	return scanResident(s.Pool.QueryRow(ctx, `SELECT `+residentCols+` FROM residents WHERE id = $1`, id))
}

// Token is a validated session token.
type Token struct {
	ID          string
	SubjectType string
	SubjectID   string
	ExpiresAt   time.Time
}

// CreateToken stores the hash of a new token.
func (s *Store) CreateToken(ctx context.Context, hash []byte, subjectType, subjectID string, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO auth_tokens (token_hash, subject_type, subject_id, expires_at) VALUES ($1, $2, $3, $4)`,
		hash, subjectType, subjectID, expires)
	return err
}

// LookupToken returns the token if it exists, is not revoked and has not expired.
func (s *Store) LookupToken(ctx context.Context, hash []byte, now time.Time) (Token, error) {
	var t Token
	err := s.Pool.QueryRow(ctx, `
		SELECT id, subject_type, subject_id, expires_at FROM auth_tokens
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2`, hash, now).
		Scan(&t.ID, &t.SubjectType, &t.SubjectID, &t.ExpiresAt)
	return t, notFound(err)
}

// RevokeToken marks a token revoked.
func (s *Store) RevokeToken(ctx context.Context, id string, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE auth_tokens SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, id, now)
	return err
}

// LoginFailures returns the number of failures since since and the oldest one.
func (s *Store) LoginFailures(ctx context.Context, keyType string, hash []byte, since time.Time) (int, time.Time, error) {
	var n int
	var oldest *time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT count(*), min(attempted_at) FROM login_attempts
		WHERE key_type = $1 AND key_hash = $2 AND attempted_at > $3`, keyType, hash, since).Scan(&n, &oldest)
	if oldest == nil {
		return n, time.Time{}, err
	}
	return n, *oldest, err
}

// RecordLoginFailure stores one failed attempt.
func (s *Store) RecordLoginFailure(ctx context.Context, keyType string, hash []byte, at time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO login_attempts (key_type, key_hash, attempted_at) VALUES ($1, $2, $3)`, keyType, hash, at)
	return err
}

// ClearLoginFailures removes failures for a key after a successful login.
func (s *Store) ClearLoginFailures(ctx context.Context, keyType string, hash []byte) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM login_attempts WHERE key_type = $1 AND key_hash = $2`, keyType, hash)
	return err
}

// PruneAuth deletes old login attempts and long-dead tokens.
func (s *Store) PruneAuth(ctx context.Context, now time.Time) error {
	if _, err := s.Pool.Exec(ctx, `DELETE FROM login_attempts WHERE attempted_at < $1`, now.Add(-24*time.Hour)); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM auth_tokens WHERE expires_at < $1 OR revoked_at < $1`, now.Add(-7*24*time.Hour))
	return err
}

// EndOpenSessions finishes any open session of a vendor (used when an account
// is rejected) and deletes its detailed positions.
func (s *Store) EndOpenSessions(ctx context.Context, vendorID string, now time.Time) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE vendor_sessions SET state = 'finished', ended_at = $2, cell_lat = NULL, cell_lng = NULL
			WHERE vendor_id = $1 AND state IN ('active', 'paused')`, vendorID, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			DELETE FROM session_positions p USING vendor_sessions s
			WHERE p.session_id = s.id AND s.vendor_id = $1 AND s.state IN ('finished', 'expired')`, vendorID)
		return err
	})
}

// UpsertSyntheticVendor creates or resets a demo vendor with a fixed code.
// It refuses to touch a real (non-synthetic) account that happens to share the name or code.
func (s *Store) UpsertSyntheticVendor(ctx context.Context, code, shopName, goods, hash, status, visibility string) (Vendor, error) {
	return scanVendor(s.Pool.QueryRow(ctx, `
		INSERT INTO vendors (code, shop_name, shop_name_key, goods, password_hash, status, visibility, is_synthetic)
		VALUES ($1, $2, lower($2), $3, $4, $5, $6, true)
		ON CONFLICT (code) DO UPDATE SET shop_name = EXCLUDED.shop_name, shop_name_key = EXCLUDED.shop_name_key,
		    goods = EXCLUDED.goods, password_hash = EXCLUDED.password_hash, status = EXCLUDED.status,
		    visibility = EXCLUDED.visibility
		WHERE vendors.is_synthetic
		RETURNING `+vendorCols, code, shopName, goods, hash, status, visibility))
}

// UpsertSyntheticResident creates or resets a demo resident.
func (s *Store) UpsertSyntheticResident(ctx context.Context, nickname, hash string) (Resident, error) {
	return scanResident(s.Pool.QueryRow(ctx, `
		INSERT INTO residents (nickname, nickname_key, password_hash, is_synthetic)
		VALUES ($1, lower($1), $2, true)
		ON CONFLICT (nickname_key) DO UPDATE SET password_hash = EXCLUDED.password_hash
		WHERE residents.is_synthetic
		RETURNING `+residentCols, nickname, hash))
}
