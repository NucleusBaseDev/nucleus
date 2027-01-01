import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState, type KeyboardEvent, type RefObject } from 'react'
import { actorName } from '../../data/activity'
import { ApiError } from '../../data/client'
import { addComment, commentErrorCopy, commentsKeys, emptyComment, eventText, ownCommentStep, restoreComment, trashComment, useTimeline, type TimelineEntry } from '../../data/comments'
import { EMPTY_DOC } from '../../data/issues'
import { relativeTime } from '../../data/history'
import { useIssues } from '../../data/issuesHooks'
import { markdownToDoc } from '../../data/paste'
import { useSession } from '../../data/queries'
import { NucleusEditor } from '../../editor/Editor'
import type { Doc } from '../../editor/schema/model'
import { announce } from '../../ui/announce'
import { ActivityIcon, SparkIcon } from '../../ui/icons'
import { useEditorFilesFor } from '../files'
import { useEditorLinksFor } from '../links'
import { Avatar } from './IssueAtoms'
import { Kbd } from '../../ui/Kbd'
import section from '../../ui/itemSection.module.css'
import rowNote from '../../ui/rowNote.module.css'
import button from '../../ui/button.module.css'
import styles from './Timeline.module.css'

/**
 * The issue's Activity section (FR-48; DESIGN Issue view → Timeline,
 * Agent comment, Comment composer): comments and the issue's activity in one
 * stream, oldest first, opening at the newest entries with older ones a
 * click away. An agent's comment reads "User (Client)" with an AGENT tag.
 * A comment's author or an admin may trash it. `composer`: the comment box is
 * below it (for editors; on the phone the screen pins it at the bottom).
 */
export function Timeline({ orgId, issueId, revision, composer }: { orgId: string; issueId: string; revision: number; composer: boolean }) {
  const { query, entries, hasOlder, loadOlder } = useTimeline(orgId, issueId)
  useRefreshOnRevision(orgId, issueId, revision)

  return (
    <section className={styles.timeline} aria-labelledby={`timeline-${issueId}`} data-testid="timeline">
      <h2 className={`${section.sectionLabel} ${styles.heading}`} id={`timeline-${issueId}`}>Activity</h2>
      {hasOlder && (
        <button type="button" className={`${button.quietButton} ${styles.older}`} onClick={loadOlder} disabled={query.isFetchingNextPage} data-testid="timeline-older">
          {query.isFetchingNextPage ? 'Loading older activity…' : 'Show older activity'}
        </button>
      )}
      {query.isError && !query.data && (
        <p role="alert" className={`${rowNote.note} ${rowNote.error}`}>
          Activity could not be loaded. <button type="button" className={button.quietButton} onClick={() => void query.refetch()}>Retry</button>
        </p>
      )}
      <ol className={styles.stream} aria-label="Comments and activity">
        {entries.map((e) => (e.kind === 'comment' ? <Comment key={e.id} orgId={orgId} issueId={issueId} entry={e} /> : <Event key={e.id} entry={e} />))}
      </ol>
      {composer && <CommentComposer orgId={orgId} issueId={issueId} />}
    </section>
  )
}

/** A field change elsewhere (this tab, another, an agent) moves the revision: its event joins the stream. */
function useRefreshOnRevision(orgId: string, issueId: string, revision: number) {
  const qc = useQueryClient()
  const seen = useRef(revision)
  useEffect(() => {
    if (revision === seen.current) return
    const own = ownCommentStep(issueId, seen.current, revision)
    seen.current = revision
    if (own) return
    const t = setTimeout(() => void qc.invalidateQueries({ queryKey: commentsKeys.timeline(orgId, issueId) }), 400)
    return () => clearTimeout(t)
  }, [revision, qc, orgId, issueId])
}

function When({ at }: { at: string }) {
  return (
    <time dateTime={at} title={new Date(at).toLocaleString()}>
      {relativeTime(at)}
    </time>
  )
}

function AgentTag() {
  return (
    <span className={styles.agentTag}>
      <SparkIcon size={10} /> Agent
    </span>
  )
}

function Event({ entry }: { entry: TimelineEntry }) {
  return (
    <li className={styles.event} data-testid="timeline-event">
      <span className={styles.eventIcon} aria-hidden="true">
        <ActivityIcon size={12} />
      </span>
      <span className={styles.eventText}>
        <b>{entry.actorKind === 'agent' ? entry.actorLabel : actorName(entry)}</b> {eventText(entry)}
      </span>
      {entry.actorKind === 'agent' && <AgentTag />}
      <When at={entry.at} />
    </li>
  )
}

function Comment({ orgId, issueId, entry }: { orgId: string; issueId: string; entry: TimelineEntry }) {
  const qc = useQueryClient()
  const issues = useIssues()
  const links = useEditorLinksFor(orgId)
  const files = useEditorFilesFor(orgId, { kind: 'issue', id: issueId })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const agent = entry.actorKind === 'agent'
  const name = agent ? actorName(entry) : entry.actorLabel
  const trash = async () => {
    setBusy(true)
    setError('')
    try {
      await trashComment(qc, issues, orgId, issueId, entry.id)
      announce('Comment moved to the trash')
    } catch (err) {
      setError(commentErrorCopy(err instanceof ApiError ? err : { code: 'unavailable' }))
    }
    setBusy(false)
  }
  const undo = async () => {
    setBusy(true)
    setError('')
    try {
      await restoreComment(qc, issues, orgId, issueId, entry.id)
      announce('Comment restored')
    } catch (err) {
      setError(commentErrorCopy(err instanceof ApiError ? err : { code: 'unavailable' }))
    }
    setBusy(false)
  }
  if (entry.trashed) {
    // Right after trashing, its place offers Undo (until the timeline is next read).
    return (
      <li className={styles.event} data-testid="comment-trashed">
        <span className={styles.eventIcon} aria-hidden="true">
          <ActivityIcon size={12} />
        </span>
        <span className={styles.eventText}>Comment by {entry.actorLabel} moved to the trash.</span>
        <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => void undo()} disabled={busy} data-testid="comment-undo">
          Undo
        </button>
        {error && (
          <span className={`${rowNote.note} ${rowNote.error}`} role="alert">
            {error}
          </span>
        )}
      </li>
    )
  }
  return (
    <li className={styles.comment} data-agent={agent || undefined} data-pending={entry.pending || undefined} data-testid="comment">
      <span className={styles.avatar}>
        <Avatar className={styles.face} name={name} userId={entry.actorId} />
        {agent && (
          <span className={styles.spark} aria-hidden="true">
            <SparkIcon size={9} />
          </span>
        )}
      </span>
      <div className={styles.bubble}>
        <div className={styles.header}>
          <b data-testid="comment-author">{entry.actorLabel}</b>
          {agent && <AgentTag />}
          {entry.pending && <span className={styles.state}>Posting…</span>}
          <When at={entry.at} />
          {entry.canTrash && !entry.pending && (
            <button type="button" className={`${button.ghostButton} ${button.smallButton} ${styles.trash}`} onClick={() => void trash()} disabled={busy} aria-label={`Trash comment by ${entry.actorLabel}`}>
              Trash comment
            </button>
          )}
        </div>
        <div className={styles.commentText}>
          <NucleusEditor initial={(entry.body as Doc | undefined) ?? EMPTY_DOC} label={`Comment by ${entry.actorLabel}`} links={links} files={files} readOnly live testId="comment-body" />
        </div>
        {error && (
          <p className={`${rowNote.note} ${rowNote.error}`} role="alert">
            {error}
          </p>
        )}
      </div>
    </li>
  )
}

/** Tells the box that scrolls how much of its bottom the pinned composer covers, so focus and scroll targets stop above it. */
function useCoveredHeight(ref: RefObject<HTMLElement | null>, pinned: boolean) {
  useEffect(() => {
    const el = ref.current
    const box = el?.closest<HTMLElement>('[data-content-box]')
    if (!pinned || !el || !box) return
    const watch = new ResizeObserver(() => box.style.setProperty('--composer-height', `${el.offsetHeight}px`))
    watch.observe(el)
    return () => {
      watch.disconnect()
      box.style.removeProperty('--composer-height')
    }
  }, [ref, pinned])
}

/**
 * The comment box: the editor's formatting, ⌘↵ (Ctrl+Enter) or Post sends.
 * `pinned`: it stays at the bottom of the screen (phone; not while the issue is
 * edited, so it never covers the text being written).
 */
export function CommentComposer({ orgId, issueId, pinned = false }: { orgId: string; issueId: string; pinned?: boolean }) {
  const links = useEditorLinksFor(orgId, issueId)
  const files = useEditorFilesFor(orgId, { kind: 'issue', id: issueId })
  const root = useRef<HTMLDivElement>(null)
  useCoveredHeight(root, pinned)
  const { user, initial, editorKey, idle, canPost, focus, error, post, onKey, onChange, setPending } = useComposer(orgId, issueId)
  return (
    <div ref={root} className={styles.composer} data-pinned={pinned || undefined} data-idle={idle || undefined} data-testid="comment-composer">
      <span className={styles.avatar}>
        <Avatar className={styles.face} name={user?.username ?? ''} userId={user?.id ?? ''} />
      </span>
      <div className={styles.composerBox} onKeyDownCapture={onKey}>
        <div className={styles.field} data-focus-ring="within" data-testid="composer-field">
          <NucleusEditor
            key={editorKey}
            initial={initial}
            label="Write a comment"
            links={links}
            files={files}
            pasteMarkdown={markdownToDoc}
            focusRequest={focus}
            testId="comment-editor"
            onChange={onChange}
            onPendingChange={setPending}
          />
          <span className={styles.hint} aria-hidden="true">
            Write a comment
          </span>
        </div>
        <div className={styles.actions}>
          <Kbd aria-hidden="true">⌘↵</Kbd>
          <button type="button" className={button.smallPrimary} onClick={() => void post()} disabled={!canPost} aria-keyshortcuts="Meta+Enter Control+Enter" data-testid="comment-post">
            Post
          </button>
        </div>
        {error && (
          <p className={`${rowNote.note} ${rowNote.error}`} role="alert" data-testid="comment-error">
            {error}
          </p>
        )}
      </div>
    </div>
  )
}

/** The comment being written, and posting it. */
function useComposer(orgId: string, issueId: string) {
  const qc = useQueryClient()
  const issues = useIssues()
  const user = useSession().data?.user
  const read = useRef<(() => Doc) | null>(null)
  const [initial, setInitial] = useState<Doc>(EMPTY_DOC)
  const [editorKey, setEditorKey] = useState(0)
  const [empty, setEmpty] = useState(true)
  // An upload or Markdown paste still in flight would be left out of the comment.
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const [focus, setFocus] = useState(0)

  const post = async () => {
    if (pending) {
      announce('Wait until the upload or paste finishes, then post.')
      return
    }
    const body = read.current?.() ?? initial
    if (emptyComment(body)) return
    setError('')
    // The box clears at once; a refusal puts the text back.
    read.current = null
    setInitial(EMPTY_DOC)
    setEmpty(true)
    setEditorKey((k) => k + 1)
    setFocus((f) => f + 1)
    try {
      await addComment(qc, issues, orgId, issueId, body, { id: user?.id ?? '', name: user?.username ?? '' })
      announce('Comment posted')
    } catch (err) {
      setInitial(body)
      setEmpty(false)
      setEditorKey((k) => k + 1)
      setError(commentErrorCopy(err instanceof ApiError ? err : { code: 'unavailable' }))
    }
  }
  const onKey = (e: KeyboardEvent) => {
    // Keys of a dialog opened from the text (an image) come here too, but aren't meant for the comment.
    if (!e.currentTarget.contains(e.target as Node)) return
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey) {
      e.preventDefault()
      e.stopPropagation()
      void post()
    }
  }
  const onChange = (r: () => Doc) => {
    read.current = r
    setEmpty(emptyComment(r()))
  }
  /** Nothing is written, on its way or refused. */
  const idle = empty && !pending && !error
  return { user, initial, editorKey, idle, canPost: !empty && !pending, focus, error, post, onKey, onChange, setPending }
}
