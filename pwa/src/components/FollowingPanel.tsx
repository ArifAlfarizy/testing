import { useId } from 'react'
import type { FollowedVendor } from '../api/types'
import { CodeEntry } from './CodeEntry'

interface Props {
  loggedIn: boolean
  follows: FollowedVendor[]
  busy: string | null
  onMute: (code: string, muted: boolean) => void
  onUnfollow: (code: string) => void
  onShow: (code: string) => void
  onOpenCode: (code: string) => void
  onNeedAccount: () => void
}

export function FollowingPanel(props: Props) {
  const id = useId()
  return (
    <section className="panel" aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`}>Pedagang yang Anda ikuti</h2>
      {!props.loggedIn ? (
        <>
          <p>Masuk untuk melihat pedagang yang Anda ikuti.</p>
          <button type="button" className="button button--primary" onClick={props.onNeedAccount}>
            Masuk
          </button>
        </>
      ) : props.follows.length === 0 ? (
        <p>
          Anda belum mengikuti pedagang. Ketuk pedagang di peta lalu pilih Ikuti, atau buka tautan yang dibagikan
          pedagang langganan Anda.
        </p>
      ) : (
        <ul className="follow-list">
          {props.follows.map((f) => (
            <li key={f.code} className="follow-row">
              <div className="follow-row__text">
                <span className="vendor-row__name">
                  {f.shop_name}
                  {f.synthetic && <span className="demo-tag">Data demo</span>}
                </span>
                <span className="vendor-row__meta">
                  {f.goods} · {f.live ? 'Sedang berjualan' : 'Tidak sedang berjualan'}
                </span>
              </div>
              <div className="follow-row__actions">
                <label className="check">
                  <input
                    type="checkbox"
                    checked={f.muted}
                    disabled={props.busy === f.code}
                    onChange={(e) => props.onMute(f.code, e.target.checked)}
                  />
                  Bisukan notifikasi
                </label>
                {f.live && (
                  <button type="button" className="link-button" onClick={() => props.onShow(f.code)}>
                    Lihat di peta
                  </button>
                )}
                <button
                  type="button"
                  className="link-button link-button--danger"
                  disabled={props.busy === f.code}
                  onClick={() => props.onUnfollow(f.code)}
                >
                  Berhenti ikuti
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
      <CodeEntry onOpen={props.onOpenCode} />
    </section>
  )
}
