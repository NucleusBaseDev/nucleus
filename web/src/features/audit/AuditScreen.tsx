import { useRef, useState } from 'react'
import { useAudit, type AuditEvent } from '../../data/audit'
import { ApiError } from '../../data/client'
import { useSession } from '../../data/queries'
import { Button } from '../../ui/Button'
import { DateText } from '../../ui/DateText'
import { useHeadingFocus } from '../../ui/focus'
import { useScreenTitle } from '../../ui/screenTitle'
import listScreen from '../../ui/listScreen.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './AuditScreen.module.css'

const eventNames: Record<string, string> = {
  sign_in: 'Sign-in',
  sign_in_failed: 'Failed sign-in',
  sign_in_rate_limited: 'Sign-in rate limited',
  sign_in_local_unlock: 'Sign-in unlocked',
  root_org_access: 'Root accessed organization',
  org_created: 'Organization created',
  org_trashed: 'Organization trashed',
  org_restored: 'Organization restored',
  org_purged: 'Organization permanently deleted',
  container_purged: 'Container permanently deleted',
  item_purged: 'Item permanently deleted',
  create_org_granted: 'Organization creation granted',
  create_org_revoked: 'Organization creation revoked',
  user_deactivated: 'User deactivated',
  user_activated: 'User activated',
}

function label(kind: string) {
  return kind.charAt(0).toUpperCase() + kind.slice(1).replaceAll('_', ' ')
}

function context(event: AuditEvent) {
  const target = event.targetKind === 'org' ? 'Organization' : label(event.targetKind)
  const parts = [
    event.username && event.username !== event.actor && '@' + event.username,
    event.role && label(event.role),
    event.name,
    event.targetId && target + ' ' + event.targetId,
    event.orgId && event.orgId !== event.targetId && 'Organization ' + event.orgId,
    event.setting,
    event.via && 'via ' + event.via,
  ]
  return parts.filter(Boolean).join(' · ') || target
}

function AuditRow({ event }: { event: AuditEvent }) {
  return (
    <li className={styles.auditRow}>
      <div>
        <strong>{eventNames[event.kind] ?? label(event.kind)}</strong>
        <div className={styles.eventContext}>{context(event)}</div>
      </div>
      <span>
        <span className={srOnly.srOnly}>Actor </span>
        {event.actor ?? label(event.actorKind)}
        {event.actor && event.actorKind === 'agent' && ' (agent)'}
      </span>
      <DateText at={event.at} exact />
    </li>
  )
}

export function AuditScreen() {
  const session = useSession()
  const user = session.data?.user
  const [cursors, setCursors] = useState<string[]>([])
  const audit = useAudit(user?.root ? user.id : undefined, cursors.at(-1) ?? '')
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  useScreenTitle('Audit log')
  const denied = !user?.root || (audit.error instanceof ApiError && [401, 403, 404].includes(audit.error.status))
  const next = audit.data?.nextCursor

  function changePage(pages: string[]) {
    setCursors(pages)
    heading.current?.focus()
  }

  function content() {
    if (session.isPending) return <p role="status">Loading audit log…</p>
    if (denied) return <p role="alert">Only root can view the audit log.</p>
    if (audit.isPending) return <p role="status">Loading audit log…</p>
    if (audit.isError) {
      return (
        <div role="alert">
          Couldn’t load the audit log.{' '}
          <Button onClick={() => void audit.refetch()}>Retry</Button>
        </div>
      )
    }
    return (
      <>
        {audit.data.events.length ? (
          <ol className={listScreen.entryList} aria-label="Audit events">
            {audit.data.events.map((event) => <AuditRow key={event.id} event={event} />)}
          </ol>
        ) : <p role="status">No audit events yet.</p>}
        {(cursors.length > 0 || next) && (
          <nav className={styles.auditPages} aria-label="Audit log pages">
            <Button unavailable={cursors.length ? undefined : 'These are the newest events.'} onClick={() => changePage(cursors.slice(0, -1))}>Newer</Button>
            <span role="status">Page {cursors.length + 1}</span>
            <Button unavailable={next ? undefined : 'There are no older events.'} onClick={() => next && changePage([...cursors, next])}>Older</Button>
          </nav>
        )}
      </>
    )
  }

  return (
    <section className={listScreen.listScreen} aria-labelledby="audit-title" data-testid="audit-screen">
      <header className={listScreen.listScreenHead}>
        <h1 className={listScreen.listScreenTitle} id="audit-title" ref={heading} tabIndex={-1}>Audit log</h1>
        <p className={listScreen.listScreenLead}>Security and administration events across this instance, newest first.</p>
      </header>
      {content()}
    </section>
  )
}
