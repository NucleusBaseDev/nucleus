import { SafeModeContext } from '../data/preferences'
import { useContext, useState, type CSSProperties } from 'react'
import { useLevelSettings, type SettingsAt } from '../data/settings'
import { paletteOf } from './paletteOf'
import styles from './ContextLogo.module.css'

/** The tile of the open workspace or project: its logo, else its initial on its palette color (`id` picks it; without one, the accent). */
export function ContextLogo({ id, name, logo }: { id?: string; name: string; logo?: unknown }) {
  const [failed, setFailed] = useState<string>()
  return (
    <span className={styles.contextLogo} data-context-logo="" data-testid="context-logo" role="img" aria-label={name} title={name} style={id ? ({ '--tile': `var(--palette-${paletteOf(id)})` } as CSSProperties) : undefined}>
      {typeof logo === 'string' && logo && logo !== failed ? (
        <img src={`/api/v1/theme-assets/${encodeURIComponent(logo)}`} alt="" onError={() => setFailed(logo)} />
      ) : (
        [...name.trim()][0]?.toUpperCase() ?? '?'
      )}
    </span>
  )
}

export function HeaderLogo({ at, name }: { at: SettingsAt; name: string }) {
  const settings = useLevelSettings(at)
  const logo = !useContext(SafeModeContext).suppress && settings.isSuccess && settings.data.settings.find((s) => s.key === 'logo')?.value
  return <ContextLogo id={at.projectId ?? at.workspaceId} name={name} logo={logo} />
}
