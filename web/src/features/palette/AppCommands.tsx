import { useNavigate } from '@tanstack/react-router'
import { useEffect } from 'react'
import { atLeast, roleFor, useAccess, useCan } from '../../data/access'
import { useOrgProjects } from '../../data/issuesHooks'
import { useKbTree } from '../../data/kbHooks'
import { useSingleKeysOn } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { IS_MAC } from '../../ui/commands/catalog'
import { setSingleKeyShortcuts, useCommands, useDynamicCommands } from '../../ui/commands/registry'
import { requestHeadingFocus } from '../../ui/focus'
import { requestQuickAdd, useCurrentPrefix } from '../issues/route'
import { useKbActions, useKbContext } from '../kb/context'
import { setSurface, useSurface } from './state'

/** Whether a modal surface other than the palette is open (a confirmation, a sheet): ⌘K waits for it. */
const otherModalOpen = () => !!document.querySelector('[role="dialog"][aria-modal="true"]:not([data-testid="palette"]), [role="alertdialog"]')

/**
 * The organization-wide commands (FR-54): New page, New issue, Switch to a
 * workspace, Open settings, Show shortcuts; and ⌘K / Ctrl-K, which opens the
 * palette from anywhere, the editor and fields included, and closes it again.
 */
export function AppCommands() {
  const { orgId, org, ws } = useKbContext()
  const navigate = useNavigate()
  const surface = useSurface()

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.isComposing || e.altKey || e.shiftKey || e.key.toLowerCase() !== 'k' || !(IS_MAC ? e.metaKey : e.ctrlKey)) return
      if (surface !== 'palette' && otherModalOpen()) return
      e.preventDefault()
      e.stopPropagation()
      setSurface(surface === 'palette' ? null : 'palette')
    }
    // Capture: before the editor or a field acts on the key, and Firefox's own Ctrl-K.
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [surface])

  // The user's Single-key shortcuts switch (FEN-80); on until read, and when it can't be read.
  const singleKeys = useSingleKeysOn()
  useEffect(() => setSingleKeyShortcuts(singleKeys), [singleKeys])

  // New page: in this workspace's Home, for its editors.
  const kbScope = { workspaceId: ws.id, kbId: ws.kbId }
  const canWritePages = useCan(orgId, kbScope) && ws.kbEnabled
  const { model } = useKbTree(orgId, canWritePages ? ws.id : undefined)
  const kb = useKbActions(model)

  // New issue: the open project's quick add, else the first project here the user can edit.
  const root = !!useSession().data?.user?.root
  const access = useAccess(root ? undefined : orgId)
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const prefix = useCurrentPrefix()
  const can = (min: 'editor' | 'read_only', scope: Parameters<typeof roleFor>[1]) => root || (!!access.data && atLeast(roleFor(access.data, scope), min))
  const editable = projects.filter((p) => can('editor', { workspaceId: p.workspaceId, projectId: p.id }))
  const target = editable.find((p) => p.keyPrefix === prefix) ?? editable.find((p) => p.workspaceId === ws.id) ?? editable[0]

  // Open settings: the most specific level the user can read here, else their own Accessibility settings.
  const here = prefix ? projects.find((p) => p.keyPrefix === prefix && p.workspaceId === ws.id) : undefined
  const level =
    here && can('read_only', { workspaceId: ws.id, projectId: here.id })
      ? ({ level: 'project', id: here.id } as const)
      : can('read_only', { workspaceId: ws.id })
        ? ({ level: 'workspace', id: ws.id } as const)
        : can('read_only', {})
          ? ({ level: 'org' } as const)
          : undefined

  useCommands({
    'shortcuts.show': () => setSurface('shortcuts'),
    'page.new': canWritePages && !!model && (() => kb.newPage(model!.homeId)),
    'issue.new':
      !!target &&
      (() => {
        requestQuickAdd(target.id)
        if (target.keyPrefix !== prefix || /\/issue\//.test(window.location.pathname))
          void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: target.keyPrefix } })
      }),
    'settings.open': () => {
      requestHeadingFocus()
      if (level) void navigate({ to: '/settings/level', search: { org: orgId, ...level } })
      else void navigate({ to: '/settings/accessibility', search: { org: orgId } })
    },
  })

  useDynamicCommands(
    org.workspaces
      .filter((w) => w.id !== ws.id)
      .map((w) => ({
        id: `workspace:${w.id}`,
        title: `Switch to ${w.name}`,
        group: 'Navigation' as const,
        run: () => {
          requestHeadingFocus()
          void navigate({ to: '/o/$orgId/w/$wsId', params: { orgId, wsId: w.id } })
        },
      })),
  )
  return null
}
