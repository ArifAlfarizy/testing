import { useState } from 'react'
import type { FeedStatus } from '../hooks/useMapVendors'

export function ConnectionBanner({ status, onRetry }: { status: FeedStatus; onRetry: () => void }) {
  if (status.kind === 'ok' || status.kind === 'error') return null
  const text =
    status.kind === 'connecting'
      ? status.attempt === 0
        ? 'Menghubungkan ke server.'
        : 'Menghubungkan ke server. Server mungkin sedang bangun, biasanya kurang dari satu menit.'
      : 'Koneksi terputus. Mencoba lagi otomatis.'
  return (
    <div className="banner banner--info" role="status">
      <span>{text}</span>
      {status.attempt > 0 && (
        <button type="button" className="link-button" onClick={onRetry}>
          Coba lagi
        </button>
      )}
    </div>
  )
}

interface InAppProps {
  app: string
  url: string
  android: boolean
}

/** Shown inside chat apps' built-in browsers, where push may not work. */
export function InAppBrowserBanner({ app, url, android }: InAppProps) {
  const [copied, setCopied] = useState<'idle' | 'done' | 'manual'>('idle')
  const [open, setOpen] = useState(true)
  if (!open) return null

  async function copy() {
    try {
      await navigator.clipboard.writeText(url)
      setCopied('done')
    } catch {
      setCopied('manual')
    }
  }

  const u = new URL(url)
  const intent = `intent://${u.host}${u.pathname}${u.search}#Intent;scheme=${u.protocol.replace(':', '')};package=com.android.chrome;end`

  return (
    <div className="banner banner--warn" role="region" aria-label="Buka di peramban">
      <p>
        Anda membuka KAKILIMA di dalam {app}. Peta tetap bisa dipakai, tetapi notifikasi mungkin tidak berfungsi. Buka di
        peramban seperti Chrome atau Safari.
      </p>
      <div className="actions">
        {android && (
          <a className="button button--secondary" href={intent}>
            Buka di Chrome
          </a>
        )}
        <button type="button" className="button button--secondary" onClick={copy}>
          Salin tautan
        </button>
        <button type="button" className="link-button" onClick={() => setOpen(false)}>
          Tutup
        </button>
      </div>
      {copied === 'done' && <p role="status">Tautan tersalin. Tempel di peramban.</p>}
      {copied === 'manual' && (
        <p role="status">
          Salin tautan ini secara manual: <input readOnly value={url} onFocus={(e) => e.target.select()} aria-label="Tautan halaman" />
        </p>
      )}
    </div>
  )
}
