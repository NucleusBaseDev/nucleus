import { Link } from '@tanstack/react-router'
import { Dialog, Tooltip } from 'radix-ui'
import { useEffect, useMemo, useRef, useState, type FocusEvent } from 'react'
import { actorName, RANGES, sinceOf, useActivity, verb } from '../../data/activity'
import type { ActivityAction, ActivityEntryJSON, ActivityFilter, ActivityItemKind } from '../../data/client'
import { relativeTime } from '../../data/history'
import { useOrgProjects } from '../../data/issuesHooks'
import { useKbTree } from '../../data/kbHooks'
import { Button, IconButton } from '../../ui/Button'
import { buttonLook, iconButtonLook } from '../../ui/buttonLook'
import { classes } from '../../ui/classes'
import { CloseIcon, FilterIcon, FolderIcon, IssueIcon, PageIcon, RevertIcon, SparkIcon, TrackIcon } from '../../ui/icons'
import { PickerMenu, type PickerOption } from '../../ui/PickerMenu'
import { useKbContext } from '../../data/kbContext'
import sheetTitle from './sheetTitle.module.css'
import dialog from '../../ui/dialog.module.css'
import listScreen from '../../ui/listScreen.module.css'
import styles from './ActivityFeed.module.css'

/** The filters as chosen: the time range is kept as its name, so the since moves with the clock. */
type Choice = Omit<ActivityFilter, 'since' | 'until'> & { range?: string }

const ACTIONS: PickerOption[] = [
  { value: '', name: 'Any action' },
  { value: 'create', name: 'Created' },
  { value: 'update', name: 'Updated' },
  { value: 'trash', name: 'Trashed' },
]

const KINDS: PickerOption[] = [
  { value: '', name: 'Any item' },
  { value: 'page', name: 'Pages' },
  { value: 'folder', name: 'Folders' },
  { value: 'project', name: 'Projects' },
  { value: 'issue', name: 'Issues' },
]

/**
 * The workspace activity feed (FR-70; DESIGN Activity feed): newest first,
 * more on scroll, with filters for actor, client, action, item type,
 * project, folder and time. Each entry opens its item; an entry that wrote a
 * version offers Revert, which opens the item's History on that version.
 * `compact` is the side panel's layout: filters behind one button.
 */
export function ActivityFeed({ compact, onNavigate }: { compact?: boolean; onNavigate?: () => void }) {
  const { orgId, org, ws } = useKbContext()
  const [choice, setChoice] = useState<Choice>({})
  // The minute the range was chosen: one query key per choice, not per render.
  const [chosenAt, setChosenAt] = useState(() => Date.now())
  const filter = useMemo<ActivityFilter>(() => {
    const { range, ...rest } = choice
    const since = range ? sinceOf(range, chosenAt) : undefined
    return { ...rest, ...(since ? { since } : {}) }
  }, [choice, chosenAt])
  const q = useActivity(orgId, ws.id, filter)
  const entries = useMemo(() => q.data?.pages.flatMap((p) => p.entries) ?? [], [q.data])

  // Actors and clients in the loaded entries, plus the current choice (so it stays choosable once filtered).
  const [chosenNames, setChosenNames] = useState<Record<string, string>>({})
  const actors = useMemo(() => {
    const m = new Map<string, string>(Object.entries(chosenNames))
    for (const e of entries) m.set(e.actorId, actorName(e))
    return [...m].map(([value, name]) => ({ value, name })).sort((a, b) => a.name.localeCompare(b.name))
  }, [entries, chosenNames])
  const clients = useMemo(() => {
    const s = new Set<string>(choice.client ? [choice.client] : [])
    for (const e of entries) if (e.client) s.add(e.client)
    return [...s].sort().map((c) => ({ value: c, name: c }))
  }, [entries, choice.client])
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const { model } = useKbTree(orgId, ws.kbEnabled ? ws.id : undefined)
  const folders = useMemo(
    () => (model ? [...model.folders.values()].filter((f) => f.id !== model.homeId).sort((a, b) => a.name.localeCompare(b.name)) : []),
    [model],
  )

  const set = (patch: Partial<Choice>) => {
    if ('range' in patch) setChosenAt(Date.now())
    setChoice((c) => {
      const next = { ...c, ...patch }
      for (const k of Object.keys(next) as (keyof Choice)[]) if (!next[k]) delete next[k]
      return next
    })
  }

  const pickers: { key: keyof Choice; label: string; any: string; options: PickerOption[] }[] = [
    { key: 'actorId', label: 'Actor', any: 'Anyone', options: actors },
    { key: 'client', label: 'Client', any: 'Any client', options: clients },
    { key: 'action', label: 'Action', any: 'Any action', options: ACTIONS.slice(1) },
    { key: 'itemKind', label: 'Item type', any: 'Any item', options: KINDS.slice(1) },
    {
      key: 'projectId',
      label: 'Project',
      any: 'Any project',
      options: projects.filter((p) => p.workspaceId === ws.id).map((p) => ({ value: p.id, name: p.name })),
    },
    { key: 'folderId', label: 'Folder', any: 'Any folder', options: folders.map((f) => ({ value: f.id, name: model?.path(f.id).join(' / ') ?? f.name })) },
    { key: 'range', label: 'Time', any: 'Any time', options: RANGES.slice(1).map((r) => ({ value: r.value, name: r.name })) },
  ]
  const active = Object.keys(choice).length

  const bar = (
    <div className={styles.feedFilters} role="group" aria-label="Filters">
      {pickers.map((p) => {
        const current = (choice[p.key] as string | undefined) ?? ''
        const name = p.options.find((o) => o.value === current)?.name
        return (
          <PickerMenu
            key={p.key}
            label={p.label}
            testId={`activity-filter-${p.key}-menu`}
            options={[{ value: '', name: p.any }, ...p.options]}
            current={current}
            onChoose={(value) => {
              if (p.key === 'actorId' && value) setChosenNames({ [value]: actors.find((a) => a.value === value)?.name ?? value })
              set({ [p.key]: value } as Partial<Choice>)
            }}
            triggerProps={{
              className: classes(buttonLook(), styles.feedFilter),
              'aria-label': `${p.label}: ${name ?? p.any}`,
              'data-testid': `activity-filter-${p.key}`,
              'data-on': current ? '' : undefined,
            }}
          >
            <span>{name ?? p.label}</span>
          </PickerMenu>
        )
      })}
      {active > 0 && (
        <Button kind="quiet" size="small" onClick={() => setChoice({})} data-testid="activity-clear">
          Clear filters
        </Button>
      )}
    </div>
  )

  return (
    <div className={compact ? styles.feedCompact : undefined}>
      {compact ? (
        <Dialog.Root>
          <Dialog.Trigger asChild>
            <Button className={styles.openFilters} data-testid="activity-filters" on={active > 0}>
              <FilterIcon size={14} /> Filters{active > 0 ? ` · ${active}` : ''}
            </Button>
          </Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className={dialog.scrim} />
            <Dialog.Content className={styles.filterSheet} aria-describedby={undefined}>
              <div className={`${dialog.sheetHead} ${styles.filterSheetHead}`}>
                <Dialog.Title className={sheetTitle.sheetTitle}>Filters</Dialog.Title>
                <Dialog.Close asChild>
                  <IconButton aria-label="Close">
                    <CloseIcon size={18} />
                  </IconButton>
                </Dialog.Close>
              </div>
              {bar}
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
      ) : (
        bar
      )}
      {q.isPending && <p className={styles.feedNote}>Loading…</p>}
      {q.isError && <p className={styles.feedNote}>Activity could not be loaded.</p>}
      {q.data && entries.length === 0 && (
        <p className={styles.feedNote} data-testid="activity-empty">
          {active ? 'Nothing matches these filters.' : 'Nothing has changed here yet.'}
        </p>
      )}
      {entries.length > 0 && (
        <Tooltip.Provider delayDuration={300}>
          <ol className={listScreen.entryList} aria-label="Activity">
            {entries.map((e) => (
              <ActivityRow key={e.id} e={e} orgId={orgId} onNavigate={onNavigate} />
            ))}
          </ol>
        </Tooltip.Provider>
      )}
      <MoreOnScroll q={q} />
    </div>
  )
}

/** Loads the next page when the end of the list scrolls into view; a button does the same. */
function MoreOnScroll({ q }: { q: ReturnType<typeof useActivity> }) {
  const end = useRef<HTMLDivElement>(null)
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = q
  useEffect(() => {
    const el = end.current
    if (!el || !hasNextPage || typeof IntersectionObserver === 'undefined') return
    const o = new IntersectionObserver((seen) => {
      if (seen.some((s) => s.isIntersecting) && !isFetchingNextPage) void fetchNextPage()
    })
    o.observe(el)
    return () => o.disconnect()
  }, [hasNextPage, isFetchingNextPage, fetchNextPage])
  if (!hasNextPage) return null
  return (
    <div ref={end} className={styles.moreEntries}>
      <Button kind="quiet" size="small" busy={isFetchingNextPage} busyLabel="Loading…" onClick={() => void fetchNextPage()}>
        Show older
      </Button>
    </div>
  )
}

const KIND_ICON: Record<ActivityItemKind, typeof PageIcon> = { page: PageIcon, folder: FolderIcon, issue: IssueIcon, project: TrackIcon }

function ItemChip({ e, orgId, onNavigate }: { e: ActivityEntryJSON; orgId: string; onNavigate?: () => void }) {
  const Icon = KIND_ICON[e.itemKind]
  const body = (
    <>
      <Icon size={13} />
      {e.itemKey && <span className={styles.itemKey}>{e.itemKey}</span>}
      <span className={styles.itemName}>{e.itemName}</span>
    </>
  )
  if (e.itemLive && e.itemKind === 'page') {
    return (
      <Link className={styles.itemChip} to="/o/$orgId/page/$pageId" params={{ orgId, pageId: e.itemId }} onClick={onNavigate} data-testid="activity-open">
        {body}
      </Link>
    )
  }
  if (e.itemLive && e.itemKind === 'project' && e.itemKey) {
    return (
      <Link className={styles.itemChip} to="/o/$orgId/p/$projectKey" params={{ orgId, projectKey: e.itemKey }} onClick={onNavigate} data-testid="activity-open">
        {body}
      </Link>
    )
  }
  if (e.itemLive && e.itemKind === 'issue' && e.itemKey) {
    return (
      <Link className={styles.itemChip} to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: e.itemKey }} onClick={onNavigate} data-testid="activity-open">
        {body}
      </Link>
    )
  }
  return (
    <span className={styles.itemChip} data-gone={!e.itemLive || undefined} title={e.itemLive ? undefined : 'In the trash'}>
      {body}
    </span>
  )
}

function Revert({ e, orgId, onNavigate }: { e: ActivityEntryJSON; orgId: string; onNavigate?: () => void }) {
  const [tip, setTip] = useState(false)
  // Focusing a Revert that is out of view scrolls it into view, and Radix
  // closes a tooltip whose trigger scrolls: keep it through that scroll, whose
  // event comes before the next frames (FEN-218). Escape still closes it.
  const focusing = useRef<HTMLElement | null>(null)
  const onFocus = (ev: FocusEvent<HTMLElement>) => {
    const el = ev.currentTarget
    focusing.current = el
    requestAnimationFrame(() => requestAnimationFrame(() => {
      if (focusing.current === el) focusing.current = null
    }))
  }
  const onTip = (open: boolean) => {
    if (!open && focusing.current && focusing.current === document.activeElement) return
    setTip(open)
  }
  if (!e.versionId || (e.itemKind !== 'page' && e.itemKind !== 'issue')) return null
  if (e.versionExpired) {
    return (
      <span className={styles.revertOff} data-testid="activity-revert-expired">
        Revert unavailable: this version is past the retention period
      </span>
    )
  }
  if (!e.canRevert || !e.revertVersionId) return null
  // The version before the entry's: restoring it undoes the entry.
  const search = { version: e.revertVersionId }
  return (
    <Tooltip.Root open={tip} onOpenChange={onTip}>
      <Tooltip.Trigger asChild onFocus={onFocus}>
        {e.itemKind === 'page' ? (
          <Link className={classes(iconButtonLook('small'), styles.revertLink)} aria-label="Revert…" to="/o/$orgId/page/$pageId" params={{ orgId, pageId: e.itemId }} search={search} onClick={onNavigate} data-testid="activity-revert">
            <RevertIcon />
          </Link>
        ) : (
          <Link className={classes(iconButtonLook('small'), styles.revertLink)} aria-label="Revert…" to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: e.itemKey ?? '' }} search={search} onClick={onNavigate} data-testid="activity-revert">
            <RevertIcon />
          </Link>
        )}
      </Tooltip.Trigger>
      <Tooltip.Portal>
        <Tooltip.Content className={styles.revertTip} side="bottom" align="end" sideOffset={6} onEscapeKeyDown={() => (focusing.current = null)} data-testid="activity-revert-tooltip">
          Revert…
        </Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip.Root>
  )
}

function ActivityRow({ e, orgId, onNavigate }: { e: ActivityEntryJSON; orgId: string; onNavigate?: () => void }) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 30_000)
    return () => clearInterval(t)
  }, [])
  const name = actorName(e)
  return (
    <li className={styles.feedRow} data-testid="activity-row" data-action={e.action as ActivityAction}>
      <span className={styles.actorAvatar} aria-hidden="true">
        {[...name.trim()][0]?.toUpperCase() ?? '?'}
        {e.actorKind === 'agent' && (
          <span className={styles.agentSpark}>
            <SparkIcon size={9} />
          </span>
        )}
      </span>
      <span className={styles.feedText}>
        <span className={styles.actorName}>{e.actorLabel}</span> {verb(e)} <ItemChip e={e} orgId={orgId} onNavigate={onNavigate} />
      </span>
      <time className={styles.feedTime} dateTime={e.updatedAt} title={new Date(e.updatedAt).toLocaleString()}>
        {relativeTime(e.updatedAt, now)}
      </time>
      <span className={styles.feedActions}>
        <Revert e={e} orgId={orgId} onNavigate={onNavigate} />
      </span>
    </li>
  )
}
