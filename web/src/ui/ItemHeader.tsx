import { Fragment, type ReactNode, type Ref } from 'react'
import { createPortal } from 'react-dom'
import { useTopBar } from './topBar'
import styles from './ItemHeader.module.css'

/**
 * The header of an issue or page (DESIGN components.top-strip; FEN-310): in
 * the frame's top strip, or on the phone one line of its own that stays at the
 * top of the content. Both have the same parts in the same order.
 */
export function ItemHeader({ path, copy, afterPath, steps, actions, actionsRef, side }: {
  /** Where the item is: an ItemPath. */
  path?: ReactNode
  /** The button that copies the item for an agent: after the path, on the phone before the actions. */
  copy?: ReactNode
  /**
   * What stands after the path and takes the room up to the buttons: the
   * item's name once the large title has scrolled away (ui/ItemName.tsx,
   * FEN-293), and the AI mark (FEN-292). It gives way before the path does.
   */
  afterPath?: ReactNode
  /** The previous and next item, and the place among them. */
  steps?: ReactNode
  /** The save state, Edit, History and "⋯". */
  actions?: ReactNode
  /** Given the box of the actions, for a part of the screen that fills it itself. */
  actionsRef?: Ref<HTMLDivElement>
  /** The side-panel toggle. */
  side: ReactNode
}) {
  const bar = useTopBar()
  const after = afterPath && <div className={styles.afterPath} data-testid="item-after-path">{afterPath}</div>
  const buttons = <div className={styles.actions} data-testid="item-actions" ref={actionsRef}>{actions}</div>
  if (!bar) {
    return (
      <div className={styles.inContent} data-item-bar="" data-testid="item-bar">
        {path}
        {steps}
        {after}
        {copy}
        {buttons}
        {side}
      </div>
    )
  }
  return (
    <>
      {bar.start && createPortal(<>{path}{copy}{after}</>, bar.start)}
      {bar.end && createPortal(<>{steps && <div className={styles.steps}>{steps}</div>}{buttons}</>, bar.end)}
      {bar.side && createPortal(side, bar.side)}
    </>
  )
}

/** A step of the path: its words, and how they are shown when that is more than text, such as a link. */
export type PathStep = { name: string; shown?: ReactNode; /** An issue's key: never shortened. */ isKey?: boolean }

/** Where an item is, as "Frontend / FEN-260" or "Nucleus / Plans". When it gets tight, the steps before the last shorten first; its tooltip has the whole. */
export function ItemPath({ steps, testId }: { steps: PathStep[]; testId?: string }) {
  return (
    <p className={styles.path} title={steps.map((s) => s.name).join(' / ')} data-testid={testId}>
      {steps.map(({ name, shown, isKey }, i) => (
        <Fragment key={i}>
          {i > 0 && <span className={styles.slash} aria-hidden="true"> / </span>}
          <span className={styles.step} data-key={isKey || undefined}>{shown ?? name}</span>
        </Fragment>
      ))}
    </p>
  )
}
