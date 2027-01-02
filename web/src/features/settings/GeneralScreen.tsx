import type { LevelSettings } from '../../data/settings'
import { Branding } from './Branding'
import { LevelScreen } from './LevelScreen'
import { SettingRow } from './SettingRow'
import { DeleteContainer } from './TrashSettings'
import type { LevelChoice } from './useSettingLevels'
import hint from '../../ui/hint.module.css'
import styles from './LevelScreen.module.css'

/** Settings › General: a level's name and logo, what it switches on and off, and deleting it. */
export function GeneralScreen() {
  return <LevelScreen title="General">{(choice, settings) => <General choice={choice} settings={settings} />}</LevelScreen>
}

const GENERAL = ['bool', 'days', 'megabytes']

function General({ choice, settings: { settings, canEdit } }: { choice: LevelChoice; settings: LevelSettings }) {
  const general = settings.filter((s) => GENERAL.includes(s.type))
  const logo = settings.find((s) => s.key === 'logo')
  const deletable = canEdit && choice.level !== 'instance'
  return (
    <>
      {!general.length && !logo && !deletable && (
        <p className={hint.quietNote} data-testid="settings-empty">
          No settings can be set at this level yet.
        </p>
      )}
      {(logo || general.length > 0) && (
        <ul className={styles.settingList}>
          {logo && <Branding at={choice.at} name={choice.name} logo={logo} canEdit={canEdit && logo.settable} />}
          {general.map((s) => (
            <SettingRow key={s.key} s={s} choice={choice} canEdit={canEdit} />
          ))}
        </ul>
      )}
      {deletable && choice.level !== 'instance' && choice.at.orgId && (
        <DeleteContainer level={choice.level} orgId={choice.at.orgId} id={choice.id} name={choice.name} workspaceId={choice.at.workspaceId} />
      )}
    </>
  )
}
