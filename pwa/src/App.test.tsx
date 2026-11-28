import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App'
import { parseRoute } from './lib/route'
import type { Env } from './lib/platform'
import { snapToCell } from './lib/grid'
import { bakso, fakeApi } from './test/fakeApi'
import { mapPropsRef as mapProps } from './test/mapState'

vi.mock('./components/MapView', () => import('./test/mapMock'))

const androidEnv: Env = {
  userAgent: 'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/126.0 Mobile Safari/537.36',
  maxTouchPoints: 5,
  platform: 'Linux armv8l',
  standaloneMedia: false,
  navigatorStandalone: undefined,
  hasServiceWorker: false,
  hasPushManager: false,
  hasNotification: false,
}

beforeEach(() => {
  mapProps.current = null
})

describe('routes', () => {
  it('reads profile links and selected vendors', () => {
    expect(parseRoute('/p/dmbks2', '')).toEqual({ profile: 'DMBKS2', vendor: null })
    expect(parseRoute('/', '?v=DMSTE3')).toEqual({ profile: null, vendor: 'DMSTE3' })
    expect(parseRoute('/p/../x', '?v=<script>')).toEqual({ profile: null, vendor: null })
  })
})

describe('map first screen', () => {
  it('shows the map and active vendors without an account', async () => {
    const api = fakeApi()
    render(<App api={api} env={androidEnv} />)
    expect(screen.getByTestId('map')).toBeInTheDocument()
    const list = await screen.findByRole('list', { name: 'Pedagang di area peta' })
    expect(within(list).getByText('Bakso Demo Mang Ujang')).toBeInTheDocument()
    expect(within(list).getByText(/Mangkal sampai sekitar 14:30/)).toBeInTheDocument()
    expect(api.mapVendors).toHaveBeenCalledWith('106.78,-6.32,106.81,-6.29', expect.anything())
    expect(api.register).not.toHaveBeenCalled()
  })

  it('explains an empty map and offers a vendor code', async () => {
    const api = fakeApi({ mapVendors: vi.fn().mockResolvedValue({ vendors: [], server_time: '' }) })
    render(<App api={api} env={androidEnv} />)
    expect(await screen.findByText('Belum ada pedagang yang berjualan di area peta ini.')).toBeInTheDocument()
    expect(screen.getByLabelText('Punya kode pedagang?')).toBeInTheDocument()
  })

  it('shows "menghubungkan" while the server wakes up, not a raw error', async () => {
    const { ApiError } = await import('./api/client')
    const api = fakeApi({ mapVendors: vi.fn().mockRejectedValue(new ApiError(0, 'timeout', 'x')) })
    render(<App api={api} env={androidEnv} />)
    expect(await screen.findByText(/Server mungkin sedang bangun/)).toBeInTheDocument()
    expect(screen.queryByText('x')).not.toBeInTheDocument()
  })
})

describe('follow flow', () => {
  it('asks for an account, follows, then saves a home area picked on the map', async () => {
    const user = userEvent.setup()
    const api = fakeApi()
    api.follows.mockResolvedValueOnce({ follows: [] }).mockResolvedValue({
      follows: [{ ...bakso, muted: false, live: true }],
    })
    render(<App api={api} env={androidEnv} />)

    await user.click(await screen.findByRole('button', { name: /Bakso Demo Mang Ujang/ }))
    await user.click(screen.getByRole('button', { name: 'Ikuti' }))

    // No account yet: a short form appears with the reason.
    expect(screen.getByText('Buat akun untuk mengikuti Bakso Demo Mang Ujang.')).toBeInTheDocument()
    await user.type(screen.getByLabelText('Nama panggilan'), 'Rina')
    await user.type(screen.getByLabelText('Kata sandi'), 'kunyit-kuning-42')
    await user.click(screen.getByRole('button', { name: 'Buat akun' }))

    await waitFor(() => expect(api.follow).toHaveBeenCalledWith('DMBKS2'))
    expect(api.register).toHaveBeenCalledWith('Rina', 'kunyit-kuning-42')

    // Next step: save the home area.
    expect(await screen.findByRole('heading', { name: 'Simpan area rumah' })).toBeInTheDocument()
    expect(screen.getByTestId('map')).toHaveAttribute('data-picking', 'true')
    const save = screen.getByRole('button', { name: 'Simpan area rumah' })
    expect(save).toBeDisabled()

    act(() => mapProps.current!.onPick(-6.307512345, 106.796123456))
    await user.click(screen.getByRole('radio', { name: '800 m' }))
    await user.click(save)

    const cell = snapToCell(-6.307512345, 106.796123456, 250)
    expect(api.saveHomeArea).toHaveBeenCalledWith(cell.lat, cell.lng, 800)
    expect(await screen.findByText('Area rumah tersimpan.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Nyalakan peringatan' })).toBeInTheDocument()
    expect(JSON.parse(localStorage.getItem('kakilima.resident')!).nickname).toBe('Rina')
  })

  it('lets keyboard users pick the map centre as the home area', async () => {
    const user = userEvent.setup()
    localStorage.setItem('kakilima.resident', JSON.stringify({ token: 't', nickname: 'Rina', expiresAt: '2999-01-01T00:00:00Z' }))
    const api = fakeApi()
    render(<App api={api} env={androidEnv} />)
    await user.click(screen.getByRole('button', { name: 'Akun' }))
    await user.click(await screen.findByRole('button', { name: 'Simpan area rumah' }))
    await user.click(screen.getByRole('button', { name: 'Pakai titik tengah peta' }))
    await user.click(screen.getByRole('button', { name: 'Simpan area rumah' }))
    const cell = snapToCell(-6.305, 106.795, 250)
    expect(api.saveHomeArea).toHaveBeenCalledWith(cell.lat, cell.lng, 500)
  })

  it('shows the API message when the password is too common', async () => {
    const user = userEvent.setup()
    const { ApiError } = await import('./api/client')
    const api = fakeApi({
      register: vi.fn().mockRejectedValue(new ApiError(422, 'password_too_common', 'Kata sandi ini terlalu umum.')),
    })
    render(<App api={api} env={androidEnv} />)
    await user.click(screen.getByRole('button', { name: 'Akun' }))
    await user.type(screen.getByLabelText('Nama panggilan'), 'Rina')
    await user.type(screen.getByLabelText('Kata sandi'), '123456')
    await user.click(screen.getByRole('button', { name: 'Buat akun' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Kata sandi ini terlalu umum.')
  })

  it('opens a vendor profile link without showing a location', async () => {
    const user = userEvent.setup()
    window.history.replaceState(null, '', '/p/DMBKS2')
    const api = fakeApi()
    render(<App api={api} env={androidEnv} />)
    expect(await screen.findByRole('heading', { name: 'Bakso Demo Mang Ujang' })).toBeInTheDocument()
    expect(screen.getByText('Kode DMBKS2')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Ikuti' }))
    expect(screen.getByText('Buat akun untuk mengikuti Bakso Demo Mang Ujang.')).toBeInTheDocument()
  })
})

describe('without push support', () => {
  it('keeps the map and following list working and explains why alerts are unavailable', async () => {
    const user = userEvent.setup()
    localStorage.setItem('kakilima.resident', JSON.stringify({ token: 't', nickname: 'Rina', expiresAt: '2999-01-01T00:00:00Z' }))
    const api = fakeApi({ follows: vi.fn().mockResolvedValue({ follows: [{ ...bakso, muted: false, live: true }] }) })
    render(<App api={api} env={androidEnv} />)
    expect(await screen.findByRole('list', { name: 'Pedagang di area peta' })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Peringatan' }))
    expect(screen.getByText(/tidak mendukung notifikasi\. Peta dan daftar pedagang tetap bisa dipakai/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Nyalakan peringatan' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Diikuti' }))
    expect(await screen.findByText('Bakso Demo Mang Ujang')).toBeInTheDocument()
    await user.click(screen.getByRole('checkbox', { name: 'Bisukan notifikasi' }))
    expect(api.mute).toHaveBeenCalledWith('DMBKS2', true)
  })
})

describe('session expiry', () => {
  it('signs out locally when the token is rejected', async () => {
    const { ApiError } = await import('./api/client')
    localStorage.setItem('kakilima.resident', JSON.stringify({ token: 't', nickname: 'Rina', expiresAt: '2999-01-01T00:00:00Z' }))
    const api = fakeApi({ follows: vi.fn().mockRejectedValue(new ApiError(401, 'token_invalid', 'x')) })
    render(<App api={api} env={androidEnv} />)
    expect(await screen.findByText('Sesi masuk Anda sudah berakhir. Silakan masuk lagi.')).toBeInTheDocument()
    expect(localStorage.getItem('kakilima.resident')).toBeNull()
  })
})
