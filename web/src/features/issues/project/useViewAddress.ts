import { useNavigate } from '@tanstack/react-router'
import { useEffect, useLayoutEffect, useMemo } from 'react'
import type { ProjectRow } from '../../../data/issues'
import { searchOfView, type ListView, type ViewSearch } from '../../../data/issueView'
import { rememberedView, rememberView } from '../route'

/**
 * Keeps the view in the address and remembers it for the project. `asked` is
 * the view the address (`search`) names, `view` the one shown for it.
 * `setView` changes it; `listView` is the shown one as search params.
 */
export function useViewAddress({ orgId, project, search, asked, view }: { orgId: string; project: ProjectRow; search: ViewSearch; asked: ListView; view: ListView }) {
  const navigate = useNavigate()
  const searchKey = JSON.stringify(search)
  const setView = (next: ListView) => {
    const s = searchOfView(next)
    rememberView(orgId, project.id, s)
    void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: s, replace: true })
  }
  // Opened with no view in the address: the one last used on this project.
  useLayoutEffect(() => {
    if (Object.keys(search).length) return
    const r = rememberedView(orgId, project.id)
    if (Object.keys(r).length) void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: r, replace: true })
    // Only on arrival.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project.id])
  const listView = useMemo(() => searchOfView(view), [view])
  // A view naming statuses, labels or people the project no longer has: the cleaned one replaces it, in the address and in memory.
  useEffect(() => {
    if (view !== asked && JSON.stringify(listView) !== searchKey) setView(view)
    // setView is remade each render; the view decides.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view, asked, listView, searchKey])
  return { setView, listView }
}
