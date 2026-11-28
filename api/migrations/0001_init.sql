-- KAKILIMA initial schema.
-- Privacy rules encoded here:
--   * No table stores a resident's live device location. The only resident
--     location is home_areas, which holds a grid cell center, never a raw point.
--   * Vendor positions are grid cell centers. vendor_sessions keeps only the
--     last cell, and only while the session is active (cleared otherwise).
--   * session_positions is temporary and is deleted when a session ends.

-- gen_random_uuid() is built into PostgreSQL 13+, no extension needed.

CREATE TABLE vendors (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code          text NOT NULL UNIQUE CHECK (code ~ '^[2-9A-HJ-NP-Z]{6}$'),
    shop_name     text NOT NULL CHECK (char_length(shop_name) BETWEEN 3 AND 60),
    shop_name_key text NOT NULL UNIQUE,
    goods         text NOT NULL CHECK (char_length(goods) BETWEEN 3 AND 120),
    password_hash text NOT NULL,
    status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    visibility    text NOT NULL DEFAULT 'followers' CHECK (visibility IN ('followers', 'everyone')),
    is_synthetic  boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    -- Database-level backstop for the rule enforced in the API:
    -- only approved vendors may be visible to everyone nearby.
    CONSTRAINT vendors_everyone_requires_approval CHECK (visibility = 'followers' OR status = 'approved')
);

CREATE TABLE vendor_sessions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_id      uuid NOT NULL REFERENCES vendors (id) ON DELETE CASCADE,
    mode           text NOT NULL CHECK (mode IN ('roaming', 'staying')),
    state          text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'paused', 'finished', 'expired')),
    cell_lat       double precision,
    cell_lng       double precision,
    last_seq       bigint NOT NULL DEFAULT 0,
    expires_at     timestamptz NOT NULL,
    last_update_at timestamptz,
    started_at     timestamptz NOT NULL DEFAULT now(),
    ended_at       timestamptz,
    CONSTRAINT vendor_sessions_cell_pair CHECK ((cell_lat IS NULL) = (cell_lng IS NULL)),
    CONSTRAINT vendor_sessions_cell_only_when_active CHECK (state = 'active' OR cell_lat IS NULL),
    CONSTRAINT vendor_sessions_ended CHECK ((state IN ('finished', 'expired')) = (ended_at IS NOT NULL))
);

-- At most one active or paused session per vendor.
CREATE UNIQUE INDEX vendor_sessions_one_open ON vendor_sessions (vendor_id) WHERE state IN ('active', 'paused');
CREATE INDEX vendor_sessions_map ON vendor_sessions (cell_lat, cell_lng) WHERE state = 'active';
CREATE INDEX vendor_sessions_open_expiry ON vendor_sessions (expires_at) WHERE state IN ('active', 'paused');

CREATE TABLE session_positions (
    id          bigserial PRIMARY KEY,
    session_id  uuid NOT NULL REFERENCES vendor_sessions (id) ON DELETE CASCADE,
    seq         bigint NOT NULL,
    cell_lat    double precision NOT NULL,
    cell_lng    double precision NOT NULL,
    recorded_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (session_id, seq)
);

CREATE TABLE residents (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    nickname      text NOT NULL CHECK (char_length(nickname) BETWEEN 3 AND 30),
    nickname_key  text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    is_synthetic  boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE follows (
    resident_id uuid NOT NULL REFERENCES residents (id) ON DELETE CASCADE,
    vendor_id   uuid NOT NULL REFERENCES vendors (id) ON DELETE CASCADE,
    muted       boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resident_id, vendor_id)
);
CREATE INDEX follows_vendor ON follows (vendor_id);

CREATE TABLE home_areas (
    resident_id uuid PRIMARY KEY REFERENCES residents (id) ON DELETE CASCADE,
    cell_lat    double precision NOT NULL,
    cell_lng    double precision NOT NULL,
    radius_m    integer NOT NULL CHECK (radius_m BETWEEN 100 AND 5000),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE push_subscriptions (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    resident_id     uuid NOT NULL REFERENCES residents (id) ON DELETE CASCADE,
    endpoint        text NOT NULL UNIQUE,
    p256dh          text NOT NULL,
    auth            text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_success_at timestamptz
);
CREATE INDEX push_subscriptions_resident ON push_subscriptions (resident_id);

CREATE TABLE quiet_hours (
    resident_id  uuid PRIMARY KEY REFERENCES residents (id) ON DELETE CASCADE,
    start_minute integer NOT NULL CHECK (start_minute BETWEEN 0 AND 1439),
    end_minute   integer NOT NULL CHECK (end_minute BETWEEN 0 AND 1439),
    timezone     text NOT NULL DEFAULT 'Asia/Jakarta',
    CONSTRAINT quiet_hours_not_empty CHECK (start_minute <> end_minute)
);

CREATE TABLE notification_log (
    id          bigserial PRIMARY KEY,
    resident_id uuid NOT NULL REFERENCES residents (id) ON DELETE CASCADE,
    vendor_id   uuid NOT NULL REFERENCES vendors (id) ON DELETE CASCADE,
    session_id  uuid NOT NULL REFERENCES vendor_sessions (id) ON DELETE CASCADE,
    sent_at     timestamptz NOT NULL DEFAULT now(),
    result      text NOT NULL CHECK (result IN ('pending', 'sent', 'failed'))
);
-- One notification per follower per session. Failed attempts do not hold the slot.
CREATE UNIQUE INDEX notification_log_once ON notification_log (resident_id, session_id) WHERE result IN ('pending', 'sent');
CREATE INDEX notification_log_daily ON notification_log (resident_id, sent_at);

CREATE TABLE auth_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash   bytea NOT NULL UNIQUE,
    subject_type text NOT NULL CHECK (subject_type IN ('vendor', 'resident')),
    subject_id   uuid NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz
);
CREATE INDEX auth_tokens_subject ON auth_tokens (subject_type, subject_id);

-- Keys are SHA-256 hashes, so raw IP addresses and names are not stored here.
CREATE TABLE login_attempts (
    id           bigserial PRIMARY KEY,
    key_type     text NOT NULL CHECK (key_type IN ('account', 'ip')),
    key_hash     bytea NOT NULL,
    attempted_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX login_attempts_lookup ON login_attempts (key_type, key_hash, attempted_at);

-- Test-only: timestamped push probes used to measure notification delay on
-- real devices. Written only when test endpoints are enabled.
CREATE TABLE push_probes (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    resident_id  uuid NOT NULL REFERENCES residents (id) ON DELETE CASCADE,
    label        text NOT NULL DEFAULT '',
    sent_at      timestamptz NOT NULL DEFAULT now(),
    send_result  text NOT NULL DEFAULT 'pending' CHECK (send_result IN ('pending', 'sent', 'failed')),
    received_at  timestamptz,
    client_received_at timestamptz
);
