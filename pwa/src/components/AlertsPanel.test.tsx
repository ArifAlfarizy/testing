import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fakeApi } from '../test/fakeApi'
import { AlertsPanel } from './AlertsPanel'

afterEach(() => vi.unstubAllGlobals())

const base = {
  loggedIn: true,
  hasHome: true,
  vapidKey: 'BEl62iUYgUivxIkv69yViEuiBIa',
  dailyLimit: 5,
  onNeedAccount: () => {},
  onNeedHome: () => {},
}

describe('AlertsPanel', () => {
  it('explains what is sent and when, before asking anything', () => {
    render(<AlertsPanel api={fakeApi()} {...base} support={{ kind: 'unsupported' }} />)
    expect(screen.getByText(/paling banyak 5 kali sehari/)).toBeInTheDocument()
    expect(screen.getByText(/Lokasi ponsel Anda tidak pernah dikirim/)).toBeInTheDocument()
  })

  it('shows the iPhone Home Screen guide in a Safari tab', () => {
    render(<AlertsPanel api={fakeApi()} {...base} support={{ kind: 'ios-needs-home-screen', tooOld: false }} />)
    expect(screen.getByRole('note', { name: 'Panduan iPhone' })).toBeInTheDocument()
    expect(screen.getByText('Pilih Tambah ke Layar Utama, lalu Tambah.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Nyalakan peringatan' })).not.toBeInTheDocument()
  })

  it('warns when iOS is older than 16.4', () => {
    render(<AlertsPanel api={fakeApi()} {...base} support={{ kind: 'ios-needs-home-screen', tooOld: true }} />)
    expect(screen.getByText(/lebih lama dari 16.4/)).toBeInTheDocument()
  })

  it('hides the guide once opened from the Home Screen', () => {
    vi.stubGlobal('Notification', { permission: 'default', requestPermission: vi.fn() })
    render(<AlertsPanel api={fakeApi()} {...base} support={{ kind: 'supported' }} />)
    expect(screen.queryByRole('note', { name: 'Panduan iPhone' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Nyalakan peringatan' })).toBeInTheDocument()
  })

  it('asks for permission only after a tap, and copes with a refusal', async () => {
    const user = userEvent.setup()
    const requestPermission = vi.fn().mockResolvedValue('denied')
    vi.stubGlobal('Notification', { permission: 'default', requestPermission })
    vi.stubGlobal('PushManager', function PushManager() {})
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      value: { ready: Promise.resolve({}), getRegistration: vi.fn().mockResolvedValue(undefined) },
    })
    const api = fakeApi()
    render(<AlertsPanel api={api} {...base} support={{ kind: 'supported' }} />)
    expect(requestPermission).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Nyalakan peringatan' }))
    expect(requestPermission).toHaveBeenCalledOnce()
    expect(await screen.findByText(/Izin notifikasi tidak diberikan\. Peta tetap bisa dipakai/)).toBeInTheDocument()
    expect(api.savePushSubscription).not.toHaveBeenCalled()
  })

  it('explains blocked permission instead of showing a dead button', () => {
    vi.stubGlobal('Notification', { permission: 'denied', requestPermission: vi.fn() })
    render(<AlertsPanel api={fakeApi()} {...base} support={{ kind: 'supported' }} />)
    expect(screen.getByText(/diblokir/)).toBeInTheDocument()
  })

  it('tells people inside chat apps to open a real browser', () => {
    render(<AlertsPanel api={fakeApi()} {...base} support={{ kind: 'in-app-browser', app: 'WhatsApp' }} />)
    expect(screen.getByText(/peramban bawaan WhatsApp/)).toBeInTheDocument()
  })

  it('saves quiet hours', async () => {
    const user = userEvent.setup()
    const api = fakeApi({
      saveQuietHours: vi.fn().mockResolvedValue({ quiet_hours: { start: '21:00', end: '06:00', timezone: 'Asia/Jakarta' } }),
    })
    render(<AlertsPanel api={api} {...base} support={{ kind: 'unsupported' }} />)
    await user.click(screen.getByRole('button', { name: 'Simpan jam tenang' }))
    expect(api.saveQuietHours).toHaveBeenCalledWith('21:00', '06:00')
    expect(await screen.findByText('Jam tenang tersimpan: 21:00 sampai 06:00 WIB.')).toBeInTheDocument()
  })

  it('asks people without an account to sign in first', () => {
    render(<AlertsPanel api={fakeApi()} {...base} loggedIn={false} support={{ kind: 'supported' }} />)
    expect(screen.getByRole('button', { name: 'Masuk' })).toBeInTheDocument()
  })
})
