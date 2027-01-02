import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useIssues, useProjectCatalogs } from '../../data/issuesHooks'
import { useKbContext } from '../../data/kbContext'
import type { TodayPage } from '../../data/today'
import { useOpenToday, useToday } from '../../data/todayHooks'
import { Button } from '../../ui/Button'
import { useCommands } from '../../ui/commands/registry'
import { useReturnToPlace } from '../../ui/contentBox'
import { localToday } from '../../ui/dates'
import { DateText } from '../../ui/DateText'
import { CheckIcon } from '../../ui/icons'
import { MoreMenu } from '../../ui/MoreMenu'
import { ScreenHeader } from '../../ui/ScreenHeader'
import { useScreenTitle } from '../../ui/screenTitle'
import { Switch } from '../../ui/Switch'
import { useFieldStays } from '../../ui/useFieldStays'
import { useIsPhone } from '../../ui/useIsPhone'
import { summaryWords } from './summaryWords'
import { TodayAdd } from './TodayAdd'
import { TodayGroups } from './TodayGroups'
import { useAddTargets } from './useAddTargets'
import { useFocusOnReturn, useTodayPlace } from './todayPlace'
import styles from './TodayScreen.module.css'

export function TodayEntry() {
  const { ws } = useKbContext()
  return <TodayVisit key={ws.id} />
}

/** One visit to Today. Going back to it brings "All workspaces" back first, so that nothing else is read or counted as looked at. */
function TodayVisit() {
  const { todayAll = false, setTodayAll } = useKbContext()
  const place = useTodayPlace()
  const widen = !!place.before?.all && !!setTodayAll
  const [widened, setWidened] = useState(!widen)
  if (!widened && todayAll) setWidened(true)
  useLayoutEffect(() => {
    if (!widened) setTodayAll?.(true)
  }, [widened, setTodayAll])
  return widened ? <TodayScreen place={place} /> : null
}

function TodayScreen({ place: { before, remember } }: { place: ReturnType<typeof useTodayPlace> }) {
  const { orgId, ws, todayAll: all = false, setTodayAll } = useKbContext()
  const issues = useIssues()
  const phone = useIsPhone()
  const draft = useState('')
  const hasField = useFieldStays(phone, !!draft[0].trim())
  const [folded, setFolded] = useState<string[]>(before?.folded ?? [])
  const [focusWorkspace, setFocusWorkspace] = useState(ws.id)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const input = useRef<HTMLInputElement>(null)
  useScreenTitle('Today')
  useCommands({ 'list.add': hasField && (() => { input.current?.focus(); return !!input.current }) })
  useEffect(() => issues.onEvent((e) => {
    if (e.orgId === orgId && e.kind === 'rejected' && !e.create) setErrors((prev) => ({ ...prev, [e.id]: `Couldn’t change ${e.title || 'the issue'}. ${e.message}` }))
  }), [issues, orgId])

  const scope = all ? '' : ws.id
  const { query, groups, unsaved } = useToday(scope, 'screen')
  const settled = useOpenToday(scope, query.refetch)
  const refresh = query.refetch
  useEffect(() => {
    const onFocus = () => { void refresh() }
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
  }, [refresh])
  useReturnToPlace(!!query.data)
  useFocusOnReturn(before?.itemId, !!query.data && settled)
  // The server names the day; until it answers, due dates are written against the viewer's own.
  const today = query.data?.today ?? localToday()
  const targets = useAddTargets(all, focusWorkspace)
  // Today's own answer has the statuses, without the types and labels.
  useProjectCatalogs(orgId, groups.due.map((i) => i.project.id))

  const due = groups.due.length + unsaved.length
  const overdue = groups.due.filter(({ issue }) => !!issue.dueDate && issue.dueDate < today).length
  const clear = !!query.data && !due && !groups.needsYou.count
  const widen = (on: boolean) => { remember({ all: on }); setTodayAll?.(on) }
  return (
    <section className={styles.today} data-testid="today">
      <span className={styles.watermark} data-testid="today-watermark" aria-hidden="true" />
      <ScreenHeader title="Today" summary={query.data && <Summary page={query.data} words={summaryWords(due, overdue)} />} summaryTestId="today-date" focus="once">
        {phone ? <MoreMenu actions={[{ label: 'All workspaces', checked: all, run: () => widen(!all), testId: 'today-all' }]} testId="today-more" /> : (
          <>
            <Switch checked={all} onChange={widen}>All workspaces</Switch>
            {(targets.first || targets.undecided) && <Button kind="main" onClick={() => input.current?.focus()}>New issue</Button>}
          </>
        )}
      </ScreenHeader>
      {/* The phone has + in its tab bar. */}
      {hasField && <TodayAdd targets={targets} draft={draft} today={query.data?.today} input={input} />}
      {query.isPending && <p>Loading today’s issues…</p>}
      {query.isError && <p role="alert">Could not load today’s issues. <Button kind="quiet" size="small" onClick={() => void query.refetch()}>Try again</Button></p>}
      {clear && (
        <div className={styles.clear} data-testid="all-clear">
          <span className={styles.tile} aria-hidden="true"><CheckIcon size={20} /></span>
          <h2>All clear</h2>
          <p>Nothing is due and nothing needs you.</p>
        </div>
      )}
      <TodayGroups
        groups={groups}
        unsaved={unsaved}
        scope={scope}
        today={today}
        overdue={overdue}
        showChanged={settled}
        folded={folded}
        onFold={(ids) => { setFolded(ids); remember({ folded: ids }) }}
        errors={errors}
        onChange={(id) => setErrors((prev) => ({ ...prev, [id]: '' }))}
        onOpened={(itemId) => remember({ itemId })}
        onWorkspace={setFocusWorkspace}
      />
      <Done page={query.data} />
    </section>
  )
}

function Summary({ page, words }: { page: TodayPage; words: string }) {
  return <><DateText date={page.today} heading note={page.utcFallback ? '(UTC)' : undefined} tabStop />. {words}</>
}

/** How many issues the user finished today, and the latest of them. */
function Done({ page }: { page: TodayPage | undefined }) {
  if (!page?.doneToday) return null
  return (
    <p className={styles.done} data-testid="today-done">
      <span className={styles.doneIcon} aria-hidden="true"><CheckIcon size={14} /></span>
      <span>{page.doneToday} done today{page.lastDone && ` · ${page.lastDone.key} ${page.lastDone.title}`}</span>
    </p>
  )
}
