import { useQueryClient, type Query, type QueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import type { LiveChange } from './api.gen'
import { tabId } from './client'
import { observeEpoch } from './epoch'
import type { IssueRef } from './issues'
import type { KbData } from './kb'
import { TODAY_SCREEN } from './today'

export type { LiveChange } from './api.gen'

// All reads still go through their normal, authorized query functions. Those
// functions seed shared rows and reapply optimistic writes for each list.
function affected({ queryKey: key, state: { data }, observers }: Query, orgId: string, change: LiveChange) {
  const [area, org, view, id] = key
  const { kind, workspaceId, fields = [] } = change
  const onScreen = observers.some((o) => o.options.meta?.[TODAY_SCREEN])
  // A version never changes. Reading a gone one again would clear its notice
  // each time anyone changes a workspace. Access can change.
  if (area === 'history' && key[4] === 'version' && kind !== 'access_changed' && kind !== 'resync') return false
  if (kind === 'initial_sync') {
    return org === orgId && (area === 'kb' && view === 'pageContent' || area === 'issues' && view === 'issueKey')
  }
  if (kind === 'access_changed' || kind === 'instance_changed' || kind === 'resync' || kind === 'workspace' || kind === 'org') {
    return org === orgId || area === 'orgs' || area === 'session' || area === 'settings'
  }
  if (org !== orgId) return false
  if (area === 'activity') return !workspaceId || view === workspaceId
  if (area === 'search') return true
  if (area === 'trash') return fields.includes('trash')
  if (area === 'history') return view === kind && id === change.id
  if (area === 'links') return view === 'titles'
    ? fields.some((field) => ['title', 'name', 'folder', 'parent', 'trash'].includes(field))
    : kind === 'page' || kind === 'issue'
  if (area === 'kb') {
    if (kind !== 'page' && kind !== 'folder') return false
    if (view === 'tree') return (!workspaceId || id === workspaceId) && (!fields.length || !fields.every((field) => field === 'content'))
    // A page's AI note follows the tags of the folders above it.
    return view === 'pageContent' && (id === change.id || kind === 'folder' && fields.some((field) => ['trash', 'tag', 'folder'].includes(field)))
  }
  // Pages show in one group of Today, and only on its screen: the number on Today doesn't count them.
  if (area === 'today') return (kind !== 'folder' || fields.includes('trash')) && (kind === 'issue' || kind === 'project' || onScreen) && (!view || !workspaceId || view === workspaceId)
  if (kind !== 'issue' && kind !== 'project') return false
  if (area === 'timeline') return kind === 'issue' && view === change.id
  if (area !== 'issues') return false
  // A project's row holds its open count: a status, the trash or a new issue (named by its title) changes that.
  if (view === 'projects') return (!workspaceId || id === workspaceId)
    && (kind === 'project' || !fields.length || fields.some((field) => ['status', 'title', 'trash'].includes(field)))
  if (view === 'catalog') return kind === 'project' && id === change.id
  if (view === 'issueList' || view === 'issueOverview') return id === change.oldContainer?.id || id === change.newContainer?.id
  if (view !== 'issueKey' || !data) return false
  const issue = data as IssueRef
  return kind === 'project'
    ? issue.projectId === change.id
    : issue.id === change.id || issue.parent?.id === change.id || !!issue.subIssues?.some((child) => child.id === change.id)
}

export async function refreshLive(qc: QueryClient, orgId: string, batch: LiveChange[], kb?: KbData) {
  const changes = batch.filter((e) => e.originTab !== tabId)
  if (!changes.length) return
  const predicate = (q: Query) => changes.some((change) => affected(q, orgId, change))
  const active = qc.getQueryCache().findAll({ predicate, type: 'active' })
  const inFlight = new Set(active.filter((q) => q.state.fetchStatus === 'fetching'))
  const markOpenItems = (queries: typeof active) => {
    if (!kb) return
    for (const q of queries) {
      const [area, , view, id] = q.queryKey
      if (area === 'kb' && view === 'pageContent' && typeof id === 'string') kb.markLiveRead(id)
      if (area === 'issues' && view === 'issueKey') {
        const issue = q.state.data as IssueRef | undefined
        if (issue) kb.issues.markLiveRead(issue.id)
      }
    }
  }

  markOpenItems(active)
  await qc.invalidateQueries({ predicate }, { cancelRefetch: false })
  // A GET already in flight may have taken its snapshot before the change.
  // Let it finish to avoid disrupting local interactions, then read once more.
  if (!inFlight.size) return
  markOpenItems(active.filter((q) => inFlight.has(q) && q.isActive()))
  await qc.invalidateQueries({ predicate: (q) => inFlight.has(q) && q.isActive() }, { cancelRefetch: false })
}

/** One EventSource for this tab's current organization. EventSource carries
 * Last-Event-ID across transient outages. The durable queue lives independently. */
export function useLiveUpdates(kb: KbData, orgId: string | undefined) {
  const qc = useQueryClient()
  useEffect(() => {
    if (!orgId || typeof EventSource === 'undefined') return
    const stream = new EventSource(`/api/v1/o/${encodeURIComponent(orgId)}/events`)
    let connected = false
    let timer: ReturnType<typeof setTimeout> | undefined
    let pending: LiveChange[] = []
    const schedule = (batch: LiveChange[]) => {
      pending.push(...batch)
      if (timer || !pending.length) return
      timer = setTimeout(() => {
        timer = undefined
        const changes = pending
        pending = []
        void refreshLive(qc, orgId, changes, kb)
      }, 150)
    }
    let first = true
    stream.onopen = () => { first = true }
    stream.onmessage = (message) => {
      if (!observeEpoch(message.lastEventId?.split('.')[0])) {
        stream.close()
        clearTimeout(timer)
        return
      }
      if (first) {
        first = false
        kb.queue.retryNow()
        // Close the gap between the initial data read and the replay head.
        schedule([{ kind: connected ? 'resync' : 'initial_sync' }])
        connected = true
      }
      try {
        schedule(JSON.parse(message.data) as LiveChange[])
      } catch {
        schedule([{ kind: 'resync' }])
      }
    }
    stream.onerror = () => {
      // A 401/404 terminates native retries. Recheck the session and scope.
      if (stream.readyState === EventSource.CLOSED) schedule([{ kind: 'access_changed' }])
    }
    return () => {
      clearTimeout(timer)
      stream.close()
    }
  }, [kb, orgId, qc])
}
