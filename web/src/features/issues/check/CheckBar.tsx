import { useId, useRef, type RefObject } from 'react'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { BottomSheet } from '../../../ui/BottomSheet'
import { Button } from '../../../ui/Button'
import { CheckIcon } from '../../../ui/icons'
import { useIsPhone } from '../../../ui/useIsPhone'
import { BottomBar } from '../BottomBar'
import { isRepeat } from './isRepeat'
import { SendBackForm } from './SendBackForm'
import { useAccept } from './useAccept'
import { useSendBack } from './useSendBack'
import styles from './CheckBar.module.css'

/**
 * Accept and Send back, in place of the comment box of an issue that waits for a
 * person. Send back asks what is missing: in the bar, on the phone in a sheet.
 * `asking` is the screen's, so that the text being written stays when the status
 * changes meanwhile.
 */
export function CheckBar({ orgId, issue, project, pinned, asking, onAsking, headingRef }: {
  orgId: string
  issue: IssueRow
  project: ProjectRow
  pinned: boolean
  asking: boolean
  onAsking: (asking: boolean) => void
  /** Takes the focus once the issue is accepted or sent back and stays open, when the bar goes. */
  headingRef: RefObject<HTMLHeadingElement | null>
}) {
  const phone = useIsPhone()
  const accept = useAccept(orgId, issue, project, () => headingRef.current?.focus({ preventScroll: true }))
  const back = useSendBack(orgId, issue, project)
  const sendBack = useRef<HTMLButtonElement>(null)
  const sent = useRef(false)
  const hint = useId()
  const cancel = () => {
    if (back.busy) return
    onAsking(false)
    // The bar draws its buttons again first. The sheet gives the focus back itself.
    if (!phone) requestAnimationFrame(() => sendBack.current?.focus({ preventScroll: true }))
  }
  const send = async () => {
    if (!(await back.send())) return
    sent.current = true
    onAsking(false)
    headingRef.current?.focus({ preventScroll: true })
  }
  const form = <SendBackForm back={back} onSend={() => void send()} onCancel={cancel} />
  return (
    <BottomBar pinned={pinned} className={styles.bar} role="group" aria-label="Accept or send back" data-testid="check-bar">
      {asking && !phone ? form : (
        <>
          <Button kind="main" onClick={(e) => { if (!isRepeat(e)) accept.accept() }} unavailable={accept.to ? undefined : 'This project has no status for finished work.'} aria-describedby={accept.to && hint}>
            <CheckIcon size={16} /> Accept
          </Button>
          <Button ref={sendBack} onClick={() => onAsking(true)} unavailable={back.to ? undefined : 'This project has no status to send it back to.'}>Send back</Button>
          {accept.to && <span id={hint} className={styles.hint}>Accept moves it to {accept.to.name}</span>}
        </>
      )}
      {asking && phone && (
        <BottomSheet title="What is missing?" testId="send-back-sheet" onClose={cancel} returnFocus={() => (sent.current ? headingRef : sendBack).current?.focus({ preventScroll: true })}>
          {form}
        </BottomSheet>
      )}
    </BottomBar>
  )
}
