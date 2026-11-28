// Browser and platform detection. Kept pure (inputs are passed in) so every
// branch can be tested.

export interface Env {
  userAgent: string
  maxTouchPoints: number
  platform: string
  standaloneMedia: boolean // matchMedia('(display-mode: standalone)')
  navigatorStandalone: boolean | undefined // iOS Safari's navigator.standalone
  hasServiceWorker: boolean
  hasPushManager: boolean
  hasNotification: boolean
}

export function readEnv(): Env {
  const nav = navigator as Navigator & { standalone?: boolean }
  return {
    userAgent: nav.userAgent,
    maxTouchPoints: nav.maxTouchPoints ?? 0,
    platform: nav.platform ?? '',
    standaloneMedia: typeof window.matchMedia === 'function' && window.matchMedia('(display-mode: standalone)').matches,
    navigatorStandalone: nav.standalone,
    hasServiceWorker: 'serviceWorker' in nav,
    hasPushManager: 'PushManager' in window,
    hasNotification: 'Notification' in window,
  }
}

/** iPhone or iPad, including iPadOS that reports itself as a Mac. */
export function isIOS(env: Env): boolean {
  if (/iPhone|iPad|iPod/i.test(env.userAgent)) return true
  return env.platform === 'MacIntel' && env.maxTouchPoints > 1
}

export function isAndroid(env: Env): boolean {
  return /Android/i.test(env.userAgent)
}

/** Opened from the Home Screen as an installed app. */
export function isStandalone(env: Env): boolean {
  return env.standaloneMedia || env.navigatorStandalone === true
}

/** Major iOS version from the user agent, or null. */
export function iosVersion(env: Env): number | null {
  const m = /OS (\d+)[_.](\d+)/.exec(env.userAgent)
  return m ? Number(m[1]) + Number(m[2]) / 100 : null
}

const IN_APP_PATTERNS: [RegExp, string][] = [
  [/WhatsApp/i, 'WhatsApp'],
  [/Instagram/i, 'Instagram'],
  [/FBAN|FBAV|FB_IAB|FBIOS/i, 'Facebook'],
  [/\bLine\//i, 'LINE'],
  [/Telegram/i, 'Telegram'],
  [/TikTok|musical_ly|BytedanceWebview/i, 'TikTok'],
  [/Twitter/i, 'X'],
  [/Snapchat/i, 'Snapchat'],
]

/** Name of the chat or social app whose built-in browser is in use, or null. */
export function inAppBrowser(env: Env): string | null {
  for (const [re, name] of IN_APP_PATTERNS) if (re.test(env.userAgent)) return name
  // Generic Android WebView: "; wv)" in the user agent.
  if (isAndroid(env) && /; wv\)/.test(env.userAgent)) return 'aplikasi ini'
  return null
}

export type PushSupport =
  | { kind: 'supported' }
  | { kind: 'ios-needs-home-screen'; tooOld: boolean } // iOS Safari tab: push works only from the Home Screen (16.4+)
  | { kind: 'in-app-browser'; app: string }
  | { kind: 'unsupported' }

export function pushSupport(env: Env): PushSupport {
  const app = inAppBrowser(env)
  if (app) return { kind: 'in-app-browser', app }
  if (isIOS(env) && !isStandalone(env)) {
    const v = iosVersion(env)
    return { kind: 'ios-needs-home-screen', tooOld: v !== null && v < 16.04 }
  }
  if (env.hasServiceWorker && env.hasPushManager && env.hasNotification) return { kind: 'supported' }
  return { kind: 'unsupported' }
}
