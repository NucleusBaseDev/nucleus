import { useId } from 'react'
import './logo.css'

/**
 * Core N mark (DESIGN components.logo-mark; geometry from option N3 in
 * mockups/logo-n-options.html). 48u grid: one rounded 7.5u stroke N whose
 * diagonal is masked out inside r 8.4u at the center, holding a 4.8u core dot
 * on a 7.6u halo. Colors come from the --logo-* tokens, so the one gradient
 * follows the theme. Glows are in mark units and scale with size.
 */
export function Logo({ size = 22, label, className }: { size?: number; label?: string; className?: string }) {
  const id = useId().replace(/[^a-zA-Z0-9_-]/g, '')
  const gradient = `logo-g-${id}`
  const mask = `logo-m-${id}`
  return (
    <svg
      className={className ? `logo ${className}` : 'logo'}
      width={size}
      height={size}
      viewBox="0 0 48 48"
      {...(label ? { role: 'img', 'aria-label': label } : { 'aria-hidden': true })}
      focusable="false"
      data-testid="logo-mark"
    >
      <defs>
        <linearGradient id={gradient} gradientUnits="userSpaceOnUse" x1="6" y1="4" x2="42" y2="44">
          <stop className="logo-stop-start" offset="0" />
          <stop className="logo-stop-mid" offset=".5" />
          <stop className="logo-stop-end" offset="1" />
        </linearGradient>
        <mask id={mask} maskUnits="userSpaceOnUse" x="0" y="0" width="48" height="48">
          <rect width="48" height="48" className="logo-mask-keep" />
          <circle cx="24" cy="24" r="8.4" className="logo-mask-gap" />
        </mask>
      </defs>
      <g className="logo-body">
        <g mask={`url(#${mask})`}>
          <path className="logo-n" stroke={`url(#${gradient})`} strokeWidth="7.5" d="M13 37V11l22 26V11" />
        </g>
        <circle className="logo-halo" cx="24" cy="24" r="7.6" />
        <circle className="logo-core" cx="24" cy="24" r="4.8" />
      </g>
    </svg>
  )
}

/**
 * Mark + NUCLEUS wordmark (typography.wordmark), 0.4 x mark size apart
 * (logo-mark.clear-space). The 0.25 x mark size (at least 4px) empty zone
 * around the lockup is a minimum the container keeps (the box padding does),
 * so the lockup itself sits flush with the content edge. The text stays
 * "Nucleus" for assistive tech; CSS sets it uppercase.
 */
export function Lockup({ size = 22 }: { size?: number }) {
  return (
    <span className="lockup" style={{ gap: size * 0.4 }}>
      <Logo size={size} />
      <span className="wordmark">Nucleus</span>
    </span>
  )
}
