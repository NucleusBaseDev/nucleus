import { LevelPicker } from './LevelPicker'
import { useOpenLevel, useSettingsPlace } from './settingsPlace'

/** The level path for a screen about what an organization or a workspace holds: it ends at the workspace. Nothing when the user can open neither. */
export function ContainerPicker() {
  const { orgs, levels } = useSettingsPlace()
  const { openLevel, openOrg } = useOpenLevel()
  const choices = levels.choices.filter((c) => c.level === 'org' || c.level === 'workspace')
  const at = levels.chosen?.at
  const chosen = choices.find((c) => (at?.workspaceId ? c.id === at.workspaceId : c.level === 'org'))
  if (!chosen) return null
  return <LevelPicker choices={choices} chosen={chosen} org={levels.org} orgs={orgs} onChoose={openLevel} onChooseOrg={(next) => void openOrg(next)} />
}
