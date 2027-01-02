import { useNavigate } from '@tanstack/react-router'
import { useAccess } from '../../data/access'
import { useOrg, useSession } from '../../data/queries'
import { settingsGroups, type SettingsEntry } from '../../data/settingsEntries'
import { useCommands, useDynamicCommands } from '../../ui/commands/registry'
import { requestHeadingFocus } from '../../ui/focus'
import { useInSettings, useSettingsHere } from '../../ui/useSettingsHere'

/** Open settings, and each settings screen the user may open, by its name. */
export function SettingsCommands({ orgId, workspaceId }: { orgId: string; workspaceId?: string }) {
  const user = useSession().data?.user
  const org = useOrg(orgId).data
  const access = useAccess(user?.root || !orgId ? undefined : orgId).data
  const { here, projects } = useSettingsHere(orgId, workspaceId)
  const replace = useInSettings()
  const navigate = useNavigate()
  const open = ({ to, search }: { to: SettingsEntry['to'] | '/settings'; search: SettingsEntry['search'] }) => {
    requestHeadingFocus()
    void navigate({ to, search, replace })
  }
  useCommands({ 'settings.open': !!user && (() => open({ to: '/settings', search: here })) })
  const entries = user ? settingsGroups({ user, org, access, projects, here }).flatMap((g) => g.entries) : []
  useDynamicCommands(entries.map((e) => ({
    id: `settings:${e.to}`,
    title: `Settings: ${e.label}`,
    group: 'Anywhere' as const,
    whenTyped: true,
    run: () => open(e),
  })))
  return null
}
