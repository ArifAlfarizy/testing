export interface Cell {
  lat: number
  lng: number
}

export interface MapVendor {
  code: string
  shop_name: string
  goods: string
  synthetic: boolean
  mode: 'roaming' | 'staying'
  cell: Cell
  updated_at: string | null
  staying_until: string | null
  staying_until_local: string | null
  followed: boolean
}

export interface PublicProfile {
  code: string
  shop_name: string
  goods: string
  synthetic: boolean
}

export interface FollowedVendor extends PublicProfile {
  muted: boolean
  live: boolean
}

export interface HomeArea {
  cell: Cell
  radius_m: number
  updated_at: string
}

export interface QuietHours {
  start: string
  end: string
  timezone: string
}

export interface PublicConfig {
  grid_cell_m: number
  home_radius_options_m: number[]
  home_radius_default_m: number
  notify_daily_limit: number
  vapid_public_key: string
  timezone: string
}

export interface ResidentAuth {
  token: string
  expires_at: string
  resident: { nickname: string; created_at: string }
}
