import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ConnectionBanner, InAppBrowserBanner } from './Banners'

describe('InAppBrowserBanner', () => {
  it('offers Chrome on Android and copies the link', async () => {
    const user = userEvent.setup()
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    render(<InAppBrowserBanner app="WhatsApp" url="https://kakilima.example/p/DMBKS2" android />)
    expect(screen.getByText(/di dalam WhatsApp/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Buka di Chrome' })).toHaveAttribute(
      'href',
      'intent://kakilima.example/p/DMBKS2#Intent;scheme=https;package=com.android.chrome;end',
    )
    await user.click(screen.getByRole('button', { name: 'Salin tautan' }))
    expect(writeText).toHaveBeenCalledWith('https://kakilima.example/p/DMBKS2')
    expect(screen.getByText('Tautan tersalin. Tempel di peramban.')).toBeInTheDocument()
  })

  it('falls back to a selectable field when the clipboard is blocked', async () => {
    const user = userEvent.setup()
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: vi.fn().mockRejectedValue(new Error('no')) } })
    render(<InAppBrowserBanner app="Instagram" url="https://kakilima.example/" android={false} />)
    expect(screen.queryByRole('link', { name: 'Buka di Chrome' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Salin tautan' }))
    expect(screen.getByRole('textbox', { name: 'Tautan halaman' })).toHaveValue('https://kakilima.example/')
  })
})

describe('ConnectionBanner', () => {
  it('stays hidden when connected', () => {
    const { container } = render(<ConnectionBanner status={{ kind: 'ok' }} onRetry={() => {}} />)
    expect(container).toBeEmptyDOMElement()
  })
  it('offers a retry while reconnecting', async () => {
    const onRetry = vi.fn()
    render(<ConnectionBanner status={{ kind: 'retrying', attempt: 2 }} onRetry={onRetry} />)
    await userEvent.click(screen.getByRole('button', { name: 'Coba lagi' }))
    expect(onRetry).toHaveBeenCalled()
  })
})
