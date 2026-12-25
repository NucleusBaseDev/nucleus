import { SafeModeContext } from '../data/preferences'
import { useContext, useState } from 'react'
import { useLevelSettings, type SettingsAt } from '../data/settings'
import styles from './ContextLogo.module.css'

export function ContextLogo({ name, logo }: { name: string; logo?: unknown }) {
  const [failed, setFailed] = useState<string>()
  return (
    <span className={styles.contextLogo} data-context-logo="" data-testid="context-logo" role="img" aria-label={name} title={name}>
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
  return <ContextLogo name={name} logo={logo} />
}
