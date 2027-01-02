import { useQueryClient } from '@tanstack/react-query'
import { Dialog } from 'radix-ui'
import { useId, useState, type FormEvent } from 'react'
import { ApiError, ATTRIBUTE_TYPES, type AttributeDefJSON, type AttributeType } from '../../data/client'
import {
  ATTRIBUTE_TYPE_NAME,
  attributeErrorCopy,
  defineAttribute,
  deleteAttribute,
  MAX_ATTRIBUTE_NAME,
  MAX_OPTION,
  renameAttribute,
  setAttributeOptions,
  useAttributes,
} from '../../data/comments'
import { Button, IconButton } from '../../ui/Button'
import { Select } from '../../ui/Select'
import { announce } from '../../ui/announce'
import { CloseIcon, PlusIcon } from '../../ui/icons'
import { NameField } from './NameField'
import { SourceTag } from './SettingSource'
import { useUnsaved } from './unsaved'
import settingsScreen from './settingsScreen.module.css'
import editableRow from './editableRow.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import rowList from '../../ui/rowList.module.css'
import styles from './IssueAttributes.module.css'

const TYPES = ATTRIBUTE_TYPES.map((t) => ({ value: t, label: ATTRIBUTE_TYPE_NAME[t] }))

/** Options as typed: one per line or comma separated, trimmed, empty ones dropped. */
const parseOptions = (text: string) => text.split(/[\n,]/).map((o) => o.trim()).filter(Boolean)

/**
 * Custom issue attributes of an organization or a workspace (FR-49): admins
 * add one (a name and a type: text, number, select with its options, date,
 * person), rename it, change a select's options and delete it. The org's
 * apply to every project; a workspace's to its projects. At most 20 apply to
 * a project ("N of 20"). Non-admins see the list view-only.
 */
export function IssueAttributes({ orgId, workspaceId, canEdit }: { orgId: string; workspaceId?: string; canEdit: boolean }) {
  const qc = useQueryClient()
  const list = useAttributes(orgId, workspaceId)
  const headingId = useId()
  const [name, setName] = useState('')
  const [type, setType] = useState<AttributeType>('text')
  const [options, setOptions] = useState('')
  useUnsaved(!!name.trim() || (type === 'select' && !!options.trim()))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [deleting, setDeleting] = useState<AttributeDefJSON | null>(null)

  /** One change at a time: null when it went through, else why not. */
  const attempt = async (what: () => Promise<unknown>, done: string) => {
    if (busy) return 'Another change is being saved. Try again.'
    setBusy(true)
    setError('')
    try {
      await what()
      announce(done)
      return null
    } catch (err) {
      return attributeErrorCopy(err instanceof ApiError ? err : { code: 'unavailable' })
    } finally {
      setBusy(false)
    }
  }
  /** The same, with the reason under the list. */
  const run = async (what: () => Promise<unknown>, done: string) => {
    const refused = await attempt(what, done)
    if (refused !== null) setError(refused)
    return refused === null
  }
  const add = async (e: FormEvent) => {
    e.preventDefault()
    const n = name.trim()
    if (!n) return
    if (await run(() => defineAttribute(qc, orgId, workspaceId, n, type, parseOptions(options)), `Added attribute ${n}`)) {
      setName('')
      setOptions('')
    }
  }

  const data = list.data
  const own = (data?.attributes ?? []).filter((a) => a.level === (workspaceId ? 'workspace' : 'org'))
  const inherited = (data?.attributes ?? []).filter((a) => workspaceId && a.level === 'org')
  return (
    <section className={settingsScreen.settingsSection} aria-labelledby={headingId} data-testid="issue-attributes">
      <h2 className={settingsScreen.sectionTitle} id={headingId}>
        Issue attributes
        {data && (
          <span className={styles.attributeCount} data-testid="attribute-count">
            {data.used} of {data.limit}
          </span>
        )}
      </h2>
      <p className={settingsScreen.sectionHelp}>
        {workspaceId
          ? 'Extra fields on every issue of this workspace’s projects, after the organization’s.'
          : 'Extra fields on every issue of the organization.'}{' '}
        A project can have at most {data?.limit ?? 20}.
      </p>
      {list.isPending && <p className={hint.quietNote}>Loading…</p>}
      {list.isError && <p className={hint.quietNote}>{attributeErrorCopy(list.error instanceof ApiError ? list.error : { code: 'unavailable' })}</p>}
      {inherited.length > 0 && (
        <ul className={rowList.rowList} data-testid="inherited-attributes">
          {inherited.map((a) => (
            <li key={a.id} className={`${rowList.listRow} ${styles.inheritedRow}`}>
              <span className={editableRow.rowText}>{a.name}</span>
              <span className={styles.attributeType}>{ATTRIBUTE_TYPE_NAME[a.type]}</span>
              <SourceTag s={{ state: 'inherited', source: 'org' }} />
            </li>
          ))}
        </ul>
      )}
      {data && own.length === 0 && !inherited.length && <p className={hint.quietNote}>No attributes yet.</p>}
      <ol className={rowList.rowList}>
        {own.map((a) => (
          <li key={a.id} className={`${rowList.listRow} ${styles.attributeRow}`} data-testid="attribute-row">
            {canEdit ? (
              <NameField value={a.name} label={`Attribute ${a.name} name`} max={MAX_ATTRIBUTE_NAME}
                others={(data?.attributes ?? []).filter((o) => o.id !== a.id).map((o) => o.name)}
                onSave={(n) => attempt(() => renameAttribute(qc, orgId, workspaceId, a.id, n), `Renamed ${a.name} to ${n}`)} />
            ) : (
              <span className={editableRow.rowText}>{a.name}</span>
            )}
            <span className={styles.attributeType}>{ATTRIBUTE_TYPE_NAME[a.type]}</span>
            {canEdit && (
              <span className={rowList.rowActions}>
                <IconButton aria-label={`Delete attribute ${a.name}`} busy={busy} onClick={() => !busy && setDeleting(a)}>
                  <CloseIcon size={14} />
                </IconButton>
              </span>
            )}
            {a.type === 'select' && (
              canEdit ? (
                <OptionsField def={a} disabled={busy} onSave={(o) => run(() => setAttributeOptions(qc, orgId, workspaceId, a.id, o), `Changed the options of ${a.name}`)} />
              ) : (
                <span className={styles.attributeOptions}>{a.options.join(', ')}</span>
              )
            )}
          </li>
        ))}
      </ol>
      {canEdit && (
        <form className={`${editableRow.addForm} ${styles.newAttribute}`} onSubmit={(e) => void add(e)}>
          <input className={`${field.fieldInput} ${editableRow.nameInput}`} value={name} maxLength={MAX_ATTRIBUTE_NAME} placeholder="New attribute" aria-label="New attribute name"
            onChange={(e) => setName(e.target.value)} data-testid="new-attribute-name" />
          <Select className={editableRow.categorySelect} value={type} aria-label="New attribute type" onChange={setType} busy={busy} options={TYPES} data-testid="new-attribute-type" />
          {type === 'select' && (
            <input className={`${field.fieldInput} ${styles.optionsInput}`} value={options} placeholder="Options, comma separated" aria-label="New attribute options"
              onChange={(e) => setOptions(e.target.value)} data-testid="new-attribute-options" />
          )}
          <Button type="submit" size="small" busy={busy} unavailable={name.trim() ? undefined : 'Type a name first.'} data-testid="add-attribute">
            <PlusIcon size={14} /> Add attribute
          </Button>
        </form>
      )}
      {error && (
        <p className={field.fieldError} role="alert" data-testid="attribute-error">
          {error}
        </p>
      )}
      {deleting && (
        <Dialog.Root open onOpenChange={(o) => !o && setDeleting(null)}>
          <Dialog.Portal>
            <Dialog.Overlay className={dialog.scrim} />
            <Dialog.Content className={dialog.dialogBox} data-testid="delete-attribute-dialog">
              <div className={dialog.dialogHead}>
                <Dialog.Title className={dialog.dialogTitle}>Delete attribute {deleting.name}?</Dialog.Title>
                <Dialog.Close asChild>
                  <IconButton aria-label="Close">
                    <CloseIcon size={16} />
                  </IconButton>
                </Dialog.Close>
              </div>
              <Dialog.Description className={dialog.dialogText}>Every issue loses its value for it. This can’t be undone.</Dialog.Description>
              <div className={dialog.dialogActions}>
                <Dialog.Close asChild>
                  <Button>
                    Cancel
                  </Button>
                </Dialog.Close>
                <Button kind="delete" data-testid="confirm-delete-attribute"
                  onClick={() => {
                    const a = deleting
                    setDeleting(null)
                    void run(() => deleteAttribute(qc, orgId, workspaceId, a.id), `Deleted attribute ${a.name}`)
                  }}>
                  Delete attribute
                </Button>
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
      )}
    </section>
  )
}

/** A select's options edited in place, comma separated: Enter or leaving saves, Escape puts them back. */
function OptionsField({ def, disabled, onSave }: { def: AttributeDefJSON; disabled: boolean; onSave: (options: string[]) => Promise<boolean> }) {
  const value = def.options.join(', ')
  const [draft, setDraft] = useState(value)
  const [last, setLast] = useState(value)
  const [saving, setSaving] = useState(false)
  useUnsaved(draft !== value && !saving)
  if (value !== last) {
    setLast(value)
    setDraft(value)
  }
  const commit = async () => {
    const next = parseOptions(draft)
    if (next.join(', ') === value || !next.length) {
      setDraft(value)
      return
    }
    setSaving(true)
    if (!(await onSave(next))) setDraft(value)
    setSaving(false)
  }
  return (
    <input
      className={`${field.fieldInput} ${styles.optionsInput}`}
      value={draft}
      aria-label={`Options of ${def.name}`}
      title={`Comma separated, up to ${MAX_OPTION} characters each. A removed option is cleared from issues.`}
      readOnly={disabled}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={() => void commit()}
      onKeyDown={(e) => {
        if (e.key === 'Enter') {
          e.preventDefault()
          void commit()
        } else if (e.key === 'Escape') setDraft(value)
      }}
      data-testid="attribute-options"
    />
  )
}
