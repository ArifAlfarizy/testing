import type { CSSProperties } from 'react'
import type { MapVendor } from '../api/types'
import { modeLabel, updatedLabel } from '../lib/text'
import { Icon } from './Icons'

interface Props {
  vendors: MapVendor[]
  selected: string | null
  onSelect: (code: string) => void
}

/** Round avatar for roaming, rounded square for staying: shape and glyph, not just colour. */
export function ModeAvatar({ mode, size }: { mode: MapVendor['mode']; size?: 'lg' }) {
  return (
    <span className={`avatar avatar--${mode === 'staying' ? 'staying' : 'roaming'}${size ? ` avatar--${size}` : ''}`} aria-hidden="true">
      <Icon name={mode === 'staying' ? 'stay' : 'roam'} size={size ? 30 : 24} />
    </span>
  )
}

export function ModeChip({ vendor }: { vendor: Pick<MapVendor, 'mode' | 'staying_until_local'> }) {
  return (
    <span className={`chip chip--${vendor.mode === 'staying' ? 'staying' : 'roaming'}`}>
      <Icon name={vendor.mode === 'staying' ? 'stay' : 'roam'} size={12} />
      {modeLabel(vendor)}
    </span>
  )
}

export function VendorList({ vendors, selected, onSelect }: Props) {
  return (
    <ul className="vendor-list" aria-label="Pedagang di area peta">
      {vendors.map((v, i) => (
        <li key={v.code} style={{ '--i': i } as CSSProperties}>
          <button
            type="button"
            className="vendor-row"
            aria-current={v.code === selected ? 'true' : undefined}
            onClick={() => onSelect(v.code)}
          >
            <ModeAvatar mode={v.mode} />
            <span className="vendor-row__text">
              <span className="vendor-row__name">
                {v.shop_name}
                {v.synthetic && <span className="demo-tag">Data demo</span>}
              </span>
              <span className="vendor-row__meta">{v.goods}</span>
              <span className="chips">
                <ModeChip vendor={v} />
                {v.followed && (
                  <span className="chip chip--followed">
                    <Icon name="heart" size={12} />
                    Anda ikuti
                  </span>
                )}
              </span>
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
}

/** Placeholder rows while the first map query is in flight. */
export function VendorSkeleton() {
  return (
    <div className="skeleton-list" role="status">
      <span className="sr-only">Memuat pedagang di sekitar.</span>
      {[0, 1, 2].map((i) => (
        <div className="skeleton" key={i} aria-hidden="true">
          <span className="skeleton__avatar" />
          <span className="skeleton__lines">
            <span className="skeleton__line" />
            <span className="skeleton__line" />
          </span>
        </div>
      ))}
    </div>
  )
}

interface DetailProps {
  vendor: MapVendor
  busy: boolean
  onFollow: () => void
  onUnfollow: () => void
  onClose: () => void
}

export function VendorDetail({ vendor, busy, onFollow, onUnfollow, onClose }: DetailProps) {
  return (
    <section className="detail" aria-labelledby="detail-title">
      <div className="detail__head">
        <ModeAvatar mode={vendor.mode} size="lg" />
        <h2 id="detail-title">{vendor.shop_name}</h2>
        <button type="button" className="icon-button" onClick={onClose} aria-label="Tutup">
          <Icon name="close" size={18} />
        </button>
      </div>
      {vendor.synthetic && <p className="demo-note">Data demo</p>}
      <p className="detail__goods">{vendor.goods}</p>
      <div className="detail__mode">
        <span className="chips">
          <ModeChip vendor={vendor} />
        </span>
        <span className="muted">{updatedLabel(vendor.updated_at)} · Posisi perkiraan</span>
      </div>
      {vendor.followed ? (
        <button type="button" className="button button--quiet" disabled={busy} onClick={onUnfollow}>
          Berhenti ikuti
        </button>
      ) : (
        <button type="button" className="button button--primary" disabled={busy} onClick={onFollow}>
          <Icon name="heart" size={18} />
          Ikuti
        </button>
      )}
    </section>
  )
}
