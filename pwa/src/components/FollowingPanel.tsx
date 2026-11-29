import { useId } from 'react'
import type { FollowedVendor } from '../api/types'
import type { CSSProperties } from 'react'
import { CodeEntry } from './CodeEntry'
import { CartIllustration, Icon } from './Icons'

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
      <div className="section-head">
        <h2 id={`${id}-title`}>Pedagang yang Anda ikuti</h2>
        {props.loggedIn && props.follows.length > 0 && (
          <span className="count" aria-label={`${props.follows.length} pedagang`}>
            {props.follows.length}
          </span>
        )}
      </div>
      {!props.loggedIn ? (
        <>
          <p className="muted">Masuk untuk melihat daftar Anda.</p>
          <button type="button" className="button button--primary" onClick={props.onNeedAccount}>
            Masuk
          </button>
        </>
      ) : props.follows.length === 0 ? (
        <div className="empty">
          <CartIllustration />
          <p>
            <strong>Belum ada</strong>
          </p>
          <p className="muted">Ikuti pedagang dari peta.</p>
        </div>
      ) : (
        <ul className="follow-list">
          {props.follows.map((f, i) => (
            <li key={f.code} className="follow-row" style={{ '--i': i } as CSSProperties}>
              <div className="follow-row__top">
                <span className={`avatar ${f.live ? 'avatar--round' : 'avatar--idle'}`} aria-hidden="true">
                  <Icon name="shop" size={24} />
                </span>
                <div className="follow-row__text">
                  <span className="vendor-row__name">
                    {f.shop_name}
                    {f.synthetic && <span className="demo-tag">Data demo</span>}
                  </span>
                  <span className="vendor-row__meta">{f.goods}</span>
                  <span className={`live-dot${f.live ? ' live-dot--on' : ''}`}>
                    {f.live ? 'Sedang berjualan' : 'Tidak sedang berjualan'}
                  </span>
                </div>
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
                <div className="follow-row__links">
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
              </div>
            </li>
          ))}
        </ul>
      )}
      <CodeEntry onOpen={props.onOpenCode} />
    </section>
  )
}
