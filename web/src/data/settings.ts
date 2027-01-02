// The settings cascade (AD-6, FR-17..FR-19): every level's settings,
// resolved by the server with their provenance, and the three commands that
// change one level's value.

import { useContext } from 'react'
import { SafeModeContext } from './preferences'
import { queryOptions, useQuery, type QueryClient } from '@tanstack/react-query'
import type { EffectiveSetting, LevelSettings, SettingLevel } from './api.gen'
import { ApiError, command, getJSON } from './client'

export type { EffectiveSetting, LevelSettings, SettingLevel, SettingState, TemplateStatus, TemplateType } from './api.gen'

/** Where settings are read: nothing for the instance, else the organization and maybe a workspace or project. */
export type SettingsAt = { orgId?: string; workspaceId?: string; projectId?: string }

/**
 * Which level the settings area is about, in the address of every settings
 * screen: ?org=<id>&level=instance|org|workspace|project&id=<workspace or project id>.
 */
export type SettingsSearch = { org?: string; level?: SettingLevel; id?: string }

/** Reads it from an address; unknown values are dropped. */
export const validateSettingsSearch = (s: Record<string, unknown>): SettingsSearch => ({
  ...(typeof s.org === 'string' ? { org: s.org } : {}),
  ...(s.level === 'instance' || s.level === 'org' || s.level === 'workspace' || s.level === 'project' ? { level: s.level } : {}),
  ...(typeof s.id === 'string' ? { id: s.id } : {}),
})

/** A link into the settings area from a workspace: its rail stays there. */
export const settingsFrom = (orgId: string, workspaceId: string): SettingsSearch => ({ org: orgId, level: 'workspace', id: workspaceId })

export function settingsPath(at: SettingsAt) {
  const q = new URLSearchParams()
  if (at.orgId) q.set('orgId', at.orgId)
  if (at.workspaceId) q.set('workspaceId', at.workspaceId)
  if (at.projectId) q.set('projectId', at.projectId)
  const s = q.toString()
  return `/api/v1/settings${s ? `?${s}` : ''}`
}

export const settingsKey = (at: SettingsAt) => ['settings', at.orgId ?? '', at.workspaceId ?? '', at.projectId ?? '']

export const settingsQuery = (at: SettingsAt) =>
  queryOptions({
    queryKey: settingsKey(at),
    queryFn: ({ signal }) => getJSON<LevelSettings>(settingsPath(at), signal),
    staleTime: 10_000,
    retry: (n, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && n < 1,
  })

export const useLevelSettings = (at: SettingsAt, enabled = true) => useQuery({ ...settingsQuery(at), enabled })

/** Standalone signed-in screens need only the theme, without access to all instance settings. */
export function useThemeValue(at?: SettingsAt) {
  // Org settings writes have no item in the live outbox. Also refresh
  // visible screens after another administrator or MCP changes the theme.
  const refetchInterval = 60_000
  const level = useQuery({ ...settingsQuery(at ?? {}), enabled: !!at, refetchInterval })
  const instance = useQuery({
    queryKey: ['settings', 'instance-theme'],
    queryFn: ({ signal }) => getJSON<EffectiveSetting>('/api/v1/theme', signal),
    enabled: !at,
    refetchInterval,
    retry: false,
  })
  if (useContext(SafeModeContext).suppress) return undefined
  return at
    ? level.isSuccess && level.data.settings.find((s) => s.key === 'theme')?.value
    : instance.isSuccess && instance.data.value
}

/** The level and container a settings command changes. */
export function settingTarget(at: SettingsAt, key: string) {
  if (at.projectId) return { orgId: at.orgId, level: 'project', scopeId: at.projectId, key }
  if (at.workspaceId) return { orgId: at.orgId, level: 'workspace', scopeId: at.workspaceId, key }
  if (at.orgId) return { orgId: at.orgId, level: 'org', key }
  return { level: 'instance', key }
}

async function run(qc: QueryClient, at: SettingsAt, name: string, payload: object) {
  try {
    const { result } = await command<EffectiveSetting>(name, payload)
    // Shown at once: the reads below take a moment.
    qc.setQueryData<LevelSettings>(settingsKey(at), (old) => old && { ...old, settings: old.settings.map((s) => (s.key === result.key ? result : s)) })
    return result
  } finally {
    // Every level below may resolve differently now, and the KB switch
    // changes what the organization shows.
    void qc.invalidateQueries({ queryKey: ['settings'] })
    if (at.orgId) void qc.invalidateQueries({ queryKey: ['org', at.orgId] })
    else void qc.invalidateQueries({ queryKey: ['org'] })
  }
}

/** settings.Set: the level's own value. */
export const setSetting = (qc: QueryClient, at: SettingsAt, key: string, value: unknown) =>
  run(qc, at, 'settings.Set', { ...settingTarget(at, key), value })

/** settings.Clear: revert to inherited (drops the level's lock too). */
export const clearSetting = (qc: QueryClient, at: SettingsAt, key: string) => run(qc, at, 'settings.Clear', settingTarget(at, key))

/** settings.Lock: lock for every level below, or unlock. */
export const lockSetting = (qc: QueryClient, at: SettingsAt, key: string, locked: boolean) =>
  run(qc, at, 'settings.Lock', { ...settingTarget(at, key), locked })

export const levelName: Record<SettingLevel | 'default', string> = {
  instance: 'Instance',
  org: 'Organization',
  workspace: 'Workspace',
  project: 'Project',
  default: 'Default',
}

/** The user-facing copy of a refused settings command. */
export function settingsErrorCopy(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === 'locked') return 'A level above locked this setting. Reload to see its value.'
    if (err.code === 'forbidden' || err.code === 'not_found') return 'You can’t change settings here.'
    if (err.code === 'validation') return err.message ? `Not saved: ${err.message}.` : 'Not saved: check the value.'
    if (err.code === 'unavailable') return 'Couldn’t reach Nucleus. Try again.'
  }
  return 'Couldn’t save the setting. Try again.'
}

