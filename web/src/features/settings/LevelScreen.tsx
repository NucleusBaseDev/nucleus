import type { ReactNode } from 'react'
import { settingsErrorCopy, useLevelSettings, type LevelSettings } from '../../data/settings'
import { LockIcon } from '../../ui/icons'
import { NotFound } from '../../ui/NotFound'
import { LevelHelp } from './LevelHelp'
import { LevelPicker } from './LevelPicker'
import { NotLoaded } from './NotLoaded'
import { SettingsScreen } from './SettingsScreen'
import { useOpenLevel, useSettingsPlace } from './settingsPlace'
import { choiceKey, type LevelChoice } from './useSettingLevels'
import settingsScreen from './settingsScreen.module.css'
import hint from '../../ui/hint.module.css'
import styles from './LevelScreen.module.css'

/**
 * A screen with the settings of one level (EXPERIENCE Settings level path;
 * FR-17..FR-19): the same for the instance, an organization, a workspace and a
 * project. The path chooses the level. Readers see it view-only.
 */
export function LevelScreen({ title, children }: {
  title: string
  children: (choice: LevelChoice, settings: LevelSettings) => ReactNode
}) {
  const { orgId, orgs, search, levels } = useSettingsPlace()
  const { openLevel, openOrg } = useOpenLevel()
  const { org, choices, chosen, loading, missing, retry } = levels
  if (missing) return <NotFound />

  let body
  if (loading) body = <p className={hint.quietNote}>Loading…</p>
  else if (retry) body = <NotLoaded what="Settings" onRetry={retry} />
  else if (!chosen) body = <p className={hint.quietNote}>{orgId ? 'There are no settings for you to view in this organization.' : 'Open Settings from an organization.'}</p>
  else body = <LevelBody key={choiceKey(chosen)} choice={chosen}>{children}</LevelBody>

  const path = !loading && !retry && chosen && (
    <div className={styles.pathRow}>
      <LevelPicker choices={choices} chosen={chosen} org={org} orgs={orgs} onChoose={openLevel} onChooseOrg={(next) => void openOrg(next)} />
      <LevelHelp />
    </div>
  )
  return (
    <div className={styles.levelSettings}>
      <SettingsScreen title={title} path={path} testId="level-settings">
        {org?.rootAccess && (chosen?.level ?? search.level) !== 'instance' && (
          <p className={styles.rootAccessNote} data-testid="root-access-note">
            The root user of this Nucleus instance can see and change everything in this organization, without appearing in its member list.
          </p>
        )}
        {body}
      </SettingsScreen>
    </div>
  )
}

function LevelBody({ choice, children }: { choice: LevelChoice; children: (choice: LevelChoice, settings: LevelSettings) => ReactNode }) {
  const settings = useLevelSettings(choice.at)
  if (settings.isPending) return <p className={hint.quietNote}>Loading…</p>
  if (settings.isError) return <p className={hint.quietNote}>{settingsErrorCopy(settings.error)}</p>
  return (
    <div data-testid="settings-body" data-level={choice.level}>
      {!settings.data.canEdit && (
        <p className={settingsScreen.viewOnly} data-testid="settings-viewonly">
          <LockIcon size={14} /> View only: only an admin of this level changes its settings.
        </p>
      )}
      {children(choice, settings.data)}
    </div>
  )
}
