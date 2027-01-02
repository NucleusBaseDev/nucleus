import type { EffectiveSetting, SettingLevel } from '../../data/settings'
import { useSettingsPlace } from './settingsPlace'

/** The levels of the open path by their own names, such as "Nucleus Dev". */
export function useLevelNames() {
  const { levels: { org, chosen } } = useSettingsPlace()
  const workspace = org?.workspaces.find((w) => w.id === chosen?.at.workspaceId)
  return (level: SettingLevel) => ({
    instance: 'Instance',
    org: org?.name ?? 'the organization',
    workspace: workspace?.name ?? 'the workspace',
    project: 'this project',
  })[level]
}

/** What a reset goes back to, for the help of a value that is set here: "Nucleus Dev uses 25 MB." */
export function useAbove() {
  const nameOf = useLevelNames()
  return (s: EffectiveSetting, describe: (value: unknown) => string) => {
    if (s.state !== 'overridden') return ''
    const value = describe(s.inherited)
    if (s.inheritedSource === 'default') return `The default is ${value}.`
    return `${s.inheritedSource === 'instance' ? 'The instance' : nameOf(s.inheritedSource)} uses ${value}.`
  }
}
