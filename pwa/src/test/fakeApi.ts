import { vi } from 'vitest'
import type { Api } from '../api/client'
import type { MapVendor, PublicConfig } from '../api/types'

export const testConfig: PublicConfig = {
  grid_cell_m: 250,
  home_radius_options_m: [300, 500, 800],
  home_radius_default_m: 500,
  notify_daily_limit: 5,
  vapid_public_key: 'BEl62iUYgUivxIkv69yViEuiBIa',
  timezone: 'Asia/Jakarta',
}

export const bakso: MapVendor = {
  code: 'DMBKS2',
  shop_name: 'Bakso Demo Mang Ujang',
  goods: 'Bakso urat dan mi ayam',
  synthetic: true,
  mode: 'roaming',
  cell: { lat: -6.3081228, lng: 106.795133 },
  updated_at: new Date().toISOString(),
  staying_until: null,
  staying_until_local: null,
  followed: false,
}

export const roti: MapVendor = {
  ...bakso,
  code: 'DMRTK4',
  shop_name: 'Roti Keliling Demo',
  goods: 'Roti manis',
  mode: 'staying',
  staying_until_local: '14:30',
}

export function fakeApi(over: Partial<Record<keyof Api, unknown>> = {}) {
  const base = {
    health: vi.fn().mockResolvedValue({ status: 'ok' }),
    config: vi.fn().mockResolvedValue(testConfig),
    mapVendors: vi.fn().mockResolvedValue({ vendors: [bakso, roti], server_time: new Date().toISOString() }),
    profile: vi.fn().mockResolvedValue({ code: 'DMBKS2', shop_name: 'Bakso Demo Mang Ujang', goods: 'Bakso urat', synthetic: true }),
    register: vi.fn().mockResolvedValue({
      token: 'tok-1',
      expires_at: new Date(Date.now() + 86400_000).toISOString(),
      resident: { nickname: 'Rina', created_at: new Date().toISOString() },
    }),
    login: vi.fn(),
    logout: vi.fn().mockResolvedValue(undefined),
    follows: vi.fn().mockResolvedValue({ follows: [] }),
    follow: vi.fn().mockResolvedValue({ follow: {} }),
    unfollow: vi.fn().mockResolvedValue(undefined),
    mute: vi.fn().mockResolvedValue({ muted: true }),
    homeArea: vi.fn().mockResolvedValue({ home_area: null }),
    saveHomeArea: vi.fn().mockImplementation((lat: number, lng: number, radius_m: number) =>
      Promise.resolve({ home_area: { cell: { lat, lng }, radius_m, updated_at: new Date().toISOString() } }),
    ),
    quietHours: vi.fn().mockResolvedValue({ quiet_hours: null }),
    saveQuietHours: vi.fn(),
    deleteQuietHours: vi.fn(),
    savePushSubscription: vi.fn(),
    deletePushSubscription: vi.fn(),
    request: vi.fn(),
  }
  return Object.assign(base, over) as typeof base & Api
}
