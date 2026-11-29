import { useId, useState } from 'react'
import { ApiError, type Api } from '../api/client'
import type { HomeArea } from '../api/types'
import { snapToCell } from '../lib/grid'
import { Icon } from './Icons'

interface Props {
  api: Api
  cellMeters: number
  radiusOptions: number[]
  radius: number
  onRadius: (r: number) => void
  picked: { lat: number; lng: number } | null
  /** Picks the centre of the current map view (for keyboard users). */
  onUseCenter: () => void
  onSaved: (h: HomeArea) => void
  onCancel: () => void
}

export function HomeAreaPanel({ api, cellMeters, radiusOptions, radius, onRadius, picked, onUseCenter, onSaved, onCancel }: Props) {
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const id = useId()

  async function save() {
    if (!picked) return
    setBusy(true)
    setError(null)
    try {
      // Snap on this device first; only the cell centre is sent.
      const cell = snapToCell(picked.lat, picked.lng, cellMeters)
      const res = await api.saveHomeArea(cell.lat, cell.lng, radius)
      onSaved(res.home_area)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Area rumah belum tersimpan. Coba lagi.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="panel" aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`}>Simpan area rumah</h2>
      <p className="muted">Hanya area sekitar {cellMeters} m yang disimpan, bukan titik persis.</p>
      <div className={`status-card${picked ? ' status-card--on' : ''}`}>
        <span className="status-card__icon">
          <Icon name={picked ? 'check' : 'pin'} size={22} />
        </span>
        <p className="status-line" aria-live="polite" style={{ margin: 0 }}>
          {picked ? 'Area dipilih.' : 'Ketuk peta untuk memilih.'}
        </p>
      </div>
      <button type="button" className="button button--quiet" onClick={onUseCenter}>
        <Icon name="locate" size={18} />
        Pakai titik tengah peta
      </button>
      <fieldset>
        <legend>Radius notifikasi</legend>
        <div className="choices">
          {radiusOptions.map((r) => (
            <label key={r} className="choice">
              <input type="radio" name={`${id}-radius`} value={r} checked={radius === r} onChange={() => onRadius(r)} />
              {r} m
            </label>
          ))}
        </div>
      </fieldset>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <div className="actions">
        <button type="button" className="button button--primary" disabled={!picked || busy} onClick={save}>
          Simpan area rumah
        </button>
        <button type="button" className="button button--quiet" onClick={onCancel}>
          Batal
        </button>
      </div>
    </section>
  )
}
