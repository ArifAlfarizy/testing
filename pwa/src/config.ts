// Build-time settings. Override with VITE_* variables (see .env.example).
export const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || 'http://localhost:8787').replace(/\/$/, '')

// The tile layer is configurable so the OSM community server can be swapped
// for another provider without code changes. OSM attribution is mandatory.
export const TILE_URL = import.meta.env.VITE_TILE_URL || 'https://tile.openstreetmap.org/{z}/{x}/{y}.png'
export const TILE_ATTRIBUTION =
  import.meta.env.VITE_TILE_ATTRIBUTION ||
  '&copy; <a href="https://www.openstreetmap.org/copyright">Kontributor OpenStreetMap</a>'

// Pondok Labu, Cilandak, Jakarta Selatan.
export const DEFAULT_CENTER: [number, number] = [-6.308, 106.796]
export const DEFAULT_ZOOM = 15

// The map is refreshed every 20 seconds while the tab is visible.
export const POLL_INTERVAL_MS = 20_000
