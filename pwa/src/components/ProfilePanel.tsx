import { useEffect, useId, useState } from 'react'
import { ApiError, type Api } from '../api/client'
import type { PublicProfile } from '../api/types'
import { Icon } from './Icons'

interface Props {
  api: Api
  code: string
  following: boolean
  busy: boolean
  onFollow: (p: PublicProfile) => void
  onClose: () => void
}

/** Public vendor page reached from /p/<code>. It never shows a location.
 * Rendered with key={code}, so a new code starts with fresh state. */
export function ProfilePanel({ api, code, following, busy, onFollow, onClose }: Props) {
  const [profile, setProfile] = useState<PublicProfile | null>(null)
  const [error, setError] = useState<string | null>(null)
  const id = useId()

  useEffect(() => {
    let live = true
    api
      .profile(code)
      .then((p) => live && setProfile(p))
      .catch((e) => live && setError(e instanceof ApiError ? e.message : 'Profil pedagang belum bisa dimuat. Coba lagi.'))
    return () => {
      live = false
    }
  }, [api, code])

  return (
    <section className="panel" aria-labelledby={`${id}-title`}>
      {error ? (
        <>
          <h2 id={`${id}-title`}>Pedagang tidak ditemukan</h2>
          <p className="error" role="alert">
            {error}
          </p>
        </>
      ) : !profile ? (
        <h2 id={`${id}-title`}>Memuat profil pedagang</h2>
      ) : (
        <div className="detail">
          <div className="detail__head">
            <span className="avatar avatar--lg avatar--round" aria-hidden="true">
              <Icon name="shop" size={30} />
            </span>
            <div>
              <p className="eyebrow">Kode {profile.code}</p>
              <h2 id={`${id}-title`}>{profile.shop_name}</h2>
            </div>
          </div>
          {profile.synthetic && <p className="demo-note">Data demo, bukan pedagang sungguhan.</p>}
          <p className="detail__goods">{profile.goods}</p>
          <p className="muted">Ikuti untuk melihatnya di peta dan mendapat notifikasi.</p>
          {following ? (
            <p className="status-line">
              <Icon name="check" size={16} /> Anda sudah mengikuti pedagang ini.
            </p>
          ) : (
            <button type="button" className="button button--primary" disabled={busy} onClick={() => onFollow(profile)}>
              <Icon name="heart" size={18} />
              Ikuti
            </button>
          )}
        </div>
      )}
      <button type="button" className="link-button" onClick={onClose}>
        Lihat peta
      </button>
    </section>
  )
}
