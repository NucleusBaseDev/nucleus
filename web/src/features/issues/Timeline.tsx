import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState, type FocusEvent, type KeyboardEvent } from 'react'
import { actorName } from '../../data/activity'
import { lastChange, useRuns } from '../../data/changeRuns'
import { changeLines, historyWords, sentence } from '../../data/changeWords'
import { ApiError } from '../../data/client'
import { addComment, commentErrorCopy, commentsKeys, emptyComment, ownCommentStep, restoreComment, trashComment, useTimeline, type TimelineEntry } from '../../data/comments'
import { EMPTY_DOC } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { markdownToDoc } from '../../data/paste'
import { useSession } from '../../data/queries'
import { NucleusEditor } from '../../editor/Editor'
import type { Doc } from '../../editor/schema/model'
import { Button } from '../../ui/Button'
import { ChangeLines } from '../../ui/ChangeLines'
import { DateText } from '../../ui/DateText'
import { announce } from '../../ui/announce'
import { ActivityIcon, ChevronDownIcon, SparkIcon } from '../../ui/icons'
import { useEditorFilesFor } from '../files'
import { useEditorLinksFor } from '../links'
import { Avatar } from '../../ui/Avatar'
import { Kbd } from '../../ui/Kbd'
import { KeepPlace } from '../../ui/KeepPlace'
import { BottomBar } from './BottomBar'
import section from '../../ui/itemSection.module.css'
import rowNote from '../../ui/rowNote.module.css'
import styles from './Timeline.module.css'

/**
 * The issue's Activity section (FR-48; DESIGN Issue view → Timeline,
 * Agent comment, Comment composer): comments and the issue's activity in one
 * stream, oldest first, opening at the newest entries with older ones a
 * click away. What one person or agent changes in a row is one line, which
 * opens to each change (FEN-327). An agent reads "User (Client)".
 * A comment's author or an admin may trash it. The screen has the comment box
 * at its bottom.
 */
export function Timeline({ orgId, issueId, revision }: { orgId: string; issueId: string; revision: number }) {
  const { query, entries, hasOlder, loadOlder } = useTimeline(orgId, issueId)
  const runs = useRuns(entries)
  useRefreshOnRevision(orgId, issueId, revision)

  return (
    <section className={styles.timeline} aria-labelledby={`timeline-${issueId}`} data-testid="timeline">
      <h2 className={`${section.sectionLabel} ${styles.heading}`} id={`timeline-${issueId}`}>Activity</h2>
      {hasOlder && (
        <Button kind="quiet" size="small" className={styles.older} onClick={loadOlder} busy={query.isFetchingNextPage} busyLabel="Loading older activity…" data-testid="timeline-older">
          Show older activity
        </Button>
      )}
      {query.isError && !query.data && (
        <p role="alert" className={`${rowNote.note} ${rowNote.error}`}>
          Activity could not be loaded. <Button kind="quiet" size="small" onClick={() => void query.refetch()}>Retry</Button>
        </p>
      )}
      <KeepPlace rows={entries.map((e) => e.id).join()}>
        <ol className={styles.stream} aria-label="Comments and activity">
          {runs.map(({ key, entries: [first, ...rest] }) =>
            first.kind === 'comment' ? <Comment key={key} orgId={orgId} issueId={issueId} entry={first} /> : <Run key={key} entries={[first, ...rest]} />)}
        </ol>
      </KeepPlace>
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

function AgentTag() {
  return (
    <span className={styles.agentTag}>
      <SparkIcon size={10} /> Agent
    </span>
  )
}

/** What one person or agent changed in a row, oldest first: one line, at the time of the last change. */
function Run({ entries }: { entries: TimelineEntry[] }) {
  const id = useId()
  const [open, setOpen] = useState(false)
  const last = entries[entries.length - 1]
  const lines = entries.flatMap((e) => changeLines(e, true).map((said, i) => ({ key: `${e.id}.${i}`, words: sentence(said, 'the issue'), end: <DateText at={e.updatedAt ?? e.at} /> })))
  const said = historyWords(entries)
  // One change opens too where its line had to shorten it.
  const opens = lines.length > 1 || lines[0].words !== said
  const text = (
    <>
      <b>{last.actorKind === 'agent' ? last.actorLabel : actorName(last)}</b> {said}
    </>
  )
  return (
    <li className={styles.event} data-keeps-place="" data-testid="timeline-event">
      <EventIcon agent={last.actorKind === 'agent'} />
      {opens ? (
        <button type="button" className={styles.run} aria-expanded={open} aria-controls={open ? id : undefined} onClick={() => setOpen(!open)}>
          {text} <ChevronDownIcon size={13} />
        </button>
      ) : (
        <span className={styles.eventText}>{text}</span>
      )}
      <DateText at={lastChange(entries)} />
      {opens && open && <ChangeLines id={id} lines={lines} className={styles.runLines} />}
    </li>
  )
}

function EventIcon({ agent = false }: { agent?: boolean }) {
  return (
    <span className={styles.eventIcon} aria-hidden="true">
      <ActivityIcon size={14} />
      {agent && (
        <span className={styles.spark}>
          <SparkIcon size={9} />
        </span>
      )}
    </span>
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
      <li className={styles.event} data-keeps-place="" data-testid="comment-trashed">
        <EventIcon />
        <span className={styles.eventText}>Comment by {entry.actorLabel} moved to the trash.</span>
        <Button size="small" onClick={() => void undo()} busy={busy} data-testid="comment-undo">
          Undo
        </Button>
        {error && (
          <span className={`${rowNote.note} ${rowNote.error}`} role="alert">
            {error}
          </span>
        )}
      </li>
    )
  }
  return (
    <li className={styles.comment} data-keeps-place="" data-agent={agent || undefined} data-pending={entry.pending || undefined} data-testid="comment">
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
          <DateText at={entry.at} />
          {entry.canTrash && !entry.pending && (
            <Button size="small" className={styles.trash} onClick={() => void trash()} busy={busy} aria-label={`Trash comment by ${entry.actorLabel}`}>
              Trash comment
            </Button>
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

/**
 * The comment box: the editor's formatting, ⌘↵ (Ctrl+Enter) or Post sends.
 * `pinned`: it stays at the bottom of the content box (not while the issue is
 * edited, so it never covers the text being written).
 */
export function CommentComposer({ orgId, issueId, pinned = false, onWriting }: {
  orgId: string
  issueId: string
  pinned?: boolean
  /** Whether it holds a comment that isn't saved yet: then nothing may take its place. */
  onWriting?: (writing: boolean) => void
}) {
  const links = useEditorLinksFor(orgId, issueId)
  const files = useEditorFilesFor(orgId, { kind: 'issue', id: issueId })
  const { user, initial, editorKey, idle, posting, canPost, uploading, focus, error, post, onKey, onChange, setPending } = useComposer(orgId, issueId)
  const root = useRef<HTMLDivElement>(null)
  const writing = !idle || posting
  const wasPosting = useRef(false)
  useEffect(() => {
    // Emptied while still in it: more may follow, so it is let go when the focus leaves.
    const posted = wasPosting.current && !posting
    wasPosting.current = posting
    if (writing) onWriting?.(true)
    else if (posted || !root.current?.contains(document.activeElement)) onWriting?.(false)
  }, [writing, posting, onWriting])
  const onBlur = (e: FocusEvent) => { if (!writing && !e.currentTarget.contains(e.relatedTarget)) onWriting?.(false) }
  return (
    <BottomBar ref={root} onBlur={onBlur} className={styles.composer} pinned={pinned} data-idle={idle || undefined} data-testid="comment-composer">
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
          <Button kind="main" size="small" onClick={() => void post()} unavailable={canPost ? undefined : uploading ? 'Wait until the upload or paste finishes.' : 'Write a comment first.'} aria-keyshortcuts="Meta+Enter Control+Enter" data-testid="comment-post">
            Post
          </Button>
        </div>
        {error && (
          <p className={`${rowNote.note} ${rowNote.error}`} role="alert" data-testid="comment-error">
            {error}
          </p>
        )}
      </div>
    </BottomBar>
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
  const [posting, setPosting] = useState(false)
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
    setPosting(true)
    try {
      await addComment(qc, issues, orgId, issueId, body, { id: user?.id ?? '', name: user?.username ?? '' })
      announce('Comment posted')
    } catch (err) {
      setInitial(body)
      setEmpty(false)
      setEditorKey((k) => k + 1)
      setError(commentErrorCopy(err instanceof ApiError ? err : { code: 'unavailable' }))
    }
    setPosting(false)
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
  return { user, initial, editorKey, idle, posting, canPost: !empty && !pending, uploading: pending, focus, error, post, onKey, onChange, setPending }
}
