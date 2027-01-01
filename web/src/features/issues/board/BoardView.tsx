import { useRef, useState } from 'react'
import type { ProjectRow } from '../../../data/issues'
import type { GroupField, ListGroup, ViewSearch } from '../../../data/issueView'
import { useIsPhone } from '../../../ui/useIsPhone'
import { saveListScroll, setReturnFocus } from '../route'
import { BoardCard } from './BoardCard'
import { BoardColumn, DoneFoot, EmptyColumn } from './BoardColumn'
import { BoardDots, BoardTabs } from './BoardTabs'
import { useCardDrag } from './useCardDrag'
import { useCardMoves } from './useCardMoves'
import { useColumnTabs } from './useColumnTabs'
import { useDoneLimit } from './useDoneLimit'
import dropLine from './dropLine.module.css'
import styles from './BoardView.module.css'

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
  /** The column's count over the whole filtered list. */
  countOf: (g: ListGroup) => string
  errors: Record<string, string>
  onMoved: (issueId: string) => void
  listView: ViewSearch
}) {
  const phone = useIsPhone()
  const columns = useRef<HTMLDivElement>(null)
  const tabs = useRef<HTMLDivElement>(null)
  // The open card menu, by column and issue: an issue with several labels has a card in each of them.
  const [menuFor, setMenuFor] = useState<string | null>(null)
  const { cardsOf, isDoneColumn, showAll, setShowAll } = useDoneLimit(field)
  const movable = canEdit && (field !== 'none' || manual)
  const { move, orderOf } = useCardMoves({ project, groups, field, manual, cardsOf, onMoved })
  const { over, dragging, lifted, press, endsDrag } = useCardDrag({
    enabled: movable,
    columns,
    tabs,
    onDrop: move,
    onHold: (issueId, from) => setMenuFor(`${from}:${issueId}`),
  })
  // A card can't be given to someone who left, so their column shows no drop; within it, cards still move.
  const target = dragging ? groups.find((g) => g.value === over?.column && (!g.left || g.issues.some((i) => i.id === dragging))) : undefined
  const { active, scrollTo, onScroll, onTabKey } = useColumnTabs({ columns, count: groups.length, phone })
  const openCard = (e: { preventDefault: () => void }, issueId: string) => {
    if (endsDrag()) {
      e.preventDefault()
      return
    }
    saveListScroll(project.keyPrefix)
    setReturnFocus(issueId)
  }

  return (
    <div data-testid="board" data-phone={phone ? '' : undefined}>
      {phone && <BoardTabs ref={tabs} groups={groups} field={field} active={active} over={target?.value} countOf={countOf} onKey={onTabKey} onChoose={scrollTo} />}
      <div className={styles.columns} data-testid="board-columns" ref={columns} onScroll={onScroll} style={{ ['--columns' as string]: groups.length }}>
        {groups.map((g) => {
          const cards = cardsOf(g)
          const hidden = g.issues.length - cards.length
          const isOver = g === target
          // The place counts the other cards; the dragged one stays where it was until the drop.
          const others = cards.filter((c) => c.id !== dragging)
          const lineBefore = isOver ? others[over!.index]?.id : undefined
          return (
            <BoardColumn key={g.value || 'none'} group={g} field={field} count={countOf(g)} folded={folded(g)} onToggle={() => onToggle(g)} phone={phone} over={isOver}>
              <ul className={styles.cards} data-cards="">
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
                    onPress={(e) => press(e, i.id, g.value)}
                    onOpen={(e) => openCard(e, i.id)}
                    onMove={(to) => move(i.id, g.value, to)}
                    listView={listView}
                  />
                ))}
                {isOver && over!.index >= others.length && <li className={dropLine.line} data-testid="board-drop-line" aria-hidden="true" />}
              </ul>
              {cards.length === 0 && hidden === 0 && <EmptyColumn group={g} />}
              {isDoneColumn(g) && (hidden > 0 || showAll) && <DoneFoot count={countOf(g) || g.issues.length} showAll={showAll} onShowAll={setShowAll} />}
            </BoardColumn>
          )
        })}
      </div>
      {phone && groups.length > 1 && <BoardDots groups={groups} active={active} />}
    </div>
  )
}
