import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import { useEffect, useLayoutEffect, useRef } from 'react'
import type { MapVendor } from '../api/types'
import { DEFAULT_CENTER, DEFAULT_ZOOM, TILE_ATTRIBUTION, TILE_URL } from '../config'
import { cellBounds } from '../lib/grid'
import { modeLabel } from '../lib/text'

export interface MapViewProps {
  vendors: MapVendor[]
  selected: string | null
  onSelect: (code: string) => void
  onBounds: (bbox: string) => void
  cellMeters: number
  home: { lat: number; lng: number; radius: number } | null
  picking: boolean
  picked: { lat: number; lng: number } | null
  pickRadius: number
  onPick: (lat: number, lng: number) => void
  /** Changing `key` recentres the map. Used for "Lokasi saya" and selection. */
  focus: { lat: number; lng: number; zoom?: number; key: number } | null
  /** Centre on this vendor as soon as it is among `vendors` (once per key). */
  centerOn: { code: string; key: number } | null
}

const reducedMotion = () =>
  typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches

function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!)
}

function vendorIcon(v: MapVendor, selected: boolean): L.DivIcon {
  // Shape and letter carry the mode, so it does not depend on colour alone.
  const kind = v.mode === 'staying' ? 'staying' : 'roaming'
  const letter = v.mode === 'staying' ? 'M' : 'K'
  return L.divIcon({
    className: '',
    html: `<span class="pin pin--${kind}${selected ? ' pin--selected' : ''}" aria-hidden="true">${letter}</span>`,
    iconSize: selected ? [44, 44] : [36, 36],
    iconAnchor: selected ? [22, 22] : [18, 18],
  })
}

export default function MapView(props: MapViewProps) {
  const el = useRef<HTMLDivElement>(null)
  const map = useRef<L.Map | null>(null)
  const vendorLayer = useRef<L.LayerGroup | null>(null)
  const homeLayer = useRef<L.LayerGroup | null>(null)
  const pickLayer = useRef<L.LayerGroup | null>(null)
  const latest = useRef(props)
  useLayoutEffect(() => {
    latest.current = props
  })

  // Create the map once.
  useEffect(() => {
    if (!el.current || map.current) return
    const still = reducedMotion()
    const m = L.map(el.current, {
      center: DEFAULT_CENTER,
      zoom: DEFAULT_ZOOM,
      minZoom: 12,
      zoomAnimation: !still,
      fadeAnimation: !still,
      markerZoomAnimation: !still,
    })
    m.attributionControl.setPrefix('<a href="https://leafletjs.com">Leaflet</a>')
    L.tileLayer(TILE_URL, { attribution: TILE_ATTRIBUTION, maxZoom: 19 }).addTo(m)
    vendorLayer.current = L.layerGroup().addTo(m)
    homeLayer.current = L.layerGroup().addTo(m)
    pickLayer.current = L.layerGroup().addTo(m)
    const report = () => latest.current.onBounds(m.getBounds().toBBoxString())
    m.on('moveend', report)
    m.on('click', (e: L.LeafletMouseEvent) => {
      if (latest.current.picking) latest.current.onPick(e.latlng.lat, e.latlng.lng)
    })
    map.current = m
    report()
    // Keep tiles and bounds right when the container changes size
    // (rotation, desktop resize, panels opening).
    const resize = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => m.invalidateSize())
    resize?.observe(el.current)
    m.on('resize', report)
    return () => {
      resize?.disconnect()
      m.remove()
      map.current = null
    }
  }, [])

  // Vendors: an approximate-area square plus a marker at the cell centre.
  useEffect(() => {
    const layer = vendorLayer.current
    if (!layer) return
    layer.clearLayers()
    for (const v of props.vendors) {
      const isSel = v.code === props.selected
      L.rectangle(cellBounds(v.cell.lat, v.cell.lng, props.cellMeters), {
        color: v.mode === 'staying' ? '#2F6B4F' : '#17408B',
        weight: isSel ? 2 : 1,
        fillOpacity: isSel ? 0.18 : 0.08,
        interactive: false,
      }).addTo(layer)
      L.marker([v.cell.lat, v.cell.lng], {
        icon: vendorIcon(v, isSel),
        title: `${v.shop_name}, ${modeLabel(v)}`,
        alt: v.shop_name,
        keyboard: true,
        zIndexOffset: isSel ? 1000 : 0,
      })
        .on('click', () => latest.current.onSelect(v.code))
        .bindTooltip(escapeHtml(v.shop_name), { direction: 'top', offset: [0, -18] })
        .addTo(layer)
    }
  }, [props.vendors, props.selected, props.cellMeters])

  // Saved home area.
  useEffect(() => {
    const layer = homeLayer.current
    if (!layer) return
    layer.clearLayers()
    if (props.home && !props.picking) {
      L.circle([props.home.lat, props.home.lng], {
        radius: props.home.radius,
        color: '#14212B',
        dashArray: '6 6',
        weight: 2,
        fill: false,
        interactive: false,
      }).addTo(layer)
    }
  }, [props.home, props.picking])

  // Point being picked for the home area.
  useEffect(() => {
    const layer = pickLayer.current
    const m = map.current
    if (!layer || !m) return
    layer.clearLayers()
    m.getContainer().classList.toggle('map--picking', props.picking)
    if (props.picking && props.picked) {
      L.rectangle(cellBounds(props.picked.lat, props.picked.lng, props.cellMeters), {
        color: '#14212B',
        weight: 2,
        fillOpacity: 0.15,
        interactive: false,
      }).addTo(layer)
      L.circle([props.picked.lat, props.picked.lng], {
        radius: props.pickRadius,
        color: '#C8321E',
        weight: 2,
        fillOpacity: 0.05,
        interactive: false,
      }).addTo(layer)
    }
  }, [props.picking, props.picked, props.pickRadius, props.cellMeters])

  // Centre on a vendor from a link or notification once it has loaded.
  const centred = useRef<number | null>(null)
  useEffect(() => {
    const m = map.current
    const target = props.centerOn
    if (!m || !target || centred.current === target.key) return
    const v = props.vendors.find((x) => x.code === target.code)
    if (!v) return
    centred.current = target.key
    m.setView([v.cell.lat, v.cell.lng], 16, { animate: !reducedMotion() })
  }, [props.centerOn, props.vendors])

  // Recentre on request. Only the key decides when to recentre.
  const focusKey = props.focus?.key
  useEffect(() => {
    const m = map.current
    const f = latest.current.focus
    if (!m || !f || focusKey === undefined) return
    m.setView([f.lat, f.lng], f.zoom ?? Math.max(m.getZoom(), 15), { animate: !reducedMotion() })
  }, [focusKey])

  return <div ref={el} className="map" role="region" aria-label="Peta pedagang yang sedang berjualan" />
}
