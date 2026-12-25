import { useId } from 'react'
import { classes } from './classes'
import { WORDMARK_ADVANCE, WORDMARK_EM, WORDMARK_GLYPHS, WORDMARK_HEIGHT } from './wordmark'
import styles from './Logo.module.css'

/** The Core N is shared by the stand-alone mark and every SVG lockup. */
function LogoGlyph() {
  const id = useId().replace(/[^a-zA-Z0-9_-]/g, '')
  const gradient = `logo-g-${id}`
  const mask = `logo-m-${id}`
  return (
    <>
      <defs>
        <linearGradient id={gradient} gradientUnits="userSpaceOnUse" x1="6" y1="4" x2="42" y2="44">
          <stop className={styles.stopStart} offset="0" />
          <stop className={styles.stopMid} offset=".5" />
          <stop className={styles.stopEnd} offset="1" />
        </linearGradient>
        <mask id={mask} maskUnits="userSpaceOnUse" x="0" y="0" width="48" height="48">
          <rect width="48" height="48" className={styles.maskKeep} />
          <circle cx="24" cy="24" r="8.4" className={styles.maskGap} />
        </mask>
      </defs>
      <g className={styles.logoBody}>
        <g mask={`url(#${mask})`}>
          <path className={styles.letterN} data-testid="logo-n" stroke={`url(#${gradient})`} strokeWidth="7.5" d="M13 37V11l22 26V11" />
        </g>
        <circle className={styles.halo} data-logo-part="halo" data-testid="logo-halo" cx="24" cy="24" r="7.6" />
        <circle className={styles.core} data-logo-part="core" data-testid="logo-core" cx="24" cy="24" r="4.8" />
      </g>
    </>
  )
}

/** Stand-alone Core N mark on the canonical 48-unit grid. */
export function Logo({ size = 22, label, className }: { size?: number; label?: string; className?: string }) {
  return (
    <svg
      className={classes(styles.logo, className)}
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
 * One accessible vector containing the mark and outlined wordmark. The paths
 * are independent of installed fonts and keep their established proportions.
 */
export function Lockup({ size = 22, variant = 'standard', className, decorative = false }: {
  size?: number
  variant?: LockupVariant
  className?: string
  decorative?: boolean
}) {
  // The standard wordmark keeps its 22px-mark proportions at any size (13.5px type, 72px wide).
  const k = size / 22
  const gap = variant === 'login' ? 13 : variant === 'loader' ? 12 : size * 0.4
  const textWidth = variant === 'login' ? 104 : variant === 'loader' ? 135 : 72 * k
  const fontSize = variant === 'login' ? 19 : variant === 'loader' ? 24 : 13.5 * k
  const width = size + gap + textWidth
  const scale = fontSize / WORDMARK_EM
  const tracking = (textWidth / scale - WORDMARK_ADVANCE) / (WORDMARK_GLYPHS.length - 1)
  const wordmarkY = (size - WORDMARK_HEIGHT * scale) / 2
  return (
    <svg
      className={classes(styles.logo, className)}
      width={width}
      height={size}
      viewBox={`0 0 ${width} ${size}`}
      {...(decorative ? { 'aria-hidden': true } : { role: 'img', 'aria-label': 'Nucleus' })}
      focusable="false"
      data-testid="logo-mark"
    >
      <g transform={`scale(${size / 48})`}><LogoGlyph /></g>
      <g className={styles.wordmark} data-testid="wordmark" transform={`translate(${size + gap} ${wordmarkY}) scale(${scale})`}>
        {WORDMARK_GLYPHS.map((glyph, index) => (
          <path key={index} d={glyph.path} transform={`translate(${glyph.origin + index * tracking} 0)`} />
        ))}
      </g>
    </svg>
  )
}

/** The decorative login wordmark scales to the Plan–Know row's width. */
export function LoginWordmark() {
  const gradient = useId().replace(/[^a-zA-Z0-9_-]/g, '')
  // Tight ink bounds of the first and last outlines, with the login tracking.
  const tracking = -0.045 * WORDMARK_EM
  const left = 80
  const right = 64
  const width = WORDMARK_ADVANCE - left - right + tracking * (WORDMARK_GLYPHS.length - 1)
  return (
    <svg viewBox={`${left} 0 ${width} ${WORDMARK_HEIGHT}`} aria-hidden="true" focusable="false">
      <defs>
        <linearGradient id={gradient} x1="0%" y1="0%" x2="0%" y2="100%">
          <stop offset="0%" stopColor="var(--login-giant-start)" />
          <stop offset="55%" stopColor="var(--login-giant-mid)" />
          <stop offset="100%" stopColor="var(--login-giant-end)" />
        </linearGradient>
      </defs>
      <g fill={`url(#${gradient})`}>
        {WORDMARK_GLYPHS.map((glyph, index) => (
          <path key={index} d={glyph.path} transform={`translate(${glyph.origin + index * tracking} 0)`} />
        ))}
      </g>
    </svg>
  )
}
