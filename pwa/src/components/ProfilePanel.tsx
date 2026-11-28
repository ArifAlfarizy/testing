import { useEffect, useId, useState } from 'react'
import { ApiError, type Api } from '../api/client'
import type { PublicProfile } from '../api/types'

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
        <>
          <p className="eyebrow">Kode {profile.code}</p>
          <h2 id={`${id}-title`}>{profile.shop_name}</h2>
          {profile.synthetic && <p className="demo-note">Data demo, bukan pedagang sungguhan.</p>}
          <p className="detail__goods">{profile.goods}</p>
          <p>
            Ikuti untuk melihat {profile.shop_name} di peta saat sedang berjualan, dan dapatkan notifikasi saat lewat
            dekat area rumah Anda.
          </p>
          {following ? (
            <p className="status-line">Anda sudah mengikuti pedagang ini.</p>
          ) : (
            <button type="button" className="button button--primary" disabled={busy} onClick={() => onFollow(profile)}>
              Ikuti
            </button>
          )}
        </>
      )}
      <button type="button" className="link-button" onClick={onClose}>
        Lihat peta
      </button>
    </section>
  )
}
