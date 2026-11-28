import type { MapVendor } from '../api/types'
import { modeLabel, updatedLabel } from '../lib/text'

interface Props {
  vendors: MapVendor[]
  selected: string | null
  onSelect: (code: string) => void
}

export function VendorList({ vendors, selected, onSelect }: Props) {
  return (
    <ul className="vendor-list" aria-label="Pedagang di area peta">
      {vendors.map((v) => (
        <li key={v.code}>
          <button
            type="button"
            className="vendor-row"
            aria-current={v.code === selected ? 'true' : undefined}
            onClick={() => onSelect(v.code)}
          >
            <span className={`mode-tag mode-tag--${v.mode}`}>{v.mode === 'staying' ? 'M' : 'K'}</span>
            <span className="vendor-row__text">
              <span className="vendor-row__name">
                {v.shop_name}
                {v.synthetic && <span className="demo-tag">Data demo</span>}
              </span>
              <span className="vendor-row__meta">
                {v.goods} · {modeLabel(v)}
                {v.followed && ' · Anda ikuti'}
              </span>
            </span>
          </button>
        </li>
      ))}
    </ul>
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
        <h2 id="detail-title">{vendor.shop_name}</h2>
        <button type="button" className="link-button" onClick={onClose}>
          Tutup
        </button>
      </div>
      {vendor.synthetic && <p className="demo-note">Data demo, bukan pedagang sungguhan.</p>}
      <p className="detail__goods">{vendor.goods}</p>
      <p className="detail__mode">
        <strong>{modeLabel(vendor)}</strong>
        <br />
        <span className="muted">{updatedLabel(vendor.updated_at)}. Posisi di peta adalah area perkiraan, bukan titik persis.</span>
      </p>
      {vendor.followed ? (
        <button type="button" className="button button--quiet" disabled={busy} onClick={onUnfollow}>
          Berhenti ikuti
        </button>
      ) : (
        <button type="button" className="button button--primary" disabled={busy} onClick={onFollow}>
          Ikuti
        </button>
      )}
    </section>
  )
}
