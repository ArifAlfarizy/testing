# Deploying for phone tests (free tiers only)

Phones need **HTTPS**: browsers only allow service workers and Web Push on
secure origins, and Android blocks plain HTTP to arbitrary hosts in release
builds. A LAN address like `http://192.168.1.10:8787` is not enough. Use either
a deployed HTTPS host (Option A) or a tunnel to your laptop (Option B).

The provider names below are examples that offered a free tier when this guide
was written. Free tiers change: check each provider's current pricing page,
and do not enter a payment method.

## What runs where

| Part | What it is | Example free host |
| --- | --- | --- |
| PostgreSQL | managed Postgres 15+ | Neon or Supabase free project |
| API | Docker image from `api/Dockerfile` | Render free web service, or Koyeb free instance |
| PWA | static files from `pwa/dist` | Cloudflare Pages or Netlify |
| Vendor app | Android APK | built locally, installed by USB or file share |

## Secrets

Generate once and store only in the hosts' secret settings (never in git):

```sh
make vapid                       # VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY
openssl rand -hex 24             # TEST_ENDPOINTS_TOKEN (only while testing)
```

Use the **same** VAPID key pair for the whole trial. Changing it invalidates
every resident's push subscription; they would have to turn alerts on again.

## Option A: deployed HTTPS

### 1. Database

1. Create a free Postgres project. Copy the connection string and make sure it
   ends with `?sslmode=require`.
2. Nothing else: the API applies the migrations in `api/migrations/` on start
   (idempotent, guarded by an advisory lock).

### 2. API

Create a web service from this repository with root directory `api/` and the
included `Dockerfile`. Set:

| Variable | Value |
| --- | --- |
| `APP_ENV` | `production` |
| `DATABASE_URL` | the connection string from step 1 |
| `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` | from `make vapid` |
| `VAPID_SUBJECT` | a contact address for push services, e.g. `mailto:tim@yourdomain` |
| `CORS_ALLOWED_ORIGINS` | the PWA origin, e.g. `https://kakilima.pages.dev` |
| `PUBLIC_APP_URL` | same PWA origin |
| `TRUSTED_PROXY_HOPS` | `1` (the host's load balancer adds one `X-Forwarded-For` entry; needed for per-IP login limits) |
| `ENABLE_TEST_ENDPOINTS` | `false`, or `true` with `TEST_ENDPOINTS_TOKEN` only during device tests |

The host provides `PORT`; the server listens on it automatically. Set the
health check path to `/healthz`.

Free web services usually **sleep after a period without traffic** and take
tens of seconds to wake. Free databases may suspend too. Both apps show
"Menghubungkan ke server" and retry, but wake everything before a demo:

```sh
./scripts/wake.sh https://<api-host>   # calls /healthz (which also touches the database) until it answers 200
```

Seed demo data and approve vendors with the same binaries, pointing at the
deployed database from your laptop:

```sh
cd api
DATABASE_URL='<connection string>' go run ./cmd/seed
DATABASE_URL='<connection string>' go run ./cmd/admin pending
DATABASE_URL='<connection string>' go run ./cmd/admin approve <code>
```

### 3. PWA

Build settings on the static host:

* Root directory: `pwa`
* Build command: `npm ci && npm run build`
* Output directory: `dist`
* Environment: `VITE_API_BASE_URL=https://<api-host>`

`pwa/public/_redirects` makes `/p/<code>` links work on hosts that read that
file (Cloudflare Pages, Netlify). On other hosts, configure "serve
`index.html` for unknown paths".

### 4. Vendor app (APK)

```sh
cd vendor
cp .env.example .env      # set EXPO_PUBLIC_API_BASE_URL and EXPO_PUBLIC_RESIDENT_APP_URL to the HTTPS hosts
npm ci
npx expo prebuild --platform android --clean
cd android
JAVA_HOME=/path/to/jdk-17-or-21 ./gradlew assembleRelease
# APK: android/app/build/outputs/apk/release/app-release.apk
```

The generated project signs release builds with the debug key. That is fine
for installing on test phones by USB (`adb install -r app-release.apk`) or by
sending the file, and it is not suitable for the Play Store (out of scope).

For day-to-day development use the development build instead:
`npx expo run:android` installs it and `npm start` serves JavaScript from
your laptop. Expo Go cannot be used because it does not support background
location with a custom task.

## Option B: tunnel to your laptop

Useful for a quick test without deploying. Cloudflare's quick tunnels need no
account; the URLs change every run.

```sh
make up                                    # API on :8787
cloudflared tunnel --url http://localhost:8787    # prints https://<random>.trycloudflare.com  (API)
VITE_API_BASE_URL=https://<api-tunnel> npm --prefix pwa run build
npx --prefix pwa vite preview --port 5174
cloudflared tunnel --url http://localhost:5174    # prints the PWA URL
```

Then set `CORS_ALLOWED_ORIGINS` and `PUBLIC_APP_URL` in `.env` to the PWA tunnel
URL, set `TRUSTED_PROXY_HOPS=1`, and restart the API (`make up`).
Build the vendor APK with `EXPO_PUBLIC_API_BASE_URL` set to the API tunnel.

## Before every demo

1. `./scripts/wake.sh https://<api-host>` until it prints `awake`.
2. Open the PWA once on the demo phone so the service worker and map tiles load.
3. If using the simulator: `ENABLE_TEST_ENDPOINTS=true` with a token, then
   `go run ./cmd/simulate -api https://<api-host> -token <token>`.
4. Afterwards set `ENABLE_TEST_ENDPOINTS=false` again.
