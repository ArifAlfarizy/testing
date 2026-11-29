import { useEffect, useId, useState, type FormEvent } from 'react'
import { ApiError, type Api } from '../api/client'
import type { QuietHours } from '../api/types'
import type { PushSupport } from '../lib/platform'
import { disablePush, enablePush, pushIsOn } from '../lib/push'
import { Icon } from './Icons'

interface Props {
  api: Api
  loggedIn: boolean
  hasHome: boolean
  support: PushSupport
  vapidKey: string | null
  dailyLimit: number
  onNeedAccount: () => void
  onNeedHome: () => void
}

function permission(): NotificationPermission | 'unsupported' {
  return typeof Notification === 'undefined' ? 'unsupported' : Notification.permission
}

export function IOSGuide({ tooOld }: { tooOld: boolean }) {
  return (
    <div className="guide" role="note" aria-label="Panduan iPhone">
      <h3>Di iPhone, tambahkan ke Layar Utama dulu</h3>
      <p>Perlu iOS 16.4 atau lebih baru.</p>
      {tooOld && <p className="error">iOS di ponsel ini lebih lama dari 16.4. Perbarui iOS untuk menerima notifikasi.</p>}
      <ol>
        <li>Buka halaman ini di Safari.</li>
        <li>Ketuk tombol Bagikan (kotak dengan panah ke atas).</li>
        <li>Pilih Tambah ke Layar Utama, lalu Tambah.</li>
        <li>Buka KAKILIMA dari ikon baru di Layar Utama, lalu kembali ke halaman Peringatan.</li>
      </ol>
    </div>
  )
}

export function AlertsPanel(props: Props) {
  const { api, loggedIn, hasHome, support, vapidKey, dailyLimit } = props
  const [on, setOn] = useState<boolean | null>(null)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<string | null>(null)
  const [quiet, setQuiet] = useState<QuietHours | null>(null)
  const [start, setStart] = useState('21:00')
  const [end, setEnd] = useState('06:00')
  const id = useId()

  useEffect(() => {
    if (support.kind !== 'supported') return
    let live = true
    void pushIsOn().then((v) => live && setOn(v))
    return () => {
      live = false
    }
  }, [support.kind])

  useEffect(() => {
    if (!loggedIn) return
    let live = true
    api
      .quietHours()
      .then((r) => {
        if (!live) return
        setQuiet(r.quiet_hours)
        if (r.quiet_hours) {
          setStart(r.quiet_hours.start)
          setEnd(r.quiet_hours.end)
        }
      })
      .catch(() => {})
    return () => {
      live = false
    }
  }, [api, loggedIn])

  async function turnOn() {
    if (!vapidKey) return
    setBusy(true)
    setMessage(null)
    const result = await enablePush(api, vapidKey)
    setBusy(false)
    if (result === 'enabled') {
      setOn(true)
      setMessage('Peringatan menyala di perangkat ini.')
    } else if (result === 'denied') {
      setMessage('Izin notifikasi tidak diberikan. Peta tetap bisa dipakai. Anda bisa mengizinkannya nanti dari pengaturan situs di peramban.')
    } else if (result === 'unsupported') {
      setMessage('Peramban ini tidak mendukung notifikasi.')
    } else {
      setMessage('Peringatan belum bisa dinyalakan. Periksa koneksi, lalu coba lagi.')
    }
  }

  async function turnOff() {
    setBusy(true)
    setMessage(null)
    try {
      await disablePush(api)
      setOn(false)
      setMessage('Peringatan dimatikan di perangkat ini.')
    } catch (err) {
      setMessage(err instanceof ApiError ? err.message : 'Peringatan belum bisa dimatikan. Coba lagi.')
    } finally {
      setBusy(false)
    }
  }

  async function saveQuiet(e: FormEvent) {
    e.preventDefault()
    setMessage(null)
    try {
      const r = await api.saveQuietHours(start, end)
      setQuiet(r.quiet_hours)
      setMessage(`Jam tenang tersimpan: ${r.quiet_hours.start} sampai ${r.quiet_hours.end} WIB.`)
    } catch (err) {
      setMessage(err instanceof ApiError ? err.message : 'Jam tenang belum tersimpan. Coba lagi.')
    }
  }

  async function removeQuiet() {
    setMessage(null)
    try {
      await api.deleteQuietHours()
      setQuiet(null)
      setMessage('Jam tenang dihapus.')
    } catch (err) {
      setMessage(err instanceof ApiError ? err.message : 'Jam tenang belum terhapus. Coba lagi.')
    }
  }

  let control
  if (!loggedIn) {
    control = (
      <>
        <p>Masuk atau buat akun dulu untuk menyalakan peringatan.</p>
        <button type="button" className="button button--primary" onClick={props.onNeedAccount}>
          Masuk
        </button>
      </>
    )
  } else if (support.kind === 'in-app-browser') {
    control = (
      <p>
        Notifikasi tidak bisa dinyalakan di peramban bawaan {support.app}. Buka KAKILIMA di Chrome atau Safari untuk
        menyalakannya.
      </p>
    )
  } else if (support.kind === 'ios-needs-home-screen') {
    control = <IOSGuide tooOld={support.tooOld} />
  } else if (support.kind === 'unsupported') {
    control = <p>Peramban ini tidak mendukung notifikasi. Peta dan daftar pedagang tetap bisa dipakai.</p>
  } else if (permission() === 'denied') {
    control = (
      <p>
        Izin notifikasi untuk situs ini diblokir. Buka pengaturan situs di peramban, izinkan notifikasi, lalu muat ulang
        halaman ini.
      </p>
    )
  } else if (on) {
    control = (
      <button type="button" className="button button--quiet" disabled={busy} onClick={turnOff}>
        Matikan peringatan
      </button>
    )
  } else {
    control = (
      <button type="button" className="button button--primary" disabled={busy || !vapidKey} onClick={turnOn}>
        Nyalakan peringatan
      </button>
    )
  }

  return (
    <section className="panel" aria-labelledby={`${id}-title`}>
      <div className="hero">
        <Icon name="bell" size={30} />
        <h2 id={`${id}-title`}>Peringatan</h2>
        <p>Diberi tahu saat pedagang langganan dekat rumah, paling banyak {dailyLimit} kali sehari.</p>
      </div>
      <ul className="trust">
        <li>
          <Icon name="shield" size={14} />
          Lokasi ponsel Anda tidak pernah dikirim.
        </li>
      </ul>
      {loggedIn && support.kind === 'supported' && on !== null && (
        <div className={`status-card${on ? ' status-card--on' : ''}`}>
          <span className="status-card__icon">
            <Icon name="bell" size={22} />
          </span>
          <span className="status-card__text">
            <strong>{on ? 'Notifikasi aktif' : 'Notifikasi belum aktif'}</strong>
            <span className="muted">
              {on ? 'Di perangkat ini' : permission() === 'denied' ? 'Izin diblokir di pengaturan peramban' : 'Nyalakan agar tidak ketinggalan'}
            </span>
          </span>
        </div>
      )}
      {loggedIn && !hasHome && (
        <p className="note">
          Area rumah belum diatur.{' '}
          <button type="button" className="link-button" onClick={props.onNeedHome}>
            Simpan area rumah
          </button>
        </p>
      )}
      <div className="alerts-control">{control}</div>
      {message && (
        <p className="status-line" role="status">
          {message}
        </p>
      )}
      {loggedIn && (
        <form className="quiet" onSubmit={saveQuiet}>
          <h3>
            <Icon name="moon" size={18} style={{ verticalAlign: '-3px', marginRight: 8 }} />
            Jam tenang
          </h3>
          <div className="time-row">
            <label>
              Mulai
              <input type="time" value={start} onChange={(e) => setStart(e.target.value)} required />
            </label>
            <label>
              Selesai
              <input type="time" value={end} onChange={(e) => setEnd(e.target.value)} required />
            </label>
          </div>
          <div className="actions">
            <button type="submit" className="button button--secondary">
              Simpan jam tenang
            </button>
            {quiet && (
              <button type="button" className="button button--quiet" onClick={removeQuiet}>
                Hapus jam tenang
              </button>
            )}
          </div>
        </form>
      )}
    </section>
  )
}
