import type { SVGProps } from 'react'

/** One stroke family (1.75, round caps) so every icon reads as the same set. All are decorative. */
const PATHS = {
  map: 'M9 4 3 6.5v13.5l6-2.5 6 2.5 6-2.5V4l-6 2.5L9 4zm0 0v13.5m6-11V20',
  heart: 'M12 20s-8-4.7-8-10.5A4.5 4.5 0 0 1 12 6.7a4.5 4.5 0 0 1 8 2.8C20 15.3 12 20 12 20z',
  bell: 'M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15L6 16zm4 5h4',
  user: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zm-8 8c1-4 4.5-5.5 8-5.5s7 1.5 8 5.5',
  locate: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2v3M12 19v3M2 12h3M19 12h3',
  close: 'M6 6l12 12M18 6 6 18',
  chevron: 'm9 6 6 6-6 6',
  /** Roaming vendor: heading somewhere. */
  roam: 'M3 11 21 3l-8 18-2-8-8-2z',
  /** Staying vendor: a fixed spot. */
  stay: 'M12 21s-7-5.6-7-11a7 7 0 0 1 14 0c0 5.4-7 11-7 11zm0-8.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z',
  shop: 'M4 9l1.5-5h13L20 9M4 9v11h16V9M4 9h16M9.5 20v-5h5v5',
  shield: 'M12 3 5 6v5c0 4.5 3 8 7 10 4-2 7-5.5 7-10V6l-7-3zm-3 9 2.2 2.2L15.5 10',
  clock: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zm0-14v5l3 2',
  moon: 'M20 14.5A8 8 0 0 1 9.5 4 8 8 0 1 0 20 14.5z',
  home: 'M4 11 12 4l8 7v9h-5v-6H9v6H4v-9z',
  logout: 'M10 4H5v16h5M16 8l4 4-4 4M20 12H9',
  check: 'm5 12.5 4.5 4.5L19 7.5',
  pin: 'M12 21s-7-5.6-7-11a7 7 0 0 1 14 0c0 5.4-7 11-7 11z',
} as const

export type IconName = keyof typeof PATHS

interface IconProps extends Omit<SVGProps<SVGSVGElement>, 'name'> {
  name: IconName
  size?: number
}

export function Icon({ name, size = 20, className, ...rest }: IconProps) {
  return (
    <svg
      className={className ? `icon ${className}` : 'icon'}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.75"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
      {...rest}
    >
      <path d={PATHS[name]} />
    </svg>
  )
}

/** Same glyph as the home-screen icon: a street cart with a striped awning. */
export function LogoMark({ size = 30 }: { size?: number }) {
  return (
    <svg className="logo" width={size} height={size} viewBox="0 0 32 32" aria-hidden="true" focusable="false">
      <rect width="32" height="32" rx="9" fill="#17408B" />
      <path d="M7 13.5 9 8h14l2 5.5H7z" fill="#F2B705" />
      <path
        d="M7 13.5c0 1.4 1.1 2.5 2.4 2.5s2.4-1.1 2.4-2.5c0 1.4 1.1 2.5 2.4 2.5s2.4-1.1 2.4-2.5c0 1.4 1.1 2.5 2.4 2.5s2.4-1.1 2.4-2.5H7z"
        fill="#fff"
      />
      <rect x="9" y="17" width="14" height="7" rx="1.5" fill="#fff" opacity=".92" />
      <circle cx="12" cy="26.5" r="1.8" fill="#C8321E" />
      <circle cx="20" cy="26.5" r="1.8" fill="#C8321E" />
    </svg>
  )
}

/** Empty-state illustration: a cart on a dotted route. */
export function CartIllustration() {
  return (
    <svg className="illustration" viewBox="0 0 160 110" aria-hidden="true" focusable="false">
      <ellipse cx="80" cy="98" rx="52" ry="6" fill="currentColor" opacity=".08" />
      <path d="M8 84c24-6 30-34 56-34s28 22 52 22 28-18 36-22" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeDasharray="1 7" opacity=".35" />
      <g transform="translate(46 22)">
        <path d="M6 22 12 4h44l6 18H6z" fill="#F2B705" />
        <path d="M6 22c0 4 3.2 7 7.2 7s7.200-3 7.200-7c0 4 3.200 7 7.200 7s7.200-3 7.200-7c0 4 3.200 7 7.200 7s7.200-3 7.200-7H6z" fill="#fff" stroke="currentColor" strokeOpacity=".12" />
        <rect x="10" y="32" width="48" height="24" rx="5" fill="#17408B" />
        <rect x="16" y="38" width="14" height="8" rx="2" fill="#fff" opacity=".9" />
        <circle cx="20" cy="62" r="6" fill="#C8321E" />
        <circle cx="48" cy="62" r="6" fill="#C8321E" />
        <circle cx="20" cy="62" r="2" fill="#fff" />
        <circle cx="48" cy="62" r="2" fill="#fff" />
      </g>
    </svg>
  )
}
