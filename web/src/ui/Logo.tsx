import { useId } from 'react'
import './logo.css'

/** The Core N is shared by the stand-alone mark and every SVG lockup. */
function LogoGlyph() {
  const id = useId().replace(/[^a-zA-Z0-9_-]/g, '')
  const gradient = `logo-g-${id}`
  const mask = `logo-m-${id}`
  return (
    <>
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
    </>
  )
}

/** Stand-alone Core N mark on the canonical 48-unit grid. */
export function Logo({ size = 22, label, className }: { size?: number; label?: string; className?: string }) {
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
      <LogoGlyph />
    </svg>
  )
}

type LockupVariant = 'standard' | 'login' | 'loader'

/**
 * One accessible vector containing the mark and wordmark. The wordmark width
 * matches the established title face at each size; textLength keeps the entire
 * word inside its viewBox with system-font fallbacks on different platforms.
 */
export function Lockup({ size = 22, variant = 'standard', className, decorative = false }: {
  size?: number
  variant?: LockupVariant
  className?: string
  decorative?: boolean
}) {
  const gap = variant === 'login' ? 13 : variant === 'loader' ? 12 : size * 0.4
  const textWidth = variant === 'login' ? 104 : variant === 'loader' ? 135 : 72
  const width = size + gap + textWidth
  return (
    <svg
      className={['logo', 'lockup', `lockup-${variant}`, className].filter(Boolean).join(' ')}
      width={width}
      height={size}
      viewBox={`0 0 ${width} ${size}`}
      {...(decorative ? { 'aria-hidden': true } : { role: 'img', 'aria-label': 'Nucleus' })}
      focusable="false"
      data-testid="logo-mark"
    >
      <g transform={`scale(${size / 48})`}><LogoGlyph /></g>
      <text className="wordmark" x={size + gap} y={size / 2} dominantBaseline="central" textLength={textWidth} lengthAdjust="spacing">NUCLEUS</text>
    </svg>
  )
}
