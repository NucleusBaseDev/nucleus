import { useRef, type ReactNode } from 'react'
import type { ChoiceMarks, MarkedChoices } from '../../data/choiceMarks'
import type { PageChoicesJSON } from '../../data/client'
import { useKb, useKbVersion, useMarkedChoices } from '../../data/kbHooks'
import { useSession } from '../../data/queries'
import { announce } from '../../ui/announce'
import { Button } from '../../ui/Button'
import { DateText } from '../../ui/DateText'
import { CheckIcon } from '../../ui/icons'
import styles from './ChoicesPanel.module.css'

/** What the panel needs of the marks, of pages and of issues alike. */
type Marks = Pick<ChoiceMarks<PageChoicesJSON>, 'markDone' | 'waiting'>

/** Who finished and when, and whether that still holds for the choices on the screen. */
function finished({ mark, of }: MarkedChoices, choices: string, userId: string | undefined, waiting: boolean): ReactNode {
  if (!mark) return null
  const yours = mark.kind === 'user' && mark.userId === userId
  const who = <>{yours ? 'You' : mark.by} finished choosing <DateText at={mark.at} afterWord tabStop /></>
  if (!mark.current || of !== choices) return <>{who}, but a choice has changed since.</>
  if (!yours) return <>{who}.</>
  return <>{who}. {waiting ? 'Your agent sees it once it is saved.' : 'Your agent can see it.'}</>
}

type Props = {
  orgId: string
  kind: 'page' | 'issue'
  id: string
  /** The choices on the screen, from the editor; null without a choice list. */
  choices: string | null
  marks: Marks
  canEdit: boolean
  /** Why they can't be marked now (choicesHeldBy). */
  unavailable?: string
  /** Hands what the editor holds to the queue: the mark goes after it. */
  flush: () => void
}

/**
 * "I'm done choosing" at the top of a page or a description with a choice list,
 * and who finished and when. Changed choices can be finished again. Who may only
 * read sees the mark, not the button.
 */
export function ChoicesPanel({ choices, ...rest }: Props) {
  return choices ? <Panel {...rest} choices={choices} /> : null
}

function Panel({ orgId, kind, id, choices, marks, canEdit, unavailable, flush }: Props & { choices: string }) {
  const kb = useKb()
  useKbVersion()
  const user = useSession().data?.user
  const marked = useMarkedChoices(orgId, kind, id)
  const panel = useRef<HTMLDivElement>(null)

  const waiting = marks.waiting(id)
  const current = !!marked?.mark?.current && marked.of === choices
  const failed = waiting?.state === 'failed'
  const offered = canEdit && !current
  const said = marked && finished(marked, choices, user?.id, !!waiting)
  if (!offered && !said) return null

  const done = () => {
    if (!user) return
    flush()
    marks.markDone(orgId, id, choices, user)
    announce('You finished choosing.')
    // The button goes: the words that take its place are read on from.
    panel.current?.focus()
  }
  return (
    <div ref={panel} className={styles.panel} role="group" aria-label="Choices" tabIndex={-1} data-testid="choices-panel" data-state={current ? 'done' : said ? 'changed' : 'open'}>
      {offered && (
        <Button kind="main" onClick={done} unavailable={unavailable}>
          <CheckIcon size={16} /> I’m done choosing
        </Button>
      )}
      <p className={styles.words}>{said || 'Tells your agent that your choices are final.'}</p>
      {failed && (
        <Button size="small" onClick={() => kb.retry(waiting.commandId)}>
          Try again
        </Button>
      )}
      {offered && marked?.problem && <p className={styles.problem} data-testid="choices-problem">{marked.problem}</p>}
    </div>
  )
}
