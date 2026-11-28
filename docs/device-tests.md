# Device tests

These tests need real phones and cannot run in CI. The proposal has no
measured data yet, so every result table below is intentionally empty. Fill in
only what you measured. Do not copy numbers from elsewhere.

## Before you start

1. Deploy the API and the PWA with HTTPS (see [deploy.md](deploy.md)). Push
   notifications and background location do not work over plain `http://` on
   a local network address.
2. On the API set `ENABLE_TEST_ENDPOINTS=true` and a long random
   `TEST_ENDPOINTS_TOKEN` for the test period only. Turn it off afterwards.
3. Wake the server: `./scripts/wake.sh https://<api-host>`.
4. Export the values used below:

   ```sh
   export API=https://<api-host>
   export TOKEN=<TEST_ENDPOINTS_TOKEN>
   ```

5. Write down for every phone: brand, model, Android or iOS version, browser
   version, battery saver setting, and whether the phone was charging.

## Test 1: notification delay

Measures the time from the server handing a push to the push service until
the phone's service worker receives it.

`delay_ms` = server time when the receipt arrived minus server time when the
probe was sent. Both timestamps come from the server clock, so phone clock
drift does not matter. It includes the time the receipt itself takes to upload,
so it slightly overstates the real delay. `client_received_at` (phone clock) is
stored too, for reference only.

### Devices and conditions

| Label to use | Device | Condition |
| --- | --- | --- |
| `iphone-homescreen-unlocked` | iPhone, iOS 16.4 or newer | PWA opened from the Home Screen icon, then app closed, phone unlocked |
| `iphone-homescreen-locked` | same | screen locked for at least 5 minutes |
| `android-normal-locked` | Android, Chrome | battery saver off, screen locked 5+ minutes |
| `android-saver-locked` | Android, Chrome (preferably a brand with aggressive battery management) | battery saver on, screen locked 5+ minutes |
| `android-saver-locked-30m` | same | battery saver on, screen locked 30+ minutes (deep sleep) |

### Steps per device

1. Open the PWA in the browser (iPhone: Safari, Share, Add to Home Screen, then
   open it from the icon).
2. Create an account with a nickname like `uji-iphone-1`.
3. Open Peringatan and tap Nyalakan peringatan. Allow notifications.
4. Put the phone in the condition from the table.
5. From a computer, send 10 probes, two minutes apart:

   ```sh
   for i in $(seq 1 10); do
     curl -s -X POST "$API/api/v1/test/push-probes" \
       -H "X-Test-Token: $TOKEN" -H "Content-Type: application/json" \
       -d '{"nickname":"uji-iphone-1","label":"iphone-homescreen-locked"}'
     echo; sleep 120
   done
   ```

6. Note whether each notification was shown on the phone.
7. Read the results:

   ```sh
   curl -s "$API/api/v1/test/push-probes" -H "X-Test-Token: $TOKEN"
   ```

   A probe with `received_at: null` never reached the service worker (or the
   receipt could not be sent).

### Results

| Label | Probes sent | Shown on phone | Receipts | Median delay_ms | Max delay_ms | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| iphone-homescreen-unlocked | | | | | | |
| iphone-homescreen-locked | | | | | | |
| android-normal-locked | | | | | | |
| android-saver-locked | | | | | | |
| android-saver-locked-30m | | | | | | |

## Test 2: end-to-end alert with the simulator

Checks the real path: vendor position, proximity check, push, notification
tap opening the map with the vendor selected.

1. `make seed` on the deployed database (or run the seed binary with the
   deployed `DATABASE_URL`). Note the demo password it prints.
2. On the phone, log in to the PWA as `Demo Rina`, open Peringatan and turn
   alerts on. Lock the phone.
3. Run the simulator against the deployed API:

   ```sh
   cd api && go run ./cmd/simulate -api "$API" -token "$TOKEN" -vendors DMBKS2 -tick 20s -for 15m
   ```

4. Record when the notification arrives, then tap it.

| Device | Notification shown (yes/no) | Arrived at (WIB) | Tap opened map with vendor selected (yes/no) | Notes |
| --- | --- | --- | --- | --- |
| | | | | |

## Test 3: vendor app battery use (one hour each)

Run on a low-end Android phone (for example 2 to 3 GB RAM), the kind vendors
actually carry. Use the release APK (see deploy.md), not a development build
connected to Metro.

### Setup for each run

1. Charge above 80 percent, then unplug. Close other apps. Screen brightness
   fixed (for example 50 percent). Same SIM and network for every run.
2. Configure the interval on the API for that run and restart the API:
   * Roaming 2 minutes: `ROAMING_INTERVAL_MIN_SEC=120`, `ROAMING_INTERVAL_MAX_SEC=120`
     (`ROAMING_STALE_HIDE_SEC` must stay greater than the maximum)
   * Roaming 5 minutes: `ROAMING_INTERVAL_MIN_SEC=300`, `ROAMING_INTERVAL_MAX_SEC=300`
   * Staying put: defaults, choose Mangkal for 1 jam
3. Optional but more precise, with the phone on USB debugging:

   ```sh
   adb shell dumpsys batterystats --reset
   adb shell dumpsys battery unplug
   ```

4. Start the session in the app, lock the screen, and carry the phone on a
   walk (Roaming) or leave it in one place (Staying put) for 60 minutes.
5. Record the battery percentage at start and end. With adb:

   ```sh
   adb shell dumpsys batterystats com.teamdada.kakilima.pedagang > run.txt
   adb shell dumpsys battery reset
   ```

### Results

| Phone | Mode | Interval | Start % | End % | Used % | Updates received by server | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| | Roaming | 2 min | | | | | |
| | Roaming | 5 min | | | | | |
| | Staying put | 1 jam | | | | | |

"Updates received by server": count `session_positions` rows during the run
(they are deleted when the session ends, so count before pressing Selesai):

```sql
SELECT count(*) FROM session_positions WHERE session_id = '<id>';
```

## Test 4: vendor app behaviour checklist

| Check | Expected | Result |
| --- | --- | --- |
| Roaming, screen off 30 minutes | Server keeps receiving updates; persistent notification visible | |
| Swipe app away from recents during Roaming | Notification stays and updates continue | |
| Force stop from Android settings during Roaming | Vendor hidden from map after `ROAMING_STALE_HIDE_SEC` (10 min), session expired after `ROAMING_STALE_EXPIRE_SEC` (30 min) | |
| Airplane mode 3 minutes during Roaming | Active screen shows "Belum terkirim"; queued updates sent when back online | |
| Deny location permission | Clear message and "Buka pengaturan" button | |
| Allow only "while using the app", choose Jalan keliling | Explanation screen, then option to open settings or choose Mangkal | |
| Revoke location permission in settings mid-session, return to app | Session paused, message with "Buka pengaturan" | |
| Mangkal 30 menit, wait | Vendor disappears from map at the shown time; app shows "Sesi berakhir otomatis" | |
| Press Selesai without signal | App stops sharing; message says the server will end it automatically | |
| Open the app while the server is asleep | "Menghubungkan ke server" screen, then normal start | |

## Test 5: resident PWA on phones

| Check | Expected | Result |
| --- | --- | --- |
| Open a `/p/<code>` link from WhatsApp | In-app browser banner with "Salin tautan" (and "Buka di Chrome" on Android) | |
| iPhone in Safari tab, Peringatan | Home Screen guide shown, no enable button | |
| iPhone from Home Screen, Peringatan | Enable button; permission prompt only after tapping it | |
| Deny notification permission | Message explains; map and list keep working | |
| Install prompt on Android Chrome | App installs and opens standalone | |
| First load while the server sleeps | "Menghubungkan ke server" banner, then vendors appear | |
