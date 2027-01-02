import { useContext, useId } from 'react'
import { SafeModeContext, usePersonalAppearance, useUpdateAppearance } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { SAFE_MODE_NOTE } from '../../ui/AccountAppearance'
import { CheckIcon } from '../../ui/icons'
import { RadioTiles } from '../../ui/RadioTiles'
import { Segmented } from '../../ui/Segmented'
import { Switch } from '../../ui/Switch'
import { OPTIONS } from '../../ui/themeOptions'
import { useIsPhone } from '../../ui/useIsPhone'
import { SettingsScreen } from './SettingsScreen'
import settingsScreen from './settingsScreen.module.css'
import styles from './AppearanceScreen.module.css'

const SEGMENTS = OPTIONS.map(({ value, label, Icon }) => ({ value, label, icon: <Icon size={16} /> }))

/** Settings › Appearance (FR-76, FR-77): light, dark or as the device, and Safe mode. Both follow the account. */
export function AppearanceScreen() {
  const phone = useIsPhone()
  const choice = usePersonalAppearance()
  const update = useUpdateAppearance(useSession().data?.user?.id)
  const safe = useContext(SafeModeContext)
  const id = useId()
  return (
    <SettingsScreen title="Appearance" lead="How Nucleus looks for you, on every device." testId="appearance-screen">
      {phone ? (
        <RadioTiles label="Appearance" tileClassName={styles.choice} value={choice} onChange={(appearance) => update.mutate({ appearance })}
          tiles={OPTIONS.map(({ value, label, Icon }) => ({
            value,
            content: <><Icon size={16} /><span className={styles.name}>{label}</span>{choice === value && <CheckIcon size={16} />}</>,
          }))} />
      ) : (
        <Segmented label="Appearance" value={choice} segments={SEGMENTS} onChange={(appearance) => update.mutate({ appearance })} />
      )}
      <div className={settingsScreen.settingsSection}>
        <Switch checked={safe.enabled} onChange={safe.toggle} aria-describedby={id}>Safe mode</Switch>
        <p className={settingsScreen.sectionHelp} id={id}>{SAFE_MODE_NOTE}.</p>
      </div>
    </SettingsScreen>
  )
}
