# KAKILIMA

Prototype for STACK 2026, Team DADA. KAKILIMA tells residents when the street
vendors they follow are near home, and helps vendors reach their regular
customers. No commission, no ratings, and residents' live location is never
tracked. Trial area: one neighbourhood in Pondok Labu, Cilandak, Jakarta
Selatan. **All demo data is synthetic.**

| Folder | What | Stack |
| --- | --- | --- |
| `api/` | Backend | Go 1.26, PostgreSQL 17, chi, pgx, webpush-go |
| `pwa/` | Resident web app (installable PWA) | React 19, Vite, Leaflet + OpenStreetMap, own service worker |
| `vendor/` | Vendor Android app | Expo SDK 58 development build, expo-location, expo-task-manager |
| `docs/` | Deploy guide and device test procedures | |

UI text is Indonesian. Code, comments and docs are English.

## Architecture

```
 Vendor app (Android)                        Resident PWA (browser)
 ┌───────────────────────┐                   ┌──────────────────────────┐
 │ round GPS to 250 m    │                   │ map + list (poll 20 s,   │
 │ cell on the phone     │                   │ paused when tab hidden)  │
 │ adaptive 2-5 min send │                   │ follow, home area, alerts│
 │ offline queue (5 max) │                   │ service worker (push)    │
 └──────────┬────────────┘                   └──────┬───────────▲───────┘
            │ HTTPS: start, location, pause,         │ HTTPS      │ Web Push
            │ finish, followers-nearby count         │            │ (VAPID, TTL 5 min)
            ▼                                        ▼            │
 ┌─────────────────────────────────────────────────────────┐  ┌───┴──────────────┐
 │ Go API                                                  │  │ browser push      │
 │  rounds to the grid again ─► vendor_sessions (last cell)│  │ service (FCM,     │
 │  session_positions (temporary, deleted at session end)  │  │ Apple, Mozilla)   │
 │  map query + visibility rules (pure Go function)        │  └───▲──────────────┘
 │  async notifier: followers' home cells, Haversine,      │──────┘
 │    mute, quiet hours, once per session, daily limit     │
 │  cleaner (every 60 s, table-driven): expire sessions,   │
 │    delete leftover positions                            │
 └─────────────────────────┬───────────────────────────────┘
                           ▼
                      PostgreSQL
```

Data flow, in the order of the proposal: vendor registers or logs in → taps
Mulai berjualan and picks Jalan keliling (roaming) or Mangkal (staying put) →
the app sends grid cells (repeatedly when roaming, once when staying) → the
PWA polls vendors inside the visible map → a resident follows and saves a home
area → on each new vendor cell the API checks followers' home cells and sends
Web Push → the vendor taps Selesai and the session ends.

## Quick start (local)

Requirements: Docker with Compose, Go 1.26, Node 22. Ports 55432 (DB), 8787
(API) and 5174 (PWA) must be free; override with `DB_HOST_PORT` and
`API_HOST_PORT` if needed.

```sh
make up          # creates .env with fresh secrets on first run, starts PostgreSQL + API, applies migrations
make seed        # synthetic vendors and residents; prints the demo password (safe to repeat)
make pwa-install && make pwa-dev     # resident PWA on http://localhost:5174
make simulate    # walks synthetic vendors around Pondok Labu (Ctrl+C finishes their sessions)
```

Open http://localhost:5174, log in as `Demo Rina` with the printed password,
and watch the followed vendors move. `make help` lists every task.

Admin tasks during the trial (no web admin page by design):

```sh
make admin ARGS='pending'
make admin ARGS='approve DMKPZ6'
make admin ARGS='reject DMKPZ6'
make admin ARGS='reset-password vendor "Bakso Pak Ujang"'
make admin ARGS='reset-password resident Rina'
```

Vendor app on an emulator or phone: see [docs/deploy.md](docs/deploy.md#4-vendor-app-apk).

## Tests and checks

```sh
make test        # Go tests with -race on a throwaway PostgreSQL (docker-compose.test.yml), PWA (vitest), vendor (jest)
make lint        # go vet + golangci-lint, oxlint + tsc (PWA), eslint + tsc (vendor)
make check       # both
```

What the Go tests cover, by file:

| File | Covers |
| --- | --- |
| `internal/geo/geo_test.go` | Haversine against known distances, grid snapping (idempotent, error bound, cell size) |
| `internal/roaming/interval_test.go` | Adaptive interval |
| `internal/notify/eligibility_test.go` | Quiet hours (incl. across midnight, WIB not UTC), mute, duplicates, daily limit, radius |
| `internal/session/rules_test.go` | Expiry rules (staying, max duration, silent roaming, paused) |
| `internal/visibility/visibility_test.go` | Who sees which vendor |
| `internal/config/config_test.go` | Missing or wrong config (incl. VAPID) stops startup |
| `internal/store/sql_static_test.go` | Every SQL statement is a compile-time constant (parameters only) |
| `internal/httpapi/*_test.go` | Integration with real PostgreSQL: auth, lockout, revoked tokens, secrets never logged, CORS, body limit, sessions, races, expiry, cleaner after restart, full notification path to a fake push service that decrypts RFC 8291 payloads, 404/410 cleanup, privacy tests (a) to (e), test endpoints, OpenAPI matches routes |

Privacy tests: (a) `TestPrivacyPublicResponsesOnlyContainGridCells`,
(b) `TestPrivacyVendorNeverSeesResidentIdentity`,
(c) `TestPrivacyNoResidentLiveLocationStorage`,
(d) `TestPrivacyPositionsDeletedOnFinishAndLateUpdateRejected`, `TestStayingSessionExpires`, `TestSilentRoamingSessionIsHiddenThenExpired`,
(e) `TestPrivacyPendingVendorIsInvisibleAndLocked`.

## Configuration

All settings come from environment variables; see [.env.example](.env.example)
for the full list with defaults. The server refuses to start, naming each
problem, when a required value is missing or invalid (including a VAPID key
pair that does not match).

| Variable | Default | Meaning |
| --- | --- | --- |
| `DATABASE_URL` | required | PostgreSQL connection string |
| `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` | required | Web Push keys (`make vapid`) |
| `VAPID_SUBJECT` | required | Contact for push services (`mailto:` or https URL) |
| `APP_ENV` | `development` | `production` forbids `PUSH_ALLOW_ANY_ENDPOINT` |
| `HTTP_ADDR` / `PORT` | `:8787` | Listen address (`PORT` is what free hosts inject) |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5174` | Exact PWA origins, comma separated, no wildcard |
| `PUBLIC_APP_URL` | `http://localhost:5174` | PWA origin |
| `TRUSTED_PROXY_HOPS` | `0` | Set to `1` behind one reverse proxy |
| `MAX_BODY_BYTES` | `16384` | Request body limit |
| `GRID_CELL_METERS` | `250` | Size of the approximate-area grid |
| `HOME_RADIUS_OPTIONS_M` / `HOME_RADIUS_DEFAULT_M` | `300,500,800` / `500` | "Near home" radius choices |
| `ROAMING_INTERVAL_MIN_SEC` / `_MAX_SEC` | `120` / `300` | Adaptive roaming interval bounds |
| `ROAMING_STALE_HIDE_SEC` | `600` | Roaming session hidden after this long without an update |
| `ROAMING_STALE_EXPIRE_SEC` | `1800` | ...and expired after this long |
| `SESSION_MAX_MINUTES` | `600` | Any session ends after this |
| `STAYING_OPTIONS_MIN` | `30,60,120,180` | Mangkal durations offered |
| `LOCATION_MAX_AGE_SEC` | `900` | Older queued positions are rejected |
| `NOTIFY_TTL_SEC` | `300` | Push TTL, so stale alerts are dropped |
| `NOTIFY_DAILY_LIMIT` | `5` | Alerts per resident per day (WIB) |
| `CLEANUP_INTERVAL_SEC` | `60` | Cleaner period |
| `TOKEN_TTL_DAYS` | `30` | Login token lifetime |
| `LOGIN_MAX_PER_ACCOUNT` / `LOGIN_MAX_PER_IP` / `LOGIN_LOCK_MINUTES` | `5` / `20` / `15` | Failed-login lockout |
| `BCRYPT_COST` | `11` | Password hashing cost |
| `ENABLE_TEST_ENDPOINTS` / `TEST_ENDPOINTS_TOKEN` | `false` / empty | Simulator and push-delay probes |
| `PUSH_ALLOW_ANY_ENDPOINT` | `false` | Tests only: accept non-browser push endpoints |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

PWA build: `VITE_API_BASE_URL`, optional `VITE_TILE_URL` and
`VITE_TILE_ATTRIBUTION`. Vendor app build: `EXPO_PUBLIC_API_BASE_URL`,
`EXPO_PUBLIC_RESIDENT_APP_URL`.

## Decisions

The proposal left three questions open. These defaults are implemented and
**need team confirmation**:

1. **How residents find followers-only vendors.** Every vendor gets a short
   code (for example `DMBKS2`) and a public profile link `/p/<code>` on the
   PWA showing only shop name and goods, no location. The vendor shares it from
   the app (Bagikan tautan); residents open it, or type the code, to follow.
   Pending and rejected vendors' links answer exactly like unknown codes, so a
   vendor becomes followable only after approval.
2. **Approximate area and "near".** Positions are rounded to a grid of about
   250 m cells (`GRID_CELL_METERS`) on the vendor's phone and again on the
   server. Residents choose 300, 500 or 800 m (default 500 m) around their home
   cell. Distance is Haversine between cell centres.
3. **Approvals and password resets.** Done by the team with the CLI
   `api/cmd/admin` (pending, approve, reject, reset-password). No admin web
   page, no e-mail or SMS reset flow.

Other choices made while building:

* **Session tokens: opaque random tokens**, stored as SHA-256 hashes with an
  expiry and a revoke time. Chosen over JWT because logout and admin password
  resets must take effect immediately, and a database lookup per request is
  cheap at this scale. No signing key to manage or rotate.
* **Passwords:** bcrypt (cost 11). Minimum 6 characters, common passwords and
  passwords equal to the name are rejected with a message saying what to fix.
* **Logins:** vendors log in with their shop name (unique, case-insensitive),
  residents with their nickname. Failed logins are limited per account and per
  IP; keys are stored hashed.
* **Pending vendors** can start sessions (to try the app), but nobody sees them
  until approved: not the public map, not followers, not the profile link.
  Rejecting a vendor ends any open session.
* **Paused** sessions are hidden and their last cell is cleared. **Resume**
  shows the vendor again only after a fresh position arrives.
* **Notification rule:** one push per follower per session, at most
  `NOTIFY_DAILY_LIMIT` per resident per WIB day, never while paused, muted, in
  quiet hours or without a subscription. A transient push failure frees the
  slot so the next position retries; 404 and 410 delete the subscription.
* **List order:** vendors are listed by share code, a stable order that
  carries no meaning. There is no ranking or sorting by any quality.
* **Followers-nearby count** counts followers whose home cell is within their
  own chosen radius, including muted ones. It is only a number.
* **Staying put** sends one position and runs nothing in the background, so it
  has no persistent notification. Roaming runs an Android foreground service
  with a permanent notification.
* **Vendor app:** swiping the app away keeps Roaming running (the notification
  stays). Force-stopping it ends tracking; the server hides the vendor after
  10 minutes and expires the session after 30.
* **Map tiles:** the OpenStreetMap community tile server with the required
  attribution, configurable via `VITE_TILE_URL`. Its usage policy suits a small
  trial; switch providers before wider use.

## Privacy guarantees (enforced in code and tested)

* The resident's device location is never sent. "Lokasi saya" only recentres
  the map on the phone. The home area is a point the resident taps on the map,
  stored as a grid cell. Map viewports are not stored.
* Vendor positions are rounded to grid cells on the phone and again on the
  server; public responses only ever contain cell centres.
* `session_positions` rows are deleted when a session finishes or expires; the
  last cell in `vendor_sessions` exists only while the session is active. The
  cleaner reads only tables, so this survives restarts.
* Vendors only get a count of nearby followers, never names, ids or homes.
* Pending vendors are invisible; "everyone nearby" is refused by the API and
  by a database CHECK constraint until approval.
* Logs record route patterns, status and duration only: no bodies, query
  strings, passwords, tokens, push endpoints or coordinates.

## Technical limits

* **iPhone:** Web Push works only for a PWA added to the Home Screen on
  iOS 16.4 or newer, opened from that icon. The PWA detects this and shows a
  short guide; the map works without push.
* **In-app browsers** (WhatsApp, Instagram, Facebook, LINE...) often lack Web
  Push. The PWA shows "Buka di peramban" with a copy-link fallback.
* **Battery savers:** Android brands with aggressive battery management may
  delay pushes and stop the vendor's foreground service. The push TTL is 5
  minutes, so very late alerts are dropped instead of shown. Measure with
  [docs/device-tests.md](docs/device-tests.md).
* **Android background location** requires "Allow all the time" for Roaming;
  the app explains why before Android asks. Without it, vendors can use Mangkal.
* **Force-stopped vendor app:** cannot send anything; the server hides and
  then expires the session (10 and 30 minutes by default).
* **Free hosting sleeps:** the first request after idling can take tens of
  seconds. Both apps show "Menghubungkan ke server" and retry. Wake it before
  a demo with `./scripts/wake.sh https://<api-host>` (or `make wake
  API_BASE_URL=...`).
* **HTTPS is required** on phones for service workers, push and release-build
  networking. Use a deployed host or a tunnel, not a LAN IP. See
  [docs/deploy.md](docs/deploy.md).

## Not built (on purpose)

Reviews and stars, regular-customer requests, photo verification, Google
sign-in, resident invitations, Play Store release, payments, chat, vendor
ranking or sorting, AI, account deletion, and "forgot password" by e-mail or
SMS. There are no tables, endpoints or screens for any of these.

## Repository layout

```
api/
  cmd/server      HTTP server (applies migrations on start)
  cmd/migrate     apply migrations only
  cmd/seed        synthetic demo data
  cmd/simulate    walk synthetic vendors through the test-only API
  cmd/admin       approve/reject vendors, reset passwords
  cmd/vapidkeys   print a new VAPID key pair
  internal/...    geo, roaming, session, visibility, notify, auth, store, httpapi, cleanup
  migrations/     ordered SQL migrations (the schema)
  openapi.yaml    API documentation (checked against the router by a test)
pwa/              resident PWA (public/sw.js is the service worker)
vendor/           vendor Android app (src/logic is pure and tested)
docs/             deploy.md, device-tests.md
scripts/          make-env.sh, wake.sh, make-icons.mjs
```
