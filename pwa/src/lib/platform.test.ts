import { describe, expect, it } from 'vitest'
import { inAppBrowser, iosVersion, isIOS, isStandalone, pushSupport, type Env } from './platform'

const UA = {
  iphoneSafari:
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1',
  iphoneOld:
    'Mozilla/5.0 (iPhone; CPU iPhone OS 15_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/15.6 Mobile/15E148 Safari/604.1',
  ipadOS: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15',
  androidChrome:
    'Mozilla/5.0 (Linux; Android 14; SM-A145F) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36',
  androidWebView:
    'Mozilla/5.0 (Linux; Android 13; Redmi 12; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/125.0.0.0 Mobile Safari/537.36',
  whatsappIOS:
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 WhatsApp/24.6.77',
  instagram:
    'Mozilla/5.0 (Linux; Android 14; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/126.0 Mobile Safari/537.36 Instagram 330.0.0.40.92 Android',
  facebook:
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 [FBAN/FBIOS;FBAV/460.0]',
  line: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Safari Line/14.3.0',
  desktopFirefox: 'Mozilla/5.0 (X11; Linux x86_64; rv:127.0) Gecko/20100101 Firefox/127.0',
}

function env(over: Partial<Env>): Env {
  return {
    userAgent: UA.androidChrome,
    maxTouchPoints: 5,
    platform: 'Linux armv8l',
    standaloneMedia: false,
    navigatorStandalone: undefined,
    hasServiceWorker: true,
    hasPushManager: true,
    hasNotification: true,
    ...over,
  }
}

describe('iOS and standalone detection', () => {
  it('detects iPhone and iPadOS', () => {
    expect(isIOS(env({ userAgent: UA.iphoneSafari, platform: 'iPhone' }))).toBe(true)
    expect(isIOS(env({ userAgent: UA.ipadOS, platform: 'MacIntel', maxTouchPoints: 5 }))).toBe(true)
    expect(isIOS(env({ userAgent: UA.ipadOS, platform: 'MacIntel', maxTouchPoints: 0 }))).toBe(false) // a real Mac
    expect(isIOS(env({}))).toBe(false)
  })

  it('detects standalone from media query or navigator.standalone', () => {
    expect(isStandalone(env({ standaloneMedia: true }))).toBe(true)
    expect(isStandalone(env({ navigatorStandalone: true }))).toBe(true)
    expect(isStandalone(env({}))).toBe(false)
  })

  it('reads the iOS version', () => {
    expect(iosVersion(env({ userAgent: UA.iphoneSafari }))).toBeCloseTo(17.04)
    expect(iosVersion(env({ userAgent: UA.desktopFirefox }))).toBeNull()
  })
})

describe('in-app browser detection', () => {
  it.each([
    [UA.whatsappIOS, 'WhatsApp'],
    [UA.instagram, 'Instagram'],
    [UA.facebook, 'Facebook'],
    [UA.line, 'LINE'],
    [UA.androidWebView, 'aplikasi ini'],
  ])('recognises %s', (ua, name) => {
    expect(inAppBrowser(env({ userAgent: ua }))).toBe(name)
  })

  it.each([UA.androidChrome, UA.iphoneSafari, UA.desktopFirefox])('leaves normal browsers alone: %s', (ua) => {
    expect(inAppBrowser(env({ userAgent: ua }))).toBeNull()
  })
})

describe('pushSupport', () => {
  it('Android Chrome supports push', () => {
    expect(pushSupport(env({}))).toEqual({ kind: 'supported' })
  })
  it('iPhone in a Safari tab must be added to the Home Screen', () => {
    expect(pushSupport(env({ userAgent: UA.iphoneSafari, platform: 'iPhone', hasPushManager: false }))).toEqual({
      kind: 'ios-needs-home-screen',
      tooOld: false,
    })
  })
  it('flags iOS older than 16.4', () => {
    expect(pushSupport(env({ userAgent: UA.iphoneOld, platform: 'iPhone' }))).toEqual({ kind: 'ios-needs-home-screen', tooOld: true })
  })
  it('iPhone opened from the Home Screen supports push', () => {
    expect(pushSupport(env({ userAgent: UA.iphoneSafari, platform: 'iPhone', navigatorStandalone: true }))).toEqual({ kind: 'supported' })
  })
  it('in-app browsers are reported first', () => {
    expect(pushSupport(env({ userAgent: UA.whatsappIOS, platform: 'iPhone' }))).toEqual({ kind: 'in-app-browser', app: 'WhatsApp' })
  })
  it('browsers without the Push API are unsupported', () => {
    expect(pushSupport(env({ userAgent: UA.desktopFirefox, hasPushManager: false }))).toEqual({ kind: 'unsupported' })
  })
})
