import { useId, useState, type FormEvent } from 'react'
import { CODE_PATTERN, normalizeCode } from '../lib/text'

export function CodeEntry({ onOpen }: { onOpen: (code: string) => void }) {
  const [value, setValue] = useState('')
  const [error, setError] = useState<string | null>(null)
  const id = useId()

  function submit(e: FormEvent) {
    e.preventDefault()
    const code = normalizeCode(value)
    if (!CODE_PATTERN.test(code)) {
      setError('Kode pedagang terdiri dari 6 huruf atau angka, misalnya DMBKS2.')
      return
    }
    setError(null)
    onOpen(code)
  }

  return (
    <form className="code-entry" onSubmit={submit} noValidate>
      <label htmlFor={`${id}-code`}>Punya kode pedagang?</label>
      <div className="inline-form">
        <input
          id={`${id}-code`}
          autoCapitalize="characters"
          autoComplete="off"
          spellCheck={false}
          maxLength={8}
          value={value}
          aria-describedby={error ? `${id}-err` : undefined}
          onChange={(e) => setValue(e.target.value)}
        />
        <button type="submit" className="button button--secondary">
          Buka
        </button>
      </div>
      {error && (
        <p id={`${id}-err`} className="error" role="alert">
          {error}
        </p>
      )}
    </form>
  )
}
