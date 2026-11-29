import { useCallback, useEffect, useMemo, useState } from 'react'
import { ApiError, createApi, type Api } from './api/client'
import type { FollowedVendor, HomeArea, PublicConfig, ResidentAuth } from './api/types'
import { AlertsPanel } from './components/AlertsPanel'
import { AuthForm } from './components/AuthForm'
import { ConnectionBanner, InAppBrowserBanner } from './components/Banners'
import { CodeEntry } from './components/CodeEntry'
import { CartIllustration, Icon, LogoMark, type IconName } from './components/Icons'
import { FollowingPanel } from './components/FollowingPanel'
import { HomeAreaPanel } from './components/HomeAreaPanel'
import MapView from './components/MapView'
import { ProfilePanel } from './components/ProfilePanel'
import { VendorDetail, VendorList, VendorSkeleton } from './components/VendorList'
import { useMapVendors } from './hooks/useMapVendors'
import { inAppBrowser, isAndroid, pushSupport, readEnv, type Env } from './lib/platform'
import { parseRoute } from './lib/route'
import { clearResident, loadResident, saveResident, tokenStore, type StoredResident } from './lib/session'

type Tab = 'map' | 'following' | 'alerts' | 'account'
type Flow =
  | { kind: 'auth'; reason?: string; followAfter?: { code: string; name: string } }
  | { kind: 'home' }
  | { kind: 'profile'; code: string }
  | null

const FALLBACK_CONFIG: PublicConfig = {
  grid_cell_m: 250,
  home_radius_options_m: [300, 500, 800],
  home_radius_default_m: 500,
  notify_daily_limit: 5,
  vapid_public_key: '',
  timezone: 'Asia/Jakarta',
}

const TABS: { id: Tab; label: string }[] = [
  { id: 'map', label: 'Peta' },
  { id: 'following', label: 'Diikuti' },
  { id: 'alerts', label: 'Peringatan' },
  { id: 'account', label: 'Akun' },
]

const TAB_ICONS: Record<Tab, IconName> = {
  map: 'map',
  following: 'heart',
  alerts: 'bell',
  account: 'user',
}

function bboxCenter(bbox: string | null): { lat: number; lng: number } | null {
  if (!bbox) return null
  const [w, s, e, n] = bbox.split(',').map(Number)
  return { lat: (s + n) / 2, lng: (w + e) / 2 }
}

export interface AppProps {
  api?: Api
  env?: Env
}

export default function App(props: AppProps) {
  const env = useMemo(() => props.env ?? readEnv(), [props.env])
  const [resident, setResident] = useState<StoredResident | null>(() => {
    const r = loadResident()
    tokenStore.set(r?.token ?? null)
    return r
  })
  const api = useMemo(() => props.api ?? createApi(tokenStore.get), [props.api])

  const initialRoute = useMemo(() => parseRoute(window.location.pathname, window.location.search), [])
  const [config, setConfig] = useState<PublicConfig>(FALLBACK_CONFIG)
  const [configLoaded, setConfigLoaded] = useState(false)
  const [bbox, setBbox] = useState<string | null>(null)
  const [tab, setTab] = useState<Tab>('map')
  const [flow, setFlow] = useState<Flow>(initialRoute.profile ? { kind: 'profile', code: initialRoute.profile } : null)
  const [selected, setSelected] = useState<string | null>(initialRoute.vendor)
  const [focus, setFocus] = useState<{ lat: number; lng: number; zoom?: number; key: number } | null>(null)
  const [follows, setFollows] = useState<FollowedVendor[]>([])
  const [home, setHome] = useState<HomeArea | null>(null)
  const [picked, setPicked] = useState<{ lat: number; lng: number } | null>(null)
  const [pickRadius, setPickRadius] = useState(FALLBACK_CONFIG.home_radius_default_m)
  const [busy, setBusy] = useState<string | null>(null)
  const [expanded, setExpanded] = useState(false)
  const [message, setMessage] = useState<{ text: string; action?: { label: string; run: () => void } } | null>(null)
  // Vendor to centre on once it appears on the map (from a link or notification).
  const [centerOn, setCenterOn] = useState<{ code: string; key: number } | null>(
    initialRoute.vendor ? { code: initialRoute.vendor, key: 0 } : null,
  )

  const feed = useMapVendors(api, bbox, resident?.token ?? '')
  const support = useMemo(() => pushSupport(env), [env])
  const inApp = useMemo(() => inAppBrowser(env), [env])

  // Public config, retried until the server answers (it may be waking up).
  useEffect(() => {
    let live = true
    let timer: ReturnType<typeof setTimeout>
    const load = (attempt: number) =>
      api
        .config()
        .then((c) => {
          if (!live) return
          setConfig({ ...FALLBACK_CONFIG, ...c })
          setPickRadius(c.home_radius_default_m)
          setConfigLoaded(true)
        })
        .catch(() => {
          if (live) timer = setTimeout(() => load(attempt + 1), Math.min(2000 * 2 ** attempt, 15_000))
        })
    void load(0)
    return () => {
      live = false
      clearTimeout(timer)
    }
  }, [api])

  const signOutLocally = useCallback((text?: string) => {
    clearResident()
    tokenStore.set(null)
    setResident(null)
    setFollows([])
    setHome(null)
    if (text) setMessage({ text })
  }, [])

  const onApiError = useCallback(
    (e: unknown, fallback: string) => {
      if (e instanceof ApiError && e.status === 401) {
        signOutLocally('Sesi masuk Anda sudah berakhir. Silakan masuk lagi.')
        return
      }
      setMessage({ text: e instanceof ApiError ? e.message : fallback })
    },
    [signOutLocally],
  )

  // Load the resident's follows and home area after signing in.
  useEffect(() => {
    if (!resident) return
    let live = true
    Promise.all([api.follows(), api.homeArea()])
      .then(([f, h]) => {
        if (!live) return
        setFollows(f.follows)
        setHome(h.home_area)
      })
      .catch((e: unknown) => live && onApiError(e, 'Data akun belum bisa dimuat.'))
    return () => {
      live = false
    }
  }, [api, onApiError, resident])

  // Notification clicks arrive from the service worker as messages.
  useEffect(() => {
    const sw = navigator.serviceWorker
    if (!sw) return
    const onMessage = (e: MessageEvent) => {
      const data = e.data as { type?: string; code?: string } | null
      if (data?.type === 'open-vendor' && data.code) {
        setFlow(null)
        setTab('map')
        setSelected(data.code)
        setCenterOn({ code: data.code, key: Date.now() })
        feed.refresh()
      }
    }
    sw.addEventListener('message', onMessage)
    return () => sw.removeEventListener('message', onMessage)
  }, [feed])

  async function follow(code: string, name: string) {
    if (!tokenStore.get()) {
      setFlow({ kind: 'auth', reason: `Buat akun untuk mengikuti ${name}.`, followAfter: { code, name } })
      return
    }
    setBusy(code)
    try {
      await api.follow(code)
      const [f, h] = await Promise.all([api.follows(), api.homeArea()])
      setFollows(f.follows)
      setHome(h.home_area)
      feed.refresh()
      if (!h.home_area) {
        setFlow({ kind: 'home' })
        setPicked(null)
        setMessage({ text: `Anda mengikuti ${name}. Sekarang simpan area rumah Anda.` })
      } else {
        setFlow(null)
        setMessage({ text: `Anda mengikuti ${name}.` })
      }
    } catch (e) {
      onApiError(e, 'Belum bisa mengikuti pedagang ini. Coba lagi.')
    } finally {
      setBusy(null)
    }
  }

  async function unfollow(code: string) {
    setBusy(code)
    try {
      await api.unfollow(code)
      setFollows((list) => list.filter((f) => f.code !== code))
      feed.refresh()
      setMessage({ text: 'Anda berhenti mengikuti pedagang ini.' })
    } catch (e) {
      onApiError(e, 'Belum bisa berhenti mengikuti. Coba lagi.')
    } finally {
      setBusy(null)
    }
  }

  async function mute(code: string, muted: boolean) {
    setBusy(code)
    try {
      await api.mute(code, muted)
      setFollows((list) => list.map((f) => (f.code === code ? { ...f, muted } : f)))
      setMessage({ text: muted ? 'Notifikasi dari pedagang ini dibisukan.' : 'Notifikasi dari pedagang ini aktif lagi.' })
    } catch (e) {
      onApiError(e, 'Pengaturan belum tersimpan. Coba lagi.')
    } finally {
      setBusy(null)
    }
  }

  function onAuthDone(auth: ResidentAuth) {
    const stored = { token: auth.token, nickname: auth.resident.nickname, expiresAt: auth.expires_at }
    saveResident(stored)
    tokenStore.set(auth.token)
    setResident(stored)
    const after = flow?.kind === 'auth' ? flow.followAfter : undefined
    setFlow(null)
    setMessage({ text: `Halo, ${auth.resident.nickname}.` })
    if (after) void follow(after.code, after.name)
  }

  async function logout() {
    try {
      await api.logout()
    } catch {
      // The token is dropped locally either way.
    }
    signOutLocally('Anda sudah keluar.')
  }

  function openProfile(code: string) {
    window.history.pushState(null, '', `/p/${code}`)
    setFlow({ kind: 'profile', code })
  }

  function closeProfile() {
    window.history.replaceState(null, '', '/')
    setFlow(null)
    setTab('map')
  }

  function startHome() {
    setFlow({ kind: 'home' })
    setPicked(home ? home.cell : null)
    setPickRadius(home?.radius_m ?? config.home_radius_default_m)
  }

  function selectVendor(code: string) {
    setSelected(code)
    setTab('map')
    const v = feed.vendors.find((x) => x.code === code)
    if (v) setFocus({ lat: v.cell.lat, lng: v.cell.lng, key: Date.now() })
  }

  function locateMe() {
    if (!('geolocation' in navigator)) {
      setMessage({ text: 'Peramban ini tidak bisa membaca lokasi. Geser peta secara manual.' })
      return
    }
    // Used only to centre the map on this device. Never sent to the server.
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setFocus({ lat: pos.coords.latitude, lng: pos.coords.longitude, zoom: 16, key: Date.now() })
        setMessage({ text: 'Peta dipusatkan ke lokasi Anda. Lokasi ini tidak dikirim ke server.' })
      },
      () => setMessage({ text: 'Lokasi tidak bisa dipakai. Geser peta secara manual.' }),
      { enableHighAccuracy: false, timeout: 10_000, maximumAge: 300_000 },
    )
  }

  const selectedVendor = feed.vendors.find((v) => v.code === selected) ?? null
  const picking = flow?.kind === 'home'
  const followingCodes = new Set(follows.map((f) => f.code))

  let panel
  if (flow?.kind === 'auth') {
    panel = <AuthForm api={api} reason={flow.reason} onDone={onAuthDone} onCancel={() => setFlow(null)} />
  } else if (flow?.kind === 'home') {
    panel = (
      <HomeAreaPanel
        api={api}
        cellMeters={config.grid_cell_m}
        radiusOptions={config.home_radius_options_m}
        radius={pickRadius}
        onRadius={setPickRadius}
        picked={picked}
        onUseCenter={() => setPicked(bboxCenter(bbox))}
        onSaved={(h) => {
          setHome(h)
          setFlow(null)
          setMessage({ text: 'Area rumah tersimpan.', action: { label: 'Nyalakan peringatan', run: () => setTab('alerts') } })
        }}
        onCancel={() => setFlow(null)}
      />
    )
  } else if (flow?.kind === 'profile') {
    panel = (
      <ProfilePanel
        key={flow.code}
        api={api}
        code={flow.code}
        following={followingCodes.has(flow.code)}
        busy={busy === flow.code}
        onFollow={(p) => void follow(p.code, p.shop_name)}
        onClose={closeProfile}
      />
    )
  } else if (tab === 'following') {
    panel = (
      <FollowingPanel
        loggedIn={!!resident}
        follows={follows}
        busy={busy}
        onMute={(c, m) => void mute(c, m)}
        onUnfollow={(c) => void unfollow(c)}
        onShow={selectVendor}
        onOpenCode={openProfile}
        onNeedAccount={() => setFlow({ kind: 'auth' })}
      />
    )
  } else if (tab === 'alerts') {
    panel = (
      <AlertsPanel
        api={api}
        loggedIn={!!resident}
        hasHome={!!home}
        support={support}
        vapidKey={configLoaded && config.vapid_public_key ? config.vapid_public_key : null}
        dailyLimit={config.notify_daily_limit}
        onNeedAccount={() => setFlow({ kind: 'auth' })}
        onNeedHome={startHome}
      />
    )
  } else if (tab === 'account') {
    panel = resident ? (
      <section className="panel" aria-labelledby="account-title">
        <h2 id="account-title" className="sr-only">
          Akun
        </h2>
        <div className="card profile-card">
          <span className="avatar avatar--lg avatar--round" aria-hidden="true">
            {resident.nickname.slice(0, 1).toUpperCase()}
          </span>
          <p>
            Anda masuk sebagai <strong>{resident.nickname}</strong>.
          </p>
        </div>
        <div className="card setting-row">
          <span className="status-card__icon">
            <Icon name="home" size={22} />
          </span>
          <p>{home ? `Area rumah tersimpan dengan radius ${home.radius_m} m.` : 'Area rumah belum disimpan.'}</p>
        </div>
        <div className="actions">
          <button type="button" className="button button--secondary" onClick={startHome}>
            {home ? 'Ubah area rumah' : 'Simpan area rumah'}
          </button>
          <button type="button" className="button button--quiet" onClick={() => void logout()}>
            <Icon name="logout" size={18} />
            Keluar
          </button>
        </div>
        <details className="privacy">
          <summary>
            <Icon name="shield" size={20} />
            Privasi dan data
          </summary>
          <ul className="plain">
            <li>Nama panggilan dan kata sandi Anda (tersandi).</li>
            <li>Pedagang yang Anda ikuti dan pilihan bisukan.</li>
            <li>Area rumah sebagai kotak sekitar {config.grid_cell_m} m, bukan titik persis.</li>
            <li>Jam tenang dan alamat notifikasi peramban Anda.</li>
          </ul>
          <p className="muted">Lokasi ponsel tidak pernah dikirim. Lupa kata sandi? Hubungi tim KAKILIMA.</p>
        </details>
      </section>
    ) : (
      <AuthForm api={api} onDone={onAuthDone} />
    )
  } else {
    panel = (
      <>
        {selectedVendor && (
          <VendorDetail
            vendor={selectedVendor}
            busy={busy === selectedVendor.code}
            onFollow={() => void follow(selectedVendor.code, selectedVendor.shop_name)}
            onUnfollow={() => void unfollow(selectedVendor.code)}
            onClose={() => setSelected(null)}
          />
        )}
        {selected && !selectedVendor && feed.status.kind === 'ok' && (
          <p className="note">Pedagang yang Anda pilih sedang tidak terlihat di area peta ini.</p>
        )}
        <section className="panel" aria-labelledby="list-title">
          <div className="section-head">
            <h2 id="list-title">Sedang berjualan di sekitar</h2>
            {feed.vendors.length > 0 && (
              <span className="count" aria-label={`${feed.vendors.length} pedagang`}>
                {feed.vendors.length}
              </span>
            )}
          </div>
          {feed.status.kind === 'error' && (
            <p className="note" role="status">
              {feed.status.message}
            </p>
          )}
          {feed.vendors.length > 0 ? (
            <VendorList vendors={feed.vendors} selected={selected} onSelect={selectVendor} />
          ) : feed.status.kind === 'ok' ? (
            <div className="empty">
              <CartIllustration />
              <p>Belum ada pedagang yang berjualan di area peta ini.</p>
              <p className="muted">Geser peta, atau masukkan kode pedagang.</p>
              <CodeEntry onOpen={openProfile} />
            </div>
          ) : (
            feed.status.kind !== 'error' && <VendorSkeleton />
          )}
        </section>
      </>
    )
  }

  return (
    <div className="app">
      <a className="skip" href="#panel">
        Langsung ke daftar pedagang
      </a>
      <header className="top">
        <a className="brand" href="/" aria-label="KAKILIMA, ke peta">
          <LogoMark size={30} />
          KAKILIMA
        </a>
        <span className="top__area">
          <span className="dot" aria-hidden="true" />
          Pondok Labu
        </span>
      </header>
      {inApp && <InAppBrowserBanner app={inApp} url={window.location.href} android={isAndroid(env)} />}
      <nav className="tabs" aria-label="Menu utama">
        {TABS.map((t) => (
          <button
            key={t.id}
            type="button"
            className="tab"
            aria-current={tab === t.id && !flow ? 'page' : undefined}
            onClick={() => {
              setTab(t.id)
              if (flow?.kind === 'profile') window.history.replaceState(null, '', '/')
              setFlow(null)
            }}
          >
            <Icon name={TAB_ICONS[t.id]} size={24} />
            {t.label}
          </button>
        ))}
      </nav>
      <ConnectionBanner status={feed.status} onRetry={feed.refresh} />
      <main className={`layout${expanded ? ' layout--expanded' : ''}`}>
        <div className={`map-wrap${picking ? ' map-wrap--picking' : ''}`}>
          <MapView
            vendors={feed.vendors}
            selected={selected}
            onSelect={selectVendor}
            onBounds={setBbox}
            cellMeters={config.grid_cell_m}
            home={home ? { lat: home.cell.lat, lng: home.cell.lng, radius: home.radius_m } : null}
            picking={picking}
            picked={picked}
            pickRadius={pickRadius}
            onPick={(lat, lng) => setPicked({ lat, lng })}
            focus={focus}
            centerOn={centerOn}
          />
          {picking ? (
            <p className="map-hint">
              <Icon name="pin" size={18} />
              Ketuk peta di sekitar rumah Anda.
            </p>
          ) : (
            <button type="button" className="map-button" onClick={locateMe}>
              <Icon name="locate" size={18} />
              Lokasi saya
            </button>
          )}
        </div>
        <div className="side" id="panel" tabIndex={-1}>
          <button
            type="button"
            className="grabber"
            aria-label={expanded ? 'Perkecil daftar' : 'Perluas daftar'}
            aria-expanded={expanded}
            onClick={() => setExpanded((v) => !v)}
          />
          {message && (
            <div className="message" role="status">
              <span>{message.text}</span>
              {message.action && (
                <button
                  type="button"
                  className="link-button"
                  onClick={() => {
                    message.action?.run()
                    setMessage(null)
                  }}
                >
                  {message.action.label}
                </button>
              )}
              <button type="button" className="link-button" aria-label="Tutup pesan" onClick={() => setMessage(null)}>
                Tutup
              </button>
            </div>
          )}
          {panel}
        </div>
      </main>
    </div>
  )
}
