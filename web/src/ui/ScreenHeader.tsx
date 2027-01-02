import { useContext, useRef, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { classes } from './classes'
import { useHeadingFocus, useInitialHeadingFocus } from './focus'
import { PhoneHeaderContext } from './phoneHeader'
import { useTopBar } from './topBar'
import displayTitle from './displayTitle.module.css'
import styles from './ScreenHeader.module.css'

export type ScreenHeaderProps = {
  /** Names the heading, for the screen's `aria-labelledby`. */
  id?: string
  /** The screen's name, its h1. In the strip it is shortened, and whole in its tooltip. */
  title: string
  /** A few words after the title, such as "5 open". They give way before the title does; the phone only says them. */
  summary?: ReactNode
  summaryTestId?: string
  /** False for a screen that isn't about the workspace or project whose tile the strip shows. */
  tile?: boolean
  /** The name of an area whose screens have headings of their own, such as Settings: no heading, and not on the phone. */
  area?: boolean
  /** Shows the theme's cover behind it, under a veil. */
  cover?: boolean
  /**
   * When the heading takes the focus that a navigation hands over
   * (requestHeadingFocus): whenever one waits, only as the screen appears, or
   * never, where a field takes it.
   */
  focus?: 'always' | 'once' | 'never'
  /** For a screen that moves the focus to its heading itself. */
  headingRef?: RefObject<HTMLHeadingElement | null>
  /** The screen's controls, at the right. The phone's row has room for three icon buttons. */
  children?: ReactNode
}

/**
 * The header of a screen that has a title (DESIGN components.top-strip,
 * components.phone-header; FEN-322): in the frame's top strip, or in
 * the phone's header row.
 */
export function ScreenHeader({ tile = true, cover = false, children, ...what }: ScreenHeaderProps) {
  const bar = useTopBar()
  const phone = useContext(PhoneHeaderContext)
  if (!bar) {
    if (what.area) return null
    // Outside the frame, such as in the plain shell, it is a part of the content.
    if (!phone) return <header className={styles.onPhone}><What {...what} />{children}</header>
    return (
      <>
        {phone.title && createPortal(
          <div className={styles.onPhone} data-cover-place={cover || undefined}><What {...what} tooltip /></div>,
          phone.title,
        )}
        {phone.actions && children && createPortal(children, phone.actions)}
      </>
    )
  }
  return (
    <>
      {bar.start && createPortal(
        <div className={styles.inStrip} data-no-tile={!tile || undefined} data-cover-place={cover || undefined}>
          <What {...what} tooltip />
        </div>,
        bar.start,
      )}
      {bar.end && children && createPortal(children, bar.end)}
    </>
  )
}

/** The title and the summary. Apart, so that the heading is there when the effects for its focus run. */
function What({ id, title, summary, summaryTestId, headingRef, focus = 'always', area, tooltip }: Omit<ScreenHeaderProps, 'tile' | 'cover' | 'children'> & { tooltip?: boolean }) {
  const own = useRef<HTMLHeadingElement>(null)
  const heading = headingRef ?? own
  // What takes no focus gives the hook an empty ref.
  const none = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(focus === 'always' ? heading : none)
  useInitialHeadingFocus(focus === 'once' ? heading : none)
  if (area) return <div className={styles.what}><p className={classes(displayTitle.title, styles.title)}>{title}</p></div>
  return (
    <div className={styles.what}>
      <h1 className={classes(displayTitle.title, styles.title)} id={id} ref={heading} tabIndex={focus === 'never' ? undefined : -1} title={tooltip ? title : undefined}>
        {title}
      </h1>
      {summary && <p className={styles.summary} data-testid={summaryTestId}>{summary}</p>}
    </div>
  )
}
