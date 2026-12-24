import { Link } from '@tanstack/react-router'
import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { PRIORITY_NAME } from '../../data/client'
import type { IssueRow, ProjectRow } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import type { GroupField, ListGroup, ViewSearch } from '../../data/issueView'
import { announce } from '../../ui/announce'
import { FoldColumnIcon } from '../../ui/icons'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { useIsPhone } from '../../ui/useIsPhone'
import { useKbContext } from '../../data/kbContext'
import { assigneeName, issueLabels, overdue } from './attributes'
import { CardMenu, type CardOrder } from './CardMenu'
import { GroupMark } from './GroupMark'
import { Avatar, DueText, LabelChip } from './IssueAtoms'
import { moveIssue, placeIssue } from './move'
import { saveListScroll, setReturnFocus } from './route'
import './board.css'

/** The Done column shows issues done in the last 7 days until "Show all done" (EXPERIENCE Board card). */
const DONE_DAYS = 7
const DAY_MS = 86_400_000
/** A press held this long on a touch screen opens the card's menu (never a drag). */
// Touch: a card held this long without moving lifts; then it drags, or opens its menu when let go.
const HOLD_MS = 300
/** The pointer moves this far before a press becomes a drag. */
const DRAG_START_PX = 6

type Drag = { id: string; from: string; x: number; y: number; started: boolean; touch: boolean; held: boolean; el: HTMLElement; ghost?: HTMLElement }
/** Where a dragged card would land: the place among the column's other cards, NO_PLACE over a tab or a folded column. */
type Over = { column: string; index: number }
const NO_PLACE = -1

/**
 * The board (`mockups/key-board.html` §1–3; DESIGN Board & list): one column
 * per value of the grouped field, in its order, with counts; empty columns
 * stay as drop targets. Cards open the issue. Dragging a card (mouse, pen or
 * touch) to another column, or its "⋯" menu → Move to… (button, Shift+F10,
 * long-press), writes the grouped attribute; a refusal snaps the card back
 * with the reason on it. Sorted by Manual, a card also drops between others,
 * and the menu moves it up and down. Phone: status tabs and one column at a time, the
 * next peeking, with page dots. Read-only: no drag and no menu.
 */
export function BoardView({ project, groups, folded, onToggle, field, manual, canEdit, countOf, errors, onMoved, listView }: {
  project: ProjectRow
  groups: ListGroup[]
  folded: (group: ListGroup) => boolean
  onToggle: (group: ListGroup) => void
  field: GroupField
  /** Sorted by the order people give the cards by hand: a drop writes the place. */
  manual: boolean
  canEdit: boolean
  /** The column's count over the whole filtered list ("" while only loaded rows are known). */
  countOf: (g: ListGroup) => string
  errors: Record<string, string>
  onMoved: (issueId: string) => void
  listView: ViewSearch
}) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const phone = useIsPhone()
  const columns = useRef<HTMLDivElement>(null)
  const tabs = useRef<HTMLDivElement>(null)
  const [showAllDone, setShowAllDone] = useState(false)
  const [over, setOver] = useState<Over | null>(null)
  const [dragging, setDragging] = useState<string | null>(null)
  const [lifted, setLifted] = useState<string | null>(null)
  const [menuFor, setMenuFor] = useState<string | null>(null)
  const [active, setActive] = useState(0)
  // "The last 7 days" counts from when the board opened.
  const [now] = useState(() => Date.now())
  const drag = useRef<Drag | null>(null)
  const suppressClick = useRef(false)
  const pressTimer = useRef<number | undefined>(undefined)
  const movable = canEdit && (field !== 'none' || manual)

  const recent = (r: IssueRow) => !r.doneAt || now - Date.parse(r.doneAt) <= DONE_DAYS * DAY_MS
  const isDoneColumn = (g: ListGroup) => field === 'status' && g.status?.category === 'done'
  const doneLimit = (g: ListGroup) => isDoneColumn(g) && !showAllDone
  const cardsOf = (g: ListGroup) => (doneLimit(g) ? g.issues.filter(recent) : g.issues)

  const move = (issueId: string, from: string, to: string, index = NO_PLACE) => {
    const issue = issues.issue(orgId, issueId)
    const target = groups.find((g) => g.value === to)
    if (!issue || !target) return
    if (from === to) {
      reorder(issue, target, index)
      return
    }
    if (!moveIssue(issues, orgId, issue, project, field, from, target)) return
    if (manual && index !== NO_PLACE) placeIssue(issues, orgId, issue, cardsOf(target), index, true)
    onMoved(issueId)
  }

  /** Moves the card to the place among its column's other cards; how is "up" or "down" from the menu. */
  const reorder = (issue: IssueRow, column: ListGroup, index: number, how?: 'up' | 'down') => {
    const cards = cardsOf(column)
    if (!manual || index === NO_PLACE || cards.findIndex((c) => c.id === issue.id) === index) return
    if (!placeIssue(issues, orgId, issue, cards, index)) return
    announce(`Moved ${issue.key} ${how ? `${how} ` : ''}in ${column.name}. Now position ${index + 1}.`)
    onMoved(issue.id)
  }

  const orderOf = (issue: IssueRow, column: ListGroup, at: number, count: number): CardOrder => ({
    manual,
    up: manual && at > 0 ? () => reorder(issue, column, at - 1, 'up') : undefined,
    down: manual && at < count - 1 ? () => reorder(issue, column, at + 1, 'down') : undefined,
  })

  // ---- pointer drag -------------------------------------------------------------
  // The window listeners are made once; they reach this render's state through refs.
  const latest = useRef({ move })
  useLayoutEffect(() => {
    latest.current = { move }
  })
  const overRef = useRef<Over | null>(null)
  const [handlers] = useState(() => {
    let tabScrollFrame: number | undefined
    const setOverBoth = (o: Over | null) => {
      if (o?.column === overRef.current?.column && o?.index === overRef.current?.index) return
      overRef.current = o
      setOver(o)
    }
    const end = (drop: boolean) => {
      const d = drag.current
      drag.current = null
      window.clearTimeout(pressTimer.current)
      if (tabScrollFrame !== undefined) cancelAnimationFrame(tabScrollFrame)
      tabScrollFrame = undefined
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onCancel)
      window.removeEventListener('keydown', onKey, true)
      window.removeEventListener('touchmove', onTouchMove)
      if (!d) return
      d.ghost?.remove()
      setLifted(null)
      if (d.touch && d.held && !d.started) {
        // A held card let go without moving: its menu. The touch's own end follows; cancelled, it
        // brings no mouse events or click to take focus out of the menu.
        const swallow = (e: TouchEvent) => e.preventDefault()
        window.addEventListener('touchend', swallow, { once: true, passive: false, capture: true })
        window.setTimeout(() => window.removeEventListener('touchend', swallow, { capture: true }), 400)
        suppressClick.current = true
        window.setTimeout(() => { suppressClick.current = false }, 400)
        if (drop) setMenuFor(`${d.from}:${d.id}`)
        return
      }
      const target = overRef.current
      overRef.current = null
      setOver(null)
      setDragging(null)
      if (d.started) {
        suppressClick.current = true
        window.setTimeout(() => { suppressClick.current = false }, 0)
        if (drop && target) latest.current.move(d.id, d.from, target.column, target.index)
      }
    }
    function onMove(e: PointerEvent) {
      const d = drag.current
      if (!d) return
      const dx = e.clientX - d.x
      const dy = e.clientY - d.y
      if (!d.started) {
        if (Math.hypot(dx, dy) < DRAG_START_PX) return
        window.clearTimeout(pressTimer.current)
        // A touch that moves before the card lifts is a swipe or a scroll: the browser has it.
        if (d.touch && !d.held) {
          end(false)
          return
        }
        d.started = true
        const r = d.el.getBoundingClientRect()
        const ghost = d.el.cloneNode(true) as HTMLElement
        ghost.classList.add('board-card-ghost')
        ghost.removeAttribute('data-testid')
        ghost.setAttribute('aria-hidden', 'true')
        ghost.style.width = `${r.width}px`
        ghost.style.left = `${r.left}px`
        ghost.style.top = `${r.top}px`
        document.body.appendChild(ghost)
        d.ghost = ghost
        setDragging(d.id)
      }
      e.preventDefault()
      if (d.ghost) d.ghost.style.transform = `translate(${dx}px, ${dy}px) rotate(-2.2deg)`
      if (tabScrollFrame !== undefined) cancelAnimationFrame(tabScrollFrame)
      tabScrollFrame = undefined
      const bar = tabs.current
      const b = bar?.getBoundingClientRect()
      const x = e.clientX
      const y = e.clientY
      if (bar && b && x >= b.left && x <= b.right && y >= b.top && y <= b.bottom) {
        const step = x < b.left + 40 ? -14 : x > b.right - 40 ? 14 : 0
        if (step) {
          // Keep scrolling even while the held finger is still. Re-hit-test
          // after every scroll so the highlighted tab follows the content.
          const scroll = () => {
            const before = bar.scrollLeft
            bar.scrollLeft += step
            updateDrop(x, y)
            tabScrollFrame = bar.scrollLeft !== before ? requestAnimationFrame(scroll) : undefined
          }
          tabScrollFrame = requestAnimationFrame(scroll)
        }
      } else {
        // Near the board's sides, the columns scroll.
        const box = columns.current
        if (box) {
          const bounds = box.getBoundingClientRect()
          if (x < bounds.left + 40) box.scrollLeft -= 14
          else if (x > bounds.right - 40) box.scrollLeft += 14
        }
      }
      updateDrop(x, y)
    }
    function updateDrop(x: number, y: number) {
      const hit = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-drop]')
      if (!hit) {
        setOverBoth(null)
        return
      }
      if (!hit.querySelector('.board-cards')) {
        setOverBoth({ column: hit.dataset.drop ?? '', index: NO_PLACE })
        return
      }
      const cards = [...hit.querySelectorAll<HTMLElement>('.board-card:not([data-dragging])')]
      const index = cards.findIndex((c) => {
        const r = c.getBoundingClientRect()
        return y < r.top + r.height / 2
      })
      setOverBoth({ column: hit.dataset.drop ?? '', index: index < 0 ? cards.length : index })
    }
    function onUp() {
      end(true)
    }
    function onCancel() {
      end(false)
    }
    // Once a card is held, a finger's motion drags it rather than scrolling.
    function onTouchMove(e: TouchEvent) {
      if (drag.current?.held) e.preventDefault()
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        end(false)
      }
    }
    const start = () => {
      window.addEventListener('pointermove', onMove)
      window.addEventListener('pointerup', onUp)
      window.addEventListener('pointercancel', onCancel)
      window.addEventListener('keydown', onKey, true)
      window.addEventListener('touchmove', onTouchMove, { passive: false })
    }
    return { start, end }
  })
  useEffect(() => () => handlers.end(false), [handlers])

  const startPress = (e: ReactPointerEvent<HTMLElement>, issue: IssueRow, from: string) => {
    if (!movable || drag.current || (e.pointerType === 'mouse' && e.button !== 0)) return
    if ((e.target as Element).closest('.board-card-more, .board-card-error')) return
    const el = e.currentTarget
    drag.current = { id: issue.id, from, x: e.clientX, y: e.clientY, started: false, touch: e.pointerType === 'touch', held: false, el }
    handlers.start()
    if (e.pointerType === 'touch') {
      // Held still: the card lifts (EXPERIENCE Board card); let go, it opens the menu, moved, it drags.
      pressTimer.current = window.setTimeout(() => {
        const d = drag.current
        if (!d || d.started) return
        d.held = true
        setLifted(issue.id)
      }, HOLD_MS)
    }
  }

  // ---- phone: tabs, one column at a time, dots --------------------------------
  const scrollTo = (i: number) => {
    const box = columns.current
    const col = box?.children[i] as HTMLElement | undefined
    if (box && col) box.scrollTo({ left: col.offsetLeft - box.offsetLeft - parseFloat(getComputedStyle(box).paddingLeft || '0'), behavior: 'smooth' })
    setActive(i)
  }
  const onScroll = () => {
    const box = columns.current
    if (!phone || !box || !box.children.length) return
    const first = box.children[0] as HTMLElement
    // Folded strips make the snap points uneven.
    const left = first.offsetLeft + box.scrollLeft
    let nearest = 0
    let distance = Infinity
    for (const [i, child] of [...box.children].entries()) {
      const gap = Math.abs((child as HTMLElement).offsetLeft - left)
      if (gap < distance) {
        nearest = i
        distance = gap
      }
    }
    setActive(nearest)
  }

  return (
    <div className="board" data-testid="board" data-phone={phone ? '' : undefined}>
      {phone && (
        <div className="board-tabs" ref={tabs} role="tablist" aria-label="Columns">
          {groups.map((g, i) => (
            <button
              key={g.value || 'none'}
              type="button"
              role="tab"
              id={`column-tab-${g.value || 'none'}`}
              className="board-tab"
              aria-selected={i === active}
              aria-controls={`column-${g.value || 'none'}`}
              tabIndex={i === active ? 0 : -1}
              onKeyDown={(e) => {
                // One tab stop; arrows, Home and End move between columns (WAI-ARIA tabs).
                const to = { ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: groups.length - 1 }[e.key]
                if (to === undefined) return
                e.preventDefault()
                const next = (to + groups.length) % groups.length
                scrollTo(next)
                e.currentTarget.parentElement?.querySelectorAll<HTMLElement>('[role="tab"]')[next]?.focus()
              }}
              data-drop={g.value}
              data-over={over?.column === g.value && dragging ? '' : undefined}
              onClick={() => scrollTo(i)}
              data-testid="board-tab"
            >
              <GroupMark group={g} field={field} />
              <span>{g.name}</span>
              <code>{countOf(g)}</code>
            </button>
          ))}
        </div>
      )}
      <div className="board-columns" ref={columns} onScroll={onScroll} style={{ ['--columns' as string]: groups.length }}>
        {groups.map((g) => {
          const isFolded = folded(g)
          const count = countOf(g)
          const summary = count.endsWith(' loaded') ? count : `${count} ${count === '1' ? 'issue' : 'issues'}`
          const cards = cardsOf(g)
          const hidden = g.issues.length - cards.length
          const isOver = !!dragging && over?.column === g.value
          // The place counts the other cards; the dragged one stays where it was until the drop.
          const others = cards.filter((c) => c.id !== dragging)
          const lineBefore = isOver ? others[over.index]?.id : undefined
          return (
            <section
              key={g.value || 'none'}
              id={`column-${g.value || 'none'}`}
              className="board-column"
              data-folded={isFolded ? '' : undefined}
              data-drop={g.value}
              data-over={isOver ? '' : undefined}
              role={phone ? 'tabpanel' : undefined}
              aria-labelledby={phone ? `column-tab-${g.value || 'none'}` : `column-head-${g.value || 'none'}`}
              data-testid="board-column"
            >
              <h2 className="board-column-head" id={`column-head-${g.value || 'none'}`} aria-label={`${g.name} ${count}`}>
                {!isFolded && (
                  <>
                    <GroupMark group={g} field={field} />
                    <span className="board-column-name">{g.name}</span>
                    <code className="board-column-count">{count}</code>
                  </>
                )}
                {field !== 'none' && (
                  <button
                    type="button"
                    className="board-fold"
                    aria-expanded={!isFolded}
                    aria-label={isFolded ? `Show ${g.name}, ${summary}` : `Fold column, ${g.name}`}
                    title={isFolded ? `Show ${g.name} · ${summary}` : 'Fold column'}
                    onClick={() => onToggle(g)}
                  >
                    {isFolded ? (
                      <>
                        <GroupMark group={g} field={field} />
                        <code className="board-column-count">{count.replace(/ loaded$/, '')}</code>
                        <span className="board-column-name">{g.name}</span>
                      </>
                    ) : <FoldColumnIcon />}
                  </button>
                )}
              </h2>
              {!isFolded && (
                <>
                  <ul className="board-cards">
                    {cards.map((i, at) => (
                      <BoardCard
                        key={i.id}
                        issue={i}
                        project={project}
                        column={g}
                        groups={groups}
                        field={field}
                        movable={movable}
                        order={orderOf(i, g, at, cards.length)}
                        dragging={dragging === i.id}
                        lifted={lifted === i.id}
                        dropBefore={lineBefore === i.id}
                        error={errors[i.id]}
                        menuOpen={menuFor === `${g.value}:${i.id}`}
                        onMenu={(open) => setMenuFor(open ? `${g.value}:${i.id}` : null)}
                        onPress={(e) => startPress(e, i, g.value)}
                        onOpen={(e) => {
                          if (suppressClick.current) {
                            e.preventDefault()
                            return
                          }
                          saveListScroll(project.keyPrefix)
                          setReturnFocus(i.id)
                        }}
                        onMove={(to) => move(i.id, g.value, to)}
                        listView={listView}
                      />
                    ))}
                    {isOver && over.index >= others.length && <li className="board-drop-line" aria-hidden="true" />}
                  </ul>
                  {cards.length === 0 && hidden === 0 && <EmptyColumn group={g} />}
                  {isDoneColumn(g) && (hidden > 0 || showAllDone) && (
                    <div className="board-done-foot">
                      {doneLimit(g) && <small>Done in the last {DONE_DAYS} days</small>}
                      <button type="button" className="board-done-more" onClick={() => setShowAllDone(!showAllDone)} data-testid="show-all-done">
                        {showAllDone ? `Show the last ${DONE_DAYS} days` : `Show all done · ${countOf(g) || g.issues.length}`}
                      </button>
                    </div>
                  )}
                </>
              )}
            </section>
          )
        })}
      </div>
      {phone && groups.length > 1 && (
        <div className="board-dots" aria-hidden="true">
          {groups.map((g, i) => (
            <i key={g.value || 'none'} data-on={i === active ? '' : undefined} />
          ))}
        </div>
      )}
    </div>
  )
}

function EmptyColumn({ group }: { group: ListGroup }) {
  const review = group.status?.name.toLowerCase() === 'review'
  return (
    <p className="board-empty" data-testid="board-empty">
      {review ? 'Nothing waiting on review' : `Nothing in ${group.name}`}
    </p>
  )
}

function BoardCard({ issue, project, column, groups, field, movable, order, dragging, lifted, dropBefore, error, menuOpen, onMenu, onPress, onOpen, onMove, listView }: {
  issue: IssueRow
  project: ProjectRow
  column: ListGroup
  groups: ListGroup[]
  field: GroupField
  movable: boolean
  order: CardOrder
  dragging: boolean
  lifted: boolean
  dropBefore: boolean
  error?: string
  menuOpen: boolean
  onMenu: (open: boolean) => void
  onPress: (e: ReactPointerEvent<HTMLElement>) => void
  onOpen: (e: { preventDefault: () => void }) => void
  onMove: (to: string) => void
  listView: ViewSearch
}) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const assignee = assigneeName(issue, project)
  const labels = issueLabels(issue, project)
  const late = overdue(issue, project)
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  const parentKey = issues.parentKey(orgId, issue)
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  const key = issue.key ?? `${project.keyPrefix}-…`
  const body = (
    <>
      <span className="board-card-top">
        <span className={issue.key ? 'issue-key' : 'issue-key issue-key-pending'} aria-label={issue.key ? undefined : 'saving'}>{key}</span>
        {parentKey && <span className="board-card-parent"><span aria-hidden="true">↳ </span><span className="sr-only">sub-issue of </span>{parentKey}</span>}
        <span className="board-card-priority">
          {issue.priority !== 'none' && <PriorityIcon priority={issue.priority} label={`Priority: ${PRIORITY_NAME[issue.priority]}`} />}
        </span>
      </span>
      <span className="board-card-title">{issue.title}</span>
      {labels.length > 0 && (
        <span className="board-card-labels">
          {labels.map((l) => <LabelChip key={l.id} label={l} />)}
        </span>
      )}
      {(assignee || issue.dueDate) && (
        <span className="board-card-foot">
          {assignee && (
            <>
              <Avatar name={assignee} userId={issue.assigneeId ?? ''} />
              <span className="sr-only">Assigned to {assignee}</span>
            </>
          )}
          {issue.dueDate && (
            <span className="board-card-due">
              <span className="sr-only">Due </span>
              <DueText date={issue.dueDate} late={late} />
            </span>
          )}
        </span>
      )}
    </>
  )
  return (
    <>
      {dropBefore && <li className="board-drop-line" aria-hidden="true" />}
      <li
        className="board-card"
        data-issue-id={issue.id}
        data-overdue={late ? '' : undefined}
        data-category={status?.category}
        data-pending={issue.pending ? '' : undefined}
        data-dragging={dragging ? '' : undefined}
        data-lifted={lifted ? '' : undefined}
        data-movable={movable && confirmed ? '' : undefined}
        onPointerDown={movable && confirmed ? onPress : undefined}
        onDragStart={movable ? (e) => e.preventDefault() : undefined}
        // A held link would open the browser's own menu on touch screens; the card's menu is the one.
        onContextMenu={movable ? (e) => { if (lifted || (e.nativeEvent as PointerEvent).pointerType === 'touch') e.preventDefault() } : undefined}
        data-testid="board-card"
      >
        {confirmed ? (
          <Link
            to="/o/$orgId/issue/$issueKey"
            params={{ orgId, issueKey: issue.key! }}
            state={{ listView }}
            className="board-card-main"
            draggable={false}
            onClick={onOpen}
            onKeyDown={(e) => {
              if (movable && e.key === 'F10' && e.shiftKey) {
                e.preventDefault()
                onMenu(true)
              }
            }}
            onContextMenu={(e) => {
              if (movable && e.nativeEvent instanceof PointerEvent && e.nativeEvent.pointerType === 'touch') e.preventDefault()
            }}
          >
            {body}
          </Link>
        ) : (
          <span className="board-card-main">{body}</span>
        )}
        {movable && confirmed && (
          <CardMenu
            issueId={issue.id}
            issueKey={issue.key!}
            column={column}
            groups={groups}
            field={field}
            order={order}
            open={menuOpen}
            onOpen={onMenu}
            onMove={onMove}
          />
        )}
        {error && (
          <p className="row-error board-card-error" role="alert" data-testid="card-error">
            {error}
          </p>
        )}
      </li>
    </>
  )
}
