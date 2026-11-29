import { useId, useState, type FormEvent } from 'react'
import { ApiError, type Api } from '../api/client'
import type { ResidentAuth } from '../api/types'
import { Icon, LogoMark } from './Icons'

interface Props {
  api: Api
  /** Why we ask, e.g. "Buat akun untuk mengikuti Bakso Mang Ujang." */
  reason?: string
  onDone: (auth: ResidentAuth) => void
  onCancel?: () => void
}

export function AuthForm({ api, reason, onDone, onCancel }: Props) {
  const [mode, setMode] = useState<'register' | 'login'>('register')
  const [nickname, setNickname] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const id = useId()

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const auth = mode === 'register' ? await api.register(nickname, password) : await api.login(nickname, password)
      onDone(auth)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Terjadi masalah. Coba lagi.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="panel" aria-labelledby={`${id}-title`}>
      <div className="hero">
        <LogoMark size={40} />
        <h2 id={`${id}-title`}>{mode === 'register' ? 'Buat akun' : 'Masuk'}</h2>
        {reason && <p>{reason}</p>}
      </div>
      <ul className="trust">
        <li>
          <Icon name="shield" size={14} />
          Tanpa email atau nomor telepon.
        </li>
        <li>
          <Icon name="check" size={14} />
          Tanpa komisi
        </li>
      </ul>
      <form onSubmit={submit} noValidate>
        <label htmlFor={`${id}-nick`}>Nama panggilan</label>
        <input
          id={`${id}-nick`}
          name="nickname"
          autoComplete="username"
          required
          minLength={3}
          maxLength={30}
          value={nickname}
          onChange={(e) => setNickname(e.target.value)}
        />
        <label htmlFor={`${id}-pw`}>Kata sandi</label>
        <input
          id={`${id}-pw`}
          name="password"
          type="password"
          autoComplete={mode === 'register' ? 'new-password' : 'current-password'}
          required
          minLength={6}
          aria-describedby={`${id}-pw-hint`}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <p id={`${id}-pw-hint`} className="hint">
          Minimal 6 karakter.
        </p>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        <div className="actions">
          <button type="submit" className="button button--primary" disabled={busy}>
            {mode === 'register' ? 'Buat akun' : 'Masuk'}
          </button>
          {onCancel && (
            <button type="button" className="button button--quiet" onClick={onCancel}>
              Batal
            </button>
          )}
        </div>
      </form>
      <p>
        {mode === 'register' ? 'Sudah punya akun? ' : 'Belum punya akun? '}
        <button
          type="button"
          className="link-button"
          onClick={() => {
            setMode(mode === 'register' ? 'login' : 'register')
            setError(null)
          }}
        >
          {mode === 'register' ? 'Masuk' : 'Buat akun'}
        </button>
      </p>
    </section>
  )
}
