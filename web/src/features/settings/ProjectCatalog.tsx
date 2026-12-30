import { Dialog } from 'radix-ui'
import { useId, useState, type FormEvent, type ReactNode } from 'react'
import { useCan } from '../../data/access'
import { ApiError, command, LABEL_COLORS, newId, type LabelColor, type LabelJSON, type ProjectWrittenJSON, type StatusCategory } from '../../data/client'
import { orderStatuses, orderTypes, type ProjectRow } from '../../data/issues'
import { useIssueList, useIssues } from '../../data/issuesHooks'
import { announce } from '../../ui/announce'
import { ChevronDownIcon, ChevronUpIcon, CloseIcon, LockIcon, PlusIcon } from '../../ui/icons'
import { LabelDot } from '../../ui/LabelDot'
import { StatusIcon } from '../../ui/StatusIcon'
import { LABEL_COLOR_NAME } from '../../ui/labelColors'
import settingsScreen from './settingsScreen.module.css'
import editableRow from './editableRow.module.css'
import nativeSelect from './nativeSelect.module.css'
import button from '../../ui/button.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import rowList from '../../ui/rowList.module.css'
import styles from './ProjectCatalog.module.css'

const MAX_NAME = 30
const categoryName: Record<StatusCategory, string> = { backlog: 'Backlog', unstarted: 'To do', started: 'In progress', done: 'Done' }
const categories: StatusCategory[] = ['backlog', 'unstarted', 'started', 'done']

type Kind = 'status' | 'type' | 'label'
const kindName: Record<Kind, string> = { status: 'status', type: 'issue type', label: 'label' }

/** The words for a refused catalog command (BEN-24, BEN-38). */
function errorCopy(err: unknown, kind: Kind, name?: string): string {
  if (!(err instanceof ApiError)) return 'Couldn’t save. Try again.'
  const reason = typeof err.details?.reason === 'string' ? err.details.reason : ''
  const n = typeof err.details?.issues === 'number' ? err.details.issues : 0
  switch (reason) {
    case 'name_taken':
      return `This project already has a ${kindName[kind]} with that name.`
    case 'name_empty':
      return 'Give it a name.'
    case 'name_long':
      return `Names can be up to ${MAX_NAME} characters.`
    case 'in_use':
      return `${n} ${n === 1 ? 'issue uses' : 'issues use'} ${name ?? `this ${kindName[kind]}`}. Move ${n === 1 ? 'it' : 'them'} to another ${kindName[kind]} first.`
    case 'last':
      return `A project keeps at least one ${kindName[kind]}.`
    case 'last_done':
      return 'A project keeps at least one Done status, so issues can be closed.'
  }
  if (err.status === 0) return 'You’re offline. Try again when the connection is back.'
  if (err.code === 'forbidden' || err.code === 'not_found') return 'Only an admin of this project changes it.'
  return 'Couldn’t save. Try again.'
}

/**
 * A project's statuses, issue types and labels (FR-44, FR-45; FEN-42,
 * FEN-58), at the project level of Settings. Each change is one command;
 * admins edit, others read. Custom statuses take their colour and glyph
 * from their category (DESIGN D5).
 */
export function ProjectCatalog({ orgId, workspaceId, projectId }: { orgId: string; workspaceId: string; projectId: string }) {
  const issues = useIssues()
  const { query, project } = useIssueList(orgId, projectId)
  const canEdit = useCan(orgId, { workspaceId, projectId }, 'admin')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ kind: Kind; text: string } | null>(null)

  if (!project?.statuses) return query.isError ? <p className={hint.quietNote}>The project couldn’t be loaded.</p> : <p className={hint.quietNote}>Loading…</p>

  /** Runs one catalog command; true when it went through. */
  const run = async (kind: Kind, name: string, payload: object, done: string, subject?: string) => {
    if (busy) return false
    setBusy(true)
    setError(null)
    try {
      const res = await command<ProjectWrittenJSON>(name, { orgId, projectId, ...payload })
      issues.applyProject(orgId, res.result)
      announce(done)
      return true
    } catch (err) {
      const text = errorCopy(err, kind, subject)
      setError({ kind, text })
      announce(text, 'assertive')
      return false
    } finally {
      setBusy(false)
    }
  }
  const shared = { canEdit, busy, run, error }

  return (
    <div data-testid="project-catalog">
      {!canEdit && (
        <p className={settingsScreen.viewOnly} data-testid="catalog-viewonly">
          <LockIcon size={14} /> View only: only an admin of this project changes its statuses, types and labels.
        </p>
      )}
      <StatusSection statuses={orderStatuses(project.statuses)} {...shared} />
      <TypeSection types={orderTypes(project.types ?? [])} {...shared} />
      <LabelSection labels={project.labels ?? []} {...shared} />
    </div>
  )
}

type Shared = {
  canEdit: boolean
  busy: boolean
  run: (kind: Kind, name: string, payload: object, done: string, subject?: string) => Promise<boolean>
  error: { kind: Kind; text: string } | null
}

function Section({ title, kind, error, help, children }: { title: string; kind: Kind; error: Shared['error']; help: string; children: ReactNode }) {
  const id = useId()
  return (
    <section className={settingsScreen.settingsSection} aria-labelledby={id} data-testid={`catalog-${kind}`}>
      <h2 className={settingsScreen.sectionTitle} id={id}>
        {title}
      </h2>
      <p className={settingsScreen.sectionHelp}>{help}</p>
      {children}
      {error?.kind === kind && (
        <p className={field.fieldError} role="alert" data-testid="catalog-error">
          {error.text}
        </p>
      )}
    </section>
  )
}

/** A name edited in place: Enter or leaving saves a change, Escape puts it back. */
export function NameField({ value, label, disabled, onSave }: { value: string; label: string; disabled: boolean; onSave: (name: string) => Promise<boolean> }) {
  const [draft, setDraft] = useState(value)
  const [last, setLast] = useState(value)
  if (value !== last) {
    setLast(value)
    setDraft(value)
  }
  const commit = async () => {
    const name = draft.trim()
    if (!name || name === value) {
      setDraft(value)
      return
    }
    if (!(await onSave(name))) setDraft(value)
  }
  return (
    <input
      className={`${field.fieldInput} ${editableRow.nameInput}`}
      value={draft}
      maxLength={MAX_NAME}
      aria-label={label}
      readOnly={disabled}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={() => void commit()}
      onKeyDown={(e) => {
        if (e.key === 'Enter') {
          e.preventDefault()
          void commit()
        } else if (e.key === 'Escape') setDraft(value)
      }}
    />
  )
}

function MoveButtons({ name, up, down, busy, onMove }: { name: string; up: boolean; down: boolean; busy: boolean; onMove: (d: -1 | 1) => void }) {
  return (
    <>
      <button type="button" className={`${button.iconButton} ${editableRow.rowButton}`} aria-label={`Move ${name} up`} aria-disabled={!up || busy || undefined} onClick={() => up && !busy && onMove(-1)}>
        <ChevronUpIcon size={14} />
      </button>
      <button type="button" className={`${button.iconButton} ${editableRow.rowButton}`} aria-label={`Move ${name} down`} aria-disabled={!down || busy || undefined} onClick={() => down && !busy && onMove(1)}>
        <ChevronDownIcon size={14} />
      </button>
    </>
  )
}

function swap(ids: string[], i: number, d: number) {
  const out = [...ids]
  ;[out[i], out[i + d]] = [out[i + d], out[i]]
  return out
}

function StatusSection({ statuses, canEdit, busy, run, error }: Shared & { statuses: NonNullable<ProjectRow['statuses']> }) {
  const [name, setName] = useState('')
  const [category, setCategory] = useState<StatusCategory>('started')
  const ids = statuses.map((s) => s.id)
  const add = async (e: FormEvent) => {
    e.preventDefault()
    const n = name.trim()
    if (n && (await run('status', 'issues.CreateStatus', { statusId: newId(), name: n, category }, `Added status ${n}`))) setName('')
  }
  return (
    <Section title="Statuses" kind="status" error={error}
      help="Issues move through these. A status takes its colour and icon from its category; any Done status closes an issue. Order applies within a category.">
      <ol className={rowList.rowList}>
        {statuses.map((s, i) => (
          <li key={s.id} className={rowList.listRow} data-testid="catalog-row">
            <StatusIcon category={s.category} label={null} />
            {canEdit ? (
              <NameField value={s.name} label={`Status ${s.name} name`} disabled={busy}
                onSave={(n) => run('status', 'issues.RenameStatus', { statusId: s.id, name: n }, `Renamed ${s.name} to ${n}`)} />
            ) : (
              <span className={editableRow.rowText}>{s.name}</span>
            )}
            <span className={`${hint.monoHint} ${styles.rowCategory}`}>{categoryName[s.category]}</span>
            {canEdit && (
              <span className={rowList.rowActions}>
                {/* The list groups statuses by category: a move stays inside it. */}
                <MoveButtons name={s.name} busy={busy}
                  up={i > 0 && statuses[i - 1].category === s.category}
                  down={i < statuses.length - 1 && statuses[i + 1].category === s.category}
                  onMove={(d) => void run('status', 'issues.ReorderStatuses', { statusIds: swap(ids, i, d) }, `Moved ${s.name} ${d < 0 ? 'up' : 'down'}`)} />
                <button type="button" className={`${button.iconButton} ${editableRow.rowButton}`} aria-label={`Delete status ${s.name}`} aria-disabled={busy || undefined}
                  onClick={() => !busy && void run('status', 'issues.DeleteStatus', { statusId: s.id }, `Deleted status ${s.name}`, s.name)}>
                  <CloseIcon size={14} />
                </button>
              </span>
            )}
          </li>
        ))}
      </ol>
      {canEdit && (
        <form className={editableRow.addForm} onSubmit={(e) => void add(e)}>
          <input className={`${field.fieldInput} ${editableRow.nameInput}`} value={name} maxLength={MAX_NAME} placeholder="New status" aria-label="New status name"
            onChange={(e) => setName(e.target.value)} data-testid="new-status-name" />
          <select className={`${field.fieldInput} ${nativeSelect.nativeSelect} ${editableRow.categorySelect}`} value={category} aria-label="New status category" onChange={(e) => setCategory(e.target.value as StatusCategory)}>
            {categories.map((c) => (
              <option key={c} value={c}>
                {categoryName[c]}
              </option>
            ))}
          </select>
          <button type="submit" className={`${button.ghostButton} ${button.smallButton} ${editableRow.addButton}`} aria-disabled={busy || !name.trim() || undefined} data-testid="add-status">
            <PlusIcon size={14} /> Add status
          </button>
        </form>
      )}
    </Section>
  )
}

function TypeSection({ types, canEdit, busy, run, error }: Shared & { types: NonNullable<ProjectRow['types']> }) {
  const [name, setName] = useState('')
  const ids = types.map((t) => t.id)
  const add = async (e: FormEvent) => {
    e.preventDefault()
    const n = name.trim()
    if (n && (await run('type', 'issues.CreateType', { typeId: newId(), name: n }, `Added issue type ${n}`))) setName('')
  }
  return (
    <Section title="Issue types" kind="type" error={error} help="Every issue has one type. A type in use can’t be deleted until its issues move to another type.">
      <ol className={rowList.rowList}>
        {types.map((t, i) => (
          <li key={t.id} className={rowList.listRow} data-testid="catalog-row">
            {canEdit ? (
              <NameField value={t.name} label={`Issue type ${t.name} name`} disabled={busy}
                onSave={(n) => run('type', 'issues.RenameType', { typeId: t.id, name: n }, `Renamed ${t.name} to ${n}`)} />
            ) : (
              <span className={editableRow.rowText}>{t.name}</span>
            )}
            {canEdit && (
              <span className={rowList.rowActions}>
                <MoveButtons name={t.name} busy={busy} up={i > 0} down={i < types.length - 1}
                  onMove={(d) => void run('type', 'issues.ReorderTypes', { typeIds: swap(ids, i, d) }, `Moved ${t.name} ${d < 0 ? 'up' : 'down'}`)} />
                <button type="button" className={`${button.iconButton} ${editableRow.rowButton}`} aria-label={`Delete issue type ${t.name}`} aria-disabled={busy || undefined}
                  onClick={() => !busy && void run('type', 'issues.DeleteType', { typeId: t.id }, `Deleted issue type ${t.name}`, t.name)}>
                  <CloseIcon size={14} />
                </button>
              </span>
            )}
          </li>
        ))}
      </ol>
      {canEdit && (
        <form className={editableRow.addForm} onSubmit={(e) => void add(e)}>
          <input className={`${field.fieldInput} ${editableRow.nameInput}`} value={name} maxLength={MAX_NAME} placeholder="New issue type" aria-label="New issue type name"
            onChange={(e) => setName(e.target.value)} data-testid="new-type-name" />
          <button type="submit" className={`${button.ghostButton} ${button.smallButton} ${editableRow.addButton}`} aria-disabled={busy || !name.trim() || undefined} data-testid="add-type">
            <PlusIcon size={14} /> Add issue type
          </button>
        </form>
      )}
    </Section>
  )
}

function LabelSection({ labels, canEdit, busy, run, error }: Shared & { labels: LabelJSON[] }) {
  const [name, setName] = useState('')
  const [color, setColor] = useState<LabelColor>('jade')
  const [deleting, setDeleting] = useState<LabelJSON | null>(null)
  const swatchName = useId()
  const add = async (e: FormEvent) => {
    e.preventDefault()
    const n = name.trim()
    if (n && (await run('label', 'issues.CreateLabel', { labelId: newId(), name: n, color }, `Added label ${n}`))) setName('')
  }
  return (
    <Section title="Labels" kind="label" error={error} help="Labels sort issues across statuses and types. Each has one colour, picked when it is created.">
      {labels.length === 0 && <p className={hint.quietNote}>No labels yet.</p>}
      <ul className={rowList.rowList}>
        {labels.map((l) => (
          <li key={l.id} className={rowList.listRow} data-testid="catalog-row">
            <LabelDot color={l.color} named />
            {canEdit ? (
              <NameField value={l.name} label={`Label ${l.name} name`} disabled={busy}
                onSave={(n) => run('label', 'issues.RenameLabel', { labelId: l.id, name: n }, `Renamed label ${l.name} to ${n}`)} />
            ) : (
              <span className={editableRow.rowText}>{l.name}</span>
            )}
            {canEdit && (
              <span className={rowList.rowActions}>
                <button type="button" className={`${button.iconButton} ${editableRow.rowButton}`} aria-label={`Delete label ${l.name}`} aria-disabled={busy || undefined} onClick={() => !busy && setDeleting(l)}>
                  <CloseIcon size={14} />
                </button>
              </span>
            )}
          </li>
        ))}
      </ul>
      {canEdit && (
        <form className={editableRow.addForm} onSubmit={(e) => void add(e)}>
          <input className={`${field.fieldInput} ${editableRow.nameInput}`} value={name} maxLength={MAX_NAME} placeholder="New label" aria-label="New label name"
            onChange={(e) => setName(e.target.value)} data-testid="new-label-name" />
          <div className={styles.swatches} role="radiogroup" aria-label="Label colour">
            {LABEL_COLORS.map((c) => (
              <label key={c} className={styles.swatch} title={LABEL_COLOR_NAME[c]}>
                <input type="radio" name={swatchName} value={c} checked={color === c} onChange={() => setColor(c)} aria-label={LABEL_COLOR_NAME[c]} />
                <LabelDot color={c} className={styles.swatchDot} />
              </label>
            ))}
          </div>
          <button type="submit" className={`${button.ghostButton} ${button.smallButton} ${editableRow.addButton}`} aria-disabled={busy || !name.trim() || undefined} data-testid="add-label">
            <PlusIcon size={14} /> Add label
          </button>
        </form>
      )}
      {deleting && (
        <Dialog.Root open onOpenChange={(o) => !o && setDeleting(null)}>
          <Dialog.Portal>
            <Dialog.Overlay className={dialog.scrim} />
            <Dialog.Content className={dialog.dialogBox} data-testid="delete-label-dialog">
              <div className={dialog.dialogHead}>
                <Dialog.Title className={dialog.dialogTitle}>Delete label {deleting.name}?</Dialog.Title>
                <Dialog.Close className={button.iconButton} aria-label="Close">
                  <CloseIcon size={16} />
                </Dialog.Close>
              </div>
              <Dialog.Description className={dialog.dialogText}>Every issue that carries it loses it. This can’t be undone.</Dialog.Description>
              <div className={dialog.dialogActions}>
                <Dialog.Close className={button.ghostButton} type="button">
                  Cancel
                </Dialog.Close>
                <button type="button" className={button.primaryButton} data-testid="confirm-delete-label"
                  onClick={() => {
                    const l = deleting
                    setDeleting(null)
                    void run('label', 'issues.DeleteLabel', { labelId: l.id }, `Deleted label ${l.name}`, l.name)
                  }}>
                  Delete label
                </button>
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
      )}
    </Section>
  )
}
