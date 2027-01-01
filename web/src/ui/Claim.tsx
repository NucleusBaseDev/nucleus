import { useNow } from './clock'
import { formatSpan } from './dates'
import { ClockIcon } from './icons'
import { Pill } from './Pill'
import srOnly from './srOnly.module.css'
import styles from './Claim.module.css'

/** How long a holder may write nothing before the claim is quiet, as on the server (issues.QuietAfter). */
const QUIET_AFTER_MS = 12 * 3_600_000

type Props = {
  /** Who has the issue, as the server names them. A long name is shortened, the time never. */
  holder: string
  /** When they claimed it. */
  claimedAt: string
  /** When they last changed the issue. */
  lastWriteAt: string
}

/**
 * Who works on an issue and for how long ("Claude Code, 40 min"), or, once
 * they have changed nothing for 12 hours, "Quiet for 26 h". It turns from one
 * to the other by itself.
 */
export function Claim({ holder, claimedAt, lastWriteAt }: Props) {
  const quiet = useNow((now) => now.getTime() - Date.parse(lastWriteAt) >= QUIET_AFTER_MS)
  const span = useNow((now) => formatSpan(new Date(quiet ? lastWriteAt : claimedAt), now))
  if (quiet) {
    return (
      <span className={styles.quiet} data-testid="claim" data-quiet="">
        <Pill tone="quiet" icon={<ClockIcon size={13} />}>Quiet for {span}<span className={srOnly.srOnly}>, claimed by {holder}</span></Pill>
      </span>
    )
  }
  return (
    <span className={styles.claim} data-testid="claim">
      <span className={styles.dot} aria-hidden="true" />
      <span className={styles.holder} data-testid="claim-holder">{holder}</span>
      <span className={styles.time}>, {span}</span>
    </span>
  )
}
