export interface Route {
  profile: string | null
  vendor: string | null
}

/** Reads /p/<code> (public vendor profile) and ?v=<code> (selected vendor). */
export function parseRoute(pathname: string, search: string): Route {
  const m = /^\/p\/([A-Za-z0-9]{6})\/?$/.exec(pathname)
  const v = new URLSearchParams(search).get('v')
  return { profile: m ? m[1].toUpperCase() : null, vendor: v && /^[A-Za-z0-9]{6}$/.test(v) ? v.toUpperCase() : null }
}
