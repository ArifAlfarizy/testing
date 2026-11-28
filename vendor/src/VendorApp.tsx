import { useCallback, useEffect, useReducer, useRef, useState } from 'react'
import { ActivityIndicator, AppState, BackHandler, Linking, Share, StyleSheet, Text, View } from 'react-native'
import { initialSession, isOpen, remainingMs, sessionReducer, type Mode, type ServerSession } from './logic/session'
import { clockWIB, durationText, modeName, stayOptionLabel } from './logic/text'
import { ApiError, vendorApi, type PublicConfig, type VendorProfile } from './services/api'
import { getToken, setToken } from './services/storage'
import {
  beginTracking,
  currentCellPosition,
  endTracking,
  ensurePermission,
  flush,
  handlePosition,
  sendStatus,
  setSharing,
  startBackground,
  stopBackground,
  type PermissionResult,
  type SendStatus,
} from './services/tracker'
import { BigButton, Field, Message, Screen, TextLink } from './ui/kit'
import { colors, size } from './ui/theme'

const RESIDENT_APP_URL = (process.env.EXPO_PUBLIC_RESIDENT_APP_URL ?? 'http://localhost:5174').replace(/\/$/, '')
const api = vendorApi(getToken)

const FALLBACK: PublicConfig = { grid_cell_m: 250, roaming_interval_min_sec: 120, roaming_interval_max_sec: 300, staying_options_min: [30, 60, 120, 180] }

type Phase =
  | 'connecting'
  | 'welcome'
  | 'register'
  | 'login'
  | 'home'
  | 'choose'
  | 'stay'
  | 'background-explain'
  | 'permission'
  | 'active'
  | 'ended'
  | 'visibility'

type Note = { text: string; tone: 'info' | 'error' | 'ok' } | null

const statusText: Record<VendorProfile['status'], string> = {
  pending: 'Menunggu persetujuan tim. Sampai disetujui, belum ada warga yang bisa melihat Anda di peta.',
  approved: 'Akun disetujui.',
  rejected: 'Akun ditolak. Hubungi tim KAKILIMA bila menurut Anda ini keliru.',
}

const permissionText: Record<Exclude<PermissionResult, 'ok'>, string> = {
  'services-off': 'Lokasi ponsel sedang mati. Nyalakan Lokasi di pengaturan ponsel, lalu kembali ke sini.',
  denied: 'Izin lokasi belum diberikan. Buka pengaturan, pilih Izin, lalu Lokasi, dan izinkan untuk KAKILIMA.',
  'foreground-only':
    'Untuk jalan keliling, izin lokasi harus "Izinkan sepanjang waktu" agar area tetap terkirim saat layar mati. Buka pengaturan untuk mengubahnya, atau pilih Mangkal yang hanya butuh izin saat aplikasi dipakai.',
}

function errorText(e: unknown, fallback: string): string {
  return e instanceof ApiError ? e.message : fallback
}

interface Startup {
  phase: Phase
  config: PublicConfig
  vendor?: VendorProfile
  session?: ServerSession
  note?: Note
}

/** Wakes the server (free hosts sleep), then restores login and any open
 * session. Pure I/O: it reports retries through onAttempt and returns what
 * the screen should show. */
async function loadStartup(onAttempt: (n: number) => void): Promise<Startup> {
  for (let i = 0; ; i++) {
    try {
      await api.health()
      break
    } catch {
      onAttempt(i + 1)
      await new Promise((r) => setTimeout(r, Math.min(2000 * 2 ** i, 15_000)))
    }
  }
  const config = await api.config().catch(() => FALLBACK)
  if (!(await getToken())) return { phase: 'welcome', config }
  let vendor: VendorProfile
  try {
    vendor = await api.me()
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      await setToken(null)
      return { phase: 'welcome', config, note: { text: 'Sesi masuk sudah berakhir. Silakan masuk lagi.', tone: 'info' } }
    }
    return { phase: 'home', config, note: { text: errorText(e, 'Data akun belum bisa dimuat.'), tone: 'error' } }
  }
  try {
    const { session } = await api.current()
    await beginTracking({
      sessionId: session.id,
      mode: session.mode,
      sharing: session.state === 'active',
      minMs: config.roaming_interval_min_sec * 1000,
      maxMs: config.roaming_interval_max_sec * 1000,
      cellMeters: config.grid_cell_m,
    })
    if (session.state === 'active' && session.mode === 'roaming' && (await ensurePermission(true, false)) === 'ok') {
      await startBackground(config.roaming_interval_min_sec * 1000)
    }
    return { phase: 'active', config, vendor, session }
  } catch {
    await endTracking()
    return { phase: 'home', config, vendor }
  }
}

export default function VendorApp() {
  const [phase, setPhase] = useState<Phase>('connecting')
  const [attempt, setAttempt] = useState(0)
  const [config, setConfig] = useState<PublicConfig>(FALLBACK)
  const [vendor, setVendor] = useState<VendorProfile | null>(null)
  const [session, dispatch] = useReducer(sessionReducer, initialSession)
  const [stayFor, setStayFor] = useState<'start' | 'switch'>('start')
  const [afterBackground, setAfterBackground] = useState<'start' | 'resume' | 'switch'>('start')
  const [permission, setPermission] = useState<Exclude<PermissionResult, 'ok'>>('denied')
  const [note, setNote] = useState<Note>(null)
  const [busy, setBusy] = useState(false)
  const [nearby, setNearby] = useState<number | null>(null)
  const [send, setSend] = useState<SendStatus>({ pending: 0, lastSentAt: null, sessionOver: false })
  const [now, setNow] = useState(() => Date.now())

  const limits = { minMs: config.roaming_interval_min_sec * 1000, maxMs: config.roaming_interval_max_sec * 1000 }
  const openSession = isOpen(session) ? session : null
  const sessionRef = useRef(session)
  useEffect(() => {
    sessionRef.current = session
  }, [session])

  // ---- start-up: wake the server, restore login and any open session ----
  const applyStartup = useCallback((r: Startup) => {
    setAttempt(0)
    setConfig(r.config)
    if (r.vendor) setVendor(r.vendor)
    if (r.note) setNote(r.note)
    if (r.session) dispatch({ type: 'server', session: r.session })
    setPhase(r.phase)
  }, [])

  const connect = useCallback(() => {
    setPhase('connecting')
    void loadStartup(setAttempt).then(applyStartup)
  }, [applyStartup])

  useEffect(() => {
    let live = true
    void loadStartup((n) => live && setAttempt(n)).then((r) => live && applyStartup(r))
    return () => {
      live = false
    }
  }, [applyStartup])

  // ---- while a session is open: clock, send status, followers nearby ----
  useEffect(() => {
    if (phase !== 'active') return
    const tick = async () => {
      setNow(Date.now())
      const st = await sendStatus()
      setSend(st)
      const cur = sessionRef.current
      if (st.sessionOver || (isOpen(cur) && remainingMs(cur.expiresAt, Date.now()) === 0)) {
        dispatch({ type: 'expired' })
        await endTracking()
        setPhase('ended')
      } else if (st.pending > 0) {
        void flush()
      }
    }
    void tick()
    const id = setInterval(() => void tick(), 5000)
    return () => clearInterval(id)
  }, [phase])

  const sessionId = openSession?.id
  const sharing = session.status === 'active'
  useEffect(() => {
    if (phase !== 'active' || !sessionId) return
    let live = true
    const load = () =>
      api
        .followersNearby(sessionId)
        .then((r) => live && setNearby(r.nearby))
        .catch(() => undefined)
    void load()
    const id = setInterval(load, 60_000)
    return () => {
      live = false
      clearInterval(id)
    }
  }, [phase, sessionId, sharing])

  // ---- coming back to the app: re-sync, and stop cleanly if permission was taken away ----
  useEffect(() => {
    const sub = AppState.addEventListener('change', async (state) => {
      const cur = sessionRef.current
      if (state !== 'active' || !isOpen(cur)) return
      try {
        const { session: s } = await api.current()
        dispatch({ type: 'server', session: s })
      } catch (e) {
        if (e instanceof ApiError && e.code === 'no_open_session') {
          dispatch({ type: 'expired' })
          await endTracking()
          setPhase('ended')
          return
        }
      }
      // Only Roaming keeps using location; a staying session already sent its one position.
      if (cur.status !== 'active' || cur.mode !== 'roaming') {
        void flush()
        return
      }
      const p = await ensurePermission(true, false)
      if (p !== 'ok') {
        await stopBackground()
        await setSharing(false)
        dispatch({ type: 'pause', by: 'permission' })
        setPermission(p)
        setNote({ text: `Berbagi lokasi dijeda. ${permissionText[p]}`, tone: 'error' })
        await api.pause(cur.id).catch(() => undefined)
      } else {
        void flush()
      }
    })
    return () => sub.remove()
  }, [])

  // ---- Android back button: step back where it makes sense ----
  useEffect(() => {
    const back: Partial<Record<Phase, Phase>> = {
      register: 'welcome',
      login: 'welcome',
      choose: 'home',
      visibility: 'home',
      stay: stayFor === 'switch' ? 'active' : 'choose',
      'background-explain': openSession ? 'active' : 'choose',
      permission: openSession ? 'active' : 'choose',
    }
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      const to = back[phase]
      if (!to) return false
      setPhase(to)
      return true
    })
    return () => sub.remove()
  }, [phase, stayFor, openSession])

  async function sendNow() {
    try {
      await handlePosition(await currentCellPosition(), true)
    } catch {
      setNote({ text: 'Lokasi belum terbaca. Pastikan Lokasi ponsel menyala, lalu tunggu sebentar.', tone: 'error' })
    }
    setSend(await sendStatus())
  }

  async function needPermission(mode: Mode, next: 'start' | 'resume' | 'switch'): Promise<boolean> {
    const have = await ensurePermission(mode === 'roaming', false)
    if (have === 'ok') return true
    if (mode === 'roaming' && have === 'foreground-only') {
      // Explain before Android shows "Allow all the time".
      setAfterBackground(next)
      setPhase('background-explain')
      return false
    }
    const asked = await ensurePermission(mode === 'roaming', true)
    if (asked === 'ok') return true
    setPermission(asked)
    setAfterBackground(next)
    setPhase(asked === 'foreground-only' ? 'background-explain' : 'permission')
    return false
  }

  async function startSession(mode: Mode, stayMinutes?: number) {
    setBusy(true)
    setNote(null)
    try {
      let s: ServerSession
      try {
        s = (await api.start(mode, stayMinutes)).session
      } catch (e) {
        if (!(e instanceof ApiError && e.code === 'session_exists')) throw e
        s = (await api.current()).session
        setNote({ text: 'Melanjutkan sesi berjualan yang belum selesai.', tone: 'info' })
      }
      dispatch({ type: 'server', session: s })
      await beginTracking({ sessionId: s.id, mode: s.mode, sharing: s.state === 'active', ...limits, cellMeters: config.grid_cell_m })
      if (s.state === 'active') {
        await sendNow()
        if (s.mode === 'roaming') await startBackground(limits.minMs)
      }
      setNearby(null)
      setPhase('active')
    } catch (e) {
      setNote({ text: errorText(e, 'Sesi belum bisa dimulai. Coba lagi.'), tone: 'error' })
    } finally {
      setBusy(false)
    }
  }

  async function chooseRoaming() {
    if (await needPermission('roaming', 'start')) await startSession('roaming')
  }

  async function chooseStay(minutes: number) {
    if (stayFor === 'switch' && openSession) {
      if (!(await needPermission('staying', 'switch'))) return
      setBusy(true)
      try {
        const { session: s } = await api.changeMode(openSession.id, 'staying', minutes)
        await stopBackground()
        dispatch({ type: 'server', session: s })
        await setSharing(s.state === 'active', 'staying')
        if (s.state === 'active') await sendNow()
        setNote({ text: `Mangkal sampai sekitar ${clockWIB(s.expires_at)}.`, tone: 'ok' })
        setPhase('active')
      } catch (e) {
        setNote({ text: errorText(e, 'Mode belum bisa diganti. Coba lagi.'), tone: 'error' })
      } finally {
        setBusy(false)
      }
      return
    }
    if (await needPermission('staying', 'start')) await startSession('staying', minutes)
  }

  async function switchToRoaming() {
    if (!openSession || !(await needPermission('roaming', 'switch'))) return
    setBusy(true)
    try {
      const { session: s } = await api.changeMode(openSession.id, 'roaming')
      dispatch({ type: 'server', session: s })
      await setSharing(s.state === 'active', 'roaming')
      if (s.state === 'active') {
        await sendNow()
        await startBackground(limits.minMs)
      }
      setNote({ text: 'Sekarang jalan keliling.', tone: 'ok' })
      setPhase('active')
    } catch (e) {
      setNote({ text: errorText(e, 'Mode belum bisa diganti. Coba lagi.'), tone: 'error' })
    } finally {
      setBusy(false)
    }
  }

  async function pause() {
    if (!openSession) return
    setBusy(true)
    // Stop sending on the phone first, then tell the server.
    await stopBackground()
    await setSharing(false)
    dispatch({ type: 'pause', by: 'vendor' })
    try {
      dispatch({ type: 'server', session: (await api.pause(openSession.id)).session })
      setNote({ text: 'Dijeda. Anda tidak tampil di peta sampai menekan Lanjut.', tone: 'info' })
    } catch (e) {
      setNote({
        text: `${errorText(e, 'Server belum menerima jeda.')} Ponsel sudah berhenti mengirim; server menyembunyikan Anda otomatis bila tidak ada kabar.`,
        tone: 'error',
      })
    } finally {
      setBusy(false)
    }
  }

  async function resume() {
    if (!openSession || !(await needPermission(openSession.mode, 'resume'))) return
    setBusy(true)
    try {
      const { session: s } = await api.resume(openSession.id)
      dispatch({ type: 'resume' })
      dispatch({ type: 'server', session: s })
      await setSharing(true, s.mode)
      await sendNow()
      if (s.mode === 'roaming') await startBackground(limits.minMs)
      setNote(null)
      setPhase('active')
    } catch (e) {
      if (e instanceof ApiError && (e.code === 'session_expired' || e.code === 'session_ended')) {
        dispatch({ type: 'expired' })
        await endTracking()
        setPhase('ended')
        return
      }
      setNote({ text: errorText(e, 'Belum bisa melanjutkan. Coba lagi.'), tone: 'error' })
    } finally {
      setBusy(false)
    }
  }

  async function finish() {
    if (!openSession) return
    setBusy(true)
    await endTracking()
    try {
      await api.finish(openSession.id)
      setNote(null)
    } catch {
      setNote({
        text: 'Ponsel sudah berhenti berbagi, tetapi server belum menerima Selesai. Sesi akan berakhir otomatis di server.',
        tone: 'info',
      })
    }
    dispatch({ type: 'finish' })
    setNearby(null)
    setBusy(false)
    setPhase('ended')
  }

  async function logout() {
    await api.logout().catch(() => undefined)
    await setToken(null)
    setVendor(null)
    setPhase('welcome')
  }

  async function shareLink() {
    if (!vendor) return
    await Share.share({
      message: `Ikuti ${vendor.shop_name} di KAKILIMA supaya tahu saat saya lewat dekat rumah: ${RESIDENT_APP_URL}${vendor.share_path}`,
    }).catch(() => undefined)
  }

  // ---- screens ----
  if (phase === 'connecting') {
    return (
      <Screen title="Menghubungkan ke server" helpTopic="Aplikasi sedang menghubungi server KAKILIMA.">
        <ActivityIndicator size="large" color={colors.blue} accessibilityLabel="Menghubungkan" />
        <Text style={st.text}>
          {attempt < 2 ? 'Tunggu sebentar.' : 'Server sedang bangun dari mode hemat. Biasanya kurang dari satu menit. Aplikasi mencoba lagi otomatis.'}
        </Text>
      </Screen>
    )
  }

  if (phase === 'welcome') {
    return (
      <Screen
        title="Pelanggan tahu saat Anda lewat"
        intro="KAKILIMA memberi tahu pelanggan tetap saat Anda berjualan di dekat rumah mereka. Tanpa komisi, tanpa peringkat."
        footer={
          <>
            <BigButton label="Daftar" onPress={() => setPhase('register')} />
            <BigButton label="Masuk" variant="secondary" onPress={() => setPhase('login')} />
          </>
        }
      >
        {note ? <Message {...note} /> : null}
      </Screen>
    )
  }

  if (phase === 'register' || phase === 'login') {
    return <AccountForm mode={phase} onDone={(v) => { setVendor(v); setNote(null); setPhase('home') }} onSwitch={() => setPhase(phase === 'login' ? 'register' : 'login')} />
  }

  if (phase === 'home' && vendor) {
    return (
      <Screen
        title={vendor.shop_name}
        footer={<BigButton label="Mulai berjualan" onPress={() => { setNote(null); setPhase('choose') }} hint="Memilih jalan keliling atau mangkal" />}
        helpTopic="Tekan Mulai berjualan saat Anda siap. Pengikut akan melihat area perkiraan Anda di peta."
      >
        {note ? <Message {...note} /> : null}
        <Message text={statusText[vendor.status]} tone={vendor.status === 'approved' ? 'ok' : vendor.status === 'rejected' ? 'error' : 'info'} />
        <Text style={st.text}>
          Kode toko Anda: <Text style={st.strong}>{vendor.code}</Text>. Bagikan tautan ke pelanggan agar mereka bisa mengikuti Anda.
        </Text>
        <TextLink label="Bagikan tautan" onPress={() => void shareLink()} />
        <TextLink label="Siapa yang bisa melihat saya" onPress={() => setPhase('visibility')} />
        <TextLink label="Keluar" onPress={() => void logout()} />
      </Screen>
    )
  }

  if (phase === 'visibility' && vendor) {
    return (
      <VisibilityScreen
        vendor={vendor}
        onChange={async (v) => {
          try {
            setVendor(await api.setVisibility(v))
            setNote({ text: v === 'everyone' ? 'Sekarang semua orang di sekitar bisa melihat Anda.' : 'Sekarang hanya pengikut yang bisa melihat Anda.', tone: 'ok' })
          } catch (e) {
            setNote({ text: errorText(e, 'Pengaturan belum tersimpan. Coba lagi.'), tone: 'error' })
          }
        }}
        note={note}
        onBack={() => { setNote(null); setPhase('home') }}
      />
    )
  }

  if (phase === 'choose') {
    return (
      <Screen
        title="Bagaimana Anda berjualan sekarang?"
        footer={<BigButton label="Batal" variant="quiet" onPress={() => setPhase('home')} />}
        helpTopic="Jalan keliling mengirim area Anda berkala selama berjalan. Mangkal mengirim satu area saja lalu berhenti sendiri, lebih hemat baterai."
      >
        {note ? <Message {...note} /> : null}
        <BigButton label="Jalan keliling" sublabel={`Area diperbarui tiap ${config.roaming_interval_min_sec / 60} sampai ${config.roaming_interval_max_sec / 60} menit`} disabled={busy} onPress={() => void chooseRoaming()} />
        <BigButton label="Mangkal" sublabel="Satu lokasi, berhenti sendiri. Hemat baterai." variant="secondary" disabled={busy} onPress={() => { setStayFor('start'); setPhase('stay') }} />
      </Screen>
    )
  }

  if (phase === 'stay') {
    return (
      <Screen
        title="Berapa lama Anda mangkal?"
        intro="Setelah waktu ini, Anda hilang dari peta dengan sendirinya."
        footer={<BigButton label="Batal" variant="quiet" onPress={() => setPhase(stayFor === 'switch' ? 'active' : 'choose')} />}
      >
        {note ? <Message {...note} /> : null}
        {config.staying_options_min.map((m) => (
          <BigButton key={m} label={stayOptionLabel(m)} variant="secondary" disabled={busy} onPress={() => void chooseStay(m)} />
        ))}
      </Screen>
    )
  }

  if (phase === 'background-explain') {
    const proceed = async () => {
      const p = await ensurePermission(true, true)
      if (p !== 'ok') {
        setPermission(p)
        setPhase('permission')
        return
      }
      if (afterBackground === 'start') await startSession('roaming')
      else if (afterBackground === 'switch') await switchToRoaming()
      else await resume()
    }
    return (
      <Screen
        title="Izinkan lokasi sepanjang waktu"
        intro='Agar area Anda tetap terkirim saat layar mati atau aplikasi ditutup, pilih "Izinkan sepanjang waktu" di layar berikutnya.'
        footer={
          <>
            <BigButton label="Izinkan lokasi" onPress={() => void proceed()} disabled={busy} />
            <BigButton label="Mangkal saja" variant="secondary" onPress={() => { setStayFor(openSession ? 'switch' : 'start'); setPhase('stay') }} />
          </>
        }
      >
        <Text style={st.text}>Yang dikirim hanya area sekitar {config.grid_cell_m} meter, bukan titik persis. Selama berbagi, ada notifikasi tetap di ponsel. Tekan Jeda atau Selesai kapan saja.</Text>
      </Screen>
    )
  }

  if (phase === 'permission') {
    return (
      <Screen
        title="Izin lokasi dibutuhkan"
        footer={
          <>
            <BigButton label="Buka pengaturan" onPress={() => void Linking.openSettings()} />
            <BigButton label="Kembali" variant="quiet" onPress={() => setPhase(openSession ? 'active' : 'choose')} />
          </>
        }
      >
        <Message text={permissionText[permission]} tone="error" />
      </Screen>
    )
  }

  if (phase === 'ended') {
    return (
      <Screen
        title={session.status === 'ended' && session.reason === 'expired' ? 'Sesi berakhir otomatis' : 'Sesi selesai'}
        intro={session.status === 'ended' && session.reason === 'expired' ? 'Waktu berjualan habis atau aplikasi lama tidak mengirim kabar. Anda sudah tidak tampil di peta.' : 'Anda sudah tidak tampil di peta. Catatan perjalanan rinci sudah dihapus.'}
        footer={<BigButton label="Kembali ke awal" onPress={() => { dispatch({ type: 'reset' }); setNote(null); setPhase(vendor ? 'home' : 'welcome') }} />}
      >
        {note ? <Message {...note} /> : null}
      </Screen>
    )
  }

  // ---- active session ----
  if (openSession) {
    const paused = openSession.status === 'paused'
    const left = remainingMs(openSession.expiresAt, now)
    const sendLine = paused
      ? 'Tidak mengirim lokasi selama dijeda.'
      : send.pending > 0
        ? `Belum terkirim (${send.pending} menunggu). Dikirim ulang otomatis saat ada sinyal.`
        : send.lastSentAt
          ? `Terkirim pukul ${clockWIB(new Date(send.lastSentAt).toISOString())}.`
          : 'Mengambil lokasi pertama.'
    return (
      <Screen
        helpTopic="Layar ini menunjukkan apa yang sedang dibagikan. Jeda menyembunyikan Anda dari peta sementara. Selesai mengakhiri sesi."
        footer={
          <>
            {paused ? (
              <BigButton label="Lanjut" onPress={() => void resume()} disabled={busy} hint="Mulai berbagi area lagi" />
            ) : (
              <BigButton label="Jeda" variant="secondary" onPress={() => void pause()} disabled={busy} hint="Berhenti tampil di peta sementara" />
            )}
            <BigButton label="Selesai" variant="stop" onPress={() => void finish()} disabled={busy} hint="Mengakhiri sesi berjualan" />
          </>
        }
      >
        <View style={[st.band, paused ? st.bandPaused : st.bandOn]} accessibilityLiveRegion="polite">
          <Text style={[st.bandText, paused ? st.ink : st.white]}>{paused ? 'Dijeda' : 'Aktif berbagi'}</Text>
          <Text style={[st.bandSub, paused ? st.ink : st.white]}>
            {openSession.mode === 'staying' ? `Mangkal sampai sekitar ${clockWIB(openSession.expiresAt)}` : modeName('roaming')}
          </Text>
        </View>
        {note ? <Message {...note} /> : null}
        {openSession.mode === 'staying' ? <Text style={st.text}>Sisa waktu: {durationText(left)}</Text> : null}
        <View style={st.count} accessible accessibilityLabel={`${nearby ?? 0} pengikut di sekitar Anda`}>
          <Text style={st.countNumber}>{nearby ?? '-'}</Text>
          <Text style={st.text}>pengikut di sekitar Anda</Text>
        </View>
        <Text style={st.text}>{sendLine}</Text>
        {vendor && vendor.status !== 'approved' ? <Message text={statusText[vendor.status]} tone="info" /> : null}
        {vendor ? (
          <Text style={st.muted}>
            Terlihat oleh: {vendor.visibility === 'everyone' ? 'semua orang di sekitar' : 'pengikut saja'}. Area perkiraan sekitar {config.grid_cell_m} m.
          </Text>
        ) : null}
        {openSession.pausedBy === 'permission' ? <TextLink label="Buka pengaturan" onPress={() => void Linking.openSettings()} /> : null}
        <TextLink
          label={openSession.mode === 'roaming' ? 'Ganti ke mangkal' : 'Ganti ke jalan keliling'}
          onPress={() => {
            setNote(null)
            if (openSession.mode === 'roaming') {
              setStayFor('switch')
              setPhase('stay')
            } else void switchToRoaming()
          }}
        />
      </Screen>
    )
  }

  // Account data could not be loaded (for example the connection dropped).
  return (
    <Screen
      title="Data belum termuat"
      footer={
        <BigButton
          label="Coba lagi"
          onPress={connect}
        />
      }
    >
      {note ? <Message {...note} /> : <Text style={st.text}>Periksa sinyal, lalu coba lagi.</Text>}
    </Screen>
  )
}

function AccountForm({ mode, onDone, onSwitch }: { mode: 'register' | 'login'; onDone: (v: VendorProfile) => void; onSwitch: () => void }) {
  const [shop, setShop] = useState('')
  const [goods, setGoods] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit() {
    setBusy(true)
    setError(null)
    try {
      const res = mode === 'register' ? await api.register(shop, goods, password) : await api.login(shop, password)
      await setToken(res.token)
      onDone(res.vendor)
    } catch (e) {
      setError(errorText(e, 'Terjadi masalah. Coba lagi.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Screen
      title={mode === 'register' ? 'Daftar' : 'Masuk'}
      intro={mode === 'register' ? 'Cukup nama toko, barang dagangan, dan kata sandi. Akun baru diperiksa tim dulu.' : undefined}
      footer={<BigButton label={mode === 'register' ? 'Daftar' : 'Masuk'} onPress={() => void submit()} disabled={busy} />}
    >
      <Field label="Nama toko" value={shop} onChangeText={setShop} autoCapitalize="words" maxLength={60} placeholder="Contoh: Bakso Pak Ujang" />
      {mode === 'register' ? (
        <Field label="Barang dagangan" value={goods} onChangeText={setGoods} maxLength={120} placeholder="Contoh: Bakso dan mi ayam" />
      ) : null}
      <Field
        label="Kata sandi"
        value={password}
        onChangeText={setPassword}
        secureTextEntry
        autoCapitalize="none"
        hint={mode === 'register' ? 'Minimal 6 karakter. Hindari 123456 atau nama toko.' : 'Lupa kata sandi? Hubungi tim KAKILIMA.'}
      />
      {error ? <Message text={error} tone="error" /> : null}
      <TextLink label={mode === 'register' ? 'Sudah punya akun? Masuk' : 'Belum punya akun? Daftar'} onPress={onSwitch} />
    </Screen>
  )
}

function VisibilityScreen(props: { vendor: VendorProfile; note: Note; onChange: (v: 'followers' | 'everyone') => void; onBack: () => void }) {
  const locked = props.vendor.status !== 'approved'
  const current = props.vendor.visibility
  return (
    <Screen
      title="Siapa yang bisa melihat Anda"
      intro="Yang terlihat hanya area perkiraan, dan hanya saat Anda sedang berjualan."
      footer={<BigButton label="Kembali" variant="quiet" onPress={props.onBack} />}
    >
      {props.note ? <Message {...props.note} /> : null}
      <BigButton
        label={current === 'followers' ? 'Hanya pengikut (dipilih)' : 'Hanya pengikut'}
        variant={current === 'followers' ? 'primary' : 'secondary'}
        onPress={() => props.onChange('followers')}
      />
      <BigButton
        label={current === 'everyone' ? 'Semua orang di sekitar (dipilih)' : 'Semua orang di sekitar'}
        sublabel={locked ? 'Terkunci. Menunggu persetujuan tim.' : 'Warga tanpa akun juga bisa melihat Anda.'}
        variant={current === 'everyone' ? 'primary' : 'secondary'}
        disabled={locked}
        onPress={() => props.onChange('everyone')}
      />
    </Screen>
  )
}

const st = StyleSheet.create({
  text: { fontSize: size.body, color: colors.ink, lineHeight: 26 },
  muted: { fontSize: size.small, color: colors.muted, lineHeight: 22 },
  strong: { fontWeight: '800' },
  band: { padding: 18, borderRadius: 8, gap: 4 },
  bandOn: { backgroundColor: colors.green },
  bandPaused: { backgroundColor: colors.yellow },
  bandText: { fontSize: 28, fontWeight: '900' },
  bandSub: { fontSize: size.body, fontWeight: '700' },
  white: { color: colors.white },
  ink: { color: colors.ink },
  count: { flexDirection: 'row', alignItems: 'baseline', gap: 10, paddingVertical: 4 },
  countNumber: { fontSize: 44, fontWeight: '900', color: colors.blue },
})
