import { useId, useState } from 'react'
import { ApiError, type Api } from '../api/client'
import type { HomeArea } from '../api/types'
import { snapToCell } from '../lib/grid'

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
      <p>
        Ketuk peta di sekitar rumah Anda. Kami menyimpan kotak area sekitar {cellMeters} m, bukan titik persis, dan
        membandingkannya dengan area pedagang yang Anda ikuti.
      </p>
      <button type="button" className="link-button" onClick={onUseCenter}>
        Pakai titik tengah peta
      </button>
      <p className="status-line" aria-live="polite">
        {picked ? 'Area dipilih. Anda bisa mengetuk tempat lain untuk mengganti.' : 'Belum ada area yang dipilih.'}
      </p>
      <fieldset>
        <legend>Beri tahu saya bila pedagang berada dalam jarak</legend>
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
