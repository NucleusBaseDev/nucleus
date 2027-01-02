import { useId, type ReactNode, type RefObject } from 'react'
import { AreaHeading } from '../../ui/AreaHeading'
import { useScreenTitle } from '../../ui/screenTitle'
import settingsScreen from './settingsScreen.module.css'

/** A settings screen: the level path when it has one, its heading, which takes the focus and names the tab, what it is for, and its content. */
export function SettingsScreen({ title, path, action, lead, testId, headingRef, children }: {
  title: string
  /** The level path and what stands beside it. */
  path?: ReactNode
  /** The screen's main button, beside the heading. */
  action?: ReactNode
  lead?: ReactNode
  testId: string
  headingRef?: RefObject<HTMLHeadingElement | null>
  children: ReactNode
}) {
  const id = useId()
  useScreenTitle(title)
  return (
    <section className={settingsScreen.settingsScreen} aria-labelledby={id} data-testid={testId}>
      {path && <div className={settingsScreen.screenPath}>{path}</div>}
      <AreaHeading id={id} title={title} headingRef={headingRef}>{action}</AreaHeading>
      {lead && <p className={settingsScreen.screenLead}>{lead}</p>}
      {children}
    </section>
  )
}
