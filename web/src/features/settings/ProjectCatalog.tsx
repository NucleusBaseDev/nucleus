import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useId, useRef, useState, type ReactNode, type RefObject } from 'react'
import { useCan } from '../../data/access'
import { ApiError, command, LABEL_COLORS, newId, type LabelColor, type LabelJSON, type ProjectWrittenJSON, type StatusCategory } from '../../data/client'
import { orderStatuses, orderTypes, type ProjectRow } from '../../data/issues'
import { useIssueList, useIssues } from '../../data/issuesHooks'
import { refreshLive } from '../../data/live'
import { announce } from '../../ui/announce'
import { Confirm } from '../../ui/Confirm'
import { LockIcon } from '../../ui/icons'
import { LabelDot } from '../../ui/LabelDot'
import { RadioTiles } from '../../ui/RadioTiles'
import { Select } from '../../ui/Select'
import { StatusIcon } from '../../ui/StatusIcon'
import { statusLook } from '../../ui/statusLook'
import { LABEL_COLOR_NAME } from '../../ui/labelColors'
import { EditList } from './EditList'
import { MoveIssues } from './MoveIssues'
import { NewEntry } from './NewEntry'
import { KIND_NAME, KINDS, statusStays } from './statusKinds'
import { useSaves } from './useSaves'
import settingsScreen from './settingsScreen.module.css'
import editableRow from './editableRow.module.css'
import hint from '../../ui/hint.module.css'
import styles from './ProjectCatalog.module.css'

const swatches = LABEL_COLORS.map((c) => ({ value: c, name: LABEL_COLOR_NAME[c], content: <LabelDot color={c} className={styles.swatchDot} /> }))

const reasonOf = (err: unknown) => (err instanceof ApiError && typeof err.details?.reason === 'string' ? err.details.reason : '')

/** What stands in the way of a removal, if that is why it was refused. */
function usersOf(err: unknown): Users | undefined {
  if (!(err instanceof ApiError) || reasonOf(err) !== 'in_use') return undefined
  return { issues: Number(err.details?.issues), trashed: Number(err.details?.trashed) }
}

/** The words for a refused change of a list. */
function errorCopy(err: unknown): string {
  if (!(err instanceof ApiError)) return 'Couldn’t save. Try again.'
  switch (reasonOf(err)) {
    case 'name_taken':
      return 'This name is already in the list.'
    case 'name_empty':
      return 'Give it a name.'
    case 'name_long':
      return 'Names can be up to 30 characters.'
    case 'last':
      return 'The last one has to stay.'
    case 'last_done':
      return 'A project needs at least one Done status.'
    case 'move_to':
      return 'The issues can’t go there any more. Choose another.'
  }
  if (err.status === 0) return 'You’re offline. Try again when the connection is back.'
  if (err.code === 'not_found') return 'It isn’t there any more: someone else removed it.'
  if (err.code === 'forbidden') return 'Only an admin of this project changes it.'
  return 'Couldn’t save. Try again.'
}

/** How many issues use what should go, some of them in the trash. */
type Users = { issues: number; trashed: number }

/**
 * Sends one command about the project: null when it went through, else why not.
 * With `ask`, issues in the way of a removal are no refusal: it hears how many.
 */
type Run = (name: string, payload: object, done?: string, ask?: (users: Users) => void) => Promise<string | null>
type Shared = { canEdit: boolean; busy: boolean; run: Run }

/**
 * A project's statuses, issue types and labels (FR-44, FR-45), at the project
 * level of Settings. Each change is one command, saved at once; admins edit,
 * others read. Statuses take their colour and glyph from their kind (DESIGN D5).
 */
export function ProjectCatalog({ orgId, workspaceId, projectId }: { orgId: string; workspaceId: string; projectId: string }) {
  const qc = useQueryClient()
  const issues = useIssues()
  const { query, project } = useIssueList(orgId, projectId)
  const canEdit = useCan(orgId, { workspaceId, projectId }, 'admin')
  const { busy, save } = useSaves(errorCopy)
  const run = useCallback<Run>((name, payload, done, ask) => save(async () => {
    try {
      const { result } = await command<ProjectWrittenJSON>(name, { orgId, projectId, ...payload })
      issues.applyProject(orgId, result)
    } catch (err) {
      const users = ask && usersOf(err)
      if (!users) throw err
      return ask(users)
    }
    if (done) announce(done)
    // Its issues moved, too. Live updates leave out this tab's own changes.
    if ('moveTo' in payload) void refreshLive(qc, orgId, [{ kind: 'resync' }])
  }), [save, issues, qc, orgId, projectId])

  if (!project?.statuses) return query.isError ? <p className={hint.quietNote}>The project couldn’t be loaded.</p> : <p className={hint.quietNote}>Loading…</p>

  const shared = { canEdit, busy, run }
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

function Section({ title, testId, children }: { title: string; testId: string; children: (titleId: string) => ReactNode }) {
  const id = useId()
  return (
    <section className={settingsScreen.settingsSection} aria-labelledby={id} data-testid={testId}>
      <h2 className={settingsScreen.sectionTitle} id={id}>
        {title}
      </h2>
      {children(id)}
    </section>
  )
}

/** An entry that issues use, which the person wants gone. */
type InTheWay = Users & { id: string; name: string }

/** Gives the focus to the entry's menu button, or to `next` when it went away with the entry. */
function useReturn(next: RefObject<HTMLElement | null>) {
  const from = useRef<Element | null>(null)
  return {
    remember: () => void (from.current = document.activeElement),
    back: () => (from.current instanceof HTMLElement && from.current.isConnected ? from.current : next.current)?.focus(),
  }
}

function StatusSection({ statuses, canEdit, busy, run }: Shared & { statuses: NonNullable<ProjectRow['statuses']> }) {
  const [kind, setKind] = useState<StatusCategory>('started')
  const [inTheWay, setInTheWay] = useState<InTheWay | null>(null)
  const button = useRef<HTMLButtonElement>(null)
  const { remember, back } = useReturn(button)
  const nameOf = (id: string) => statuses.find((s) => s.id === id)?.name ?? ''
  const icon = (s: (typeof statuses)[number]) => <StatusIcon {...statusLook(s, statuses)} label={null} />
  return (
    <Section title="Statuses" testId="catalog-status">
      {(titleId) => (
        <>
          <EditList noun="status" labelledBy={titleId} busy={busy} next={button} rowTestId="catalog-row"
            entries={statuses.map((s) => ({
              key: s.id, name: s.name, mark: icon(s), group: s.category, kind: KIND_NAME[s.category],
              // Finished work waits for nobody.
              waits: s.category === 'done' ? undefined : s.waitsForPerson,
              stays: statusStays(s, statuses),
            }))}
            actions={!canEdit ? undefined : {
              onRename: (statusId, name) => run('issues.RenameStatus', { statusId, name }, `Renamed ${nameOf(statusId)} to ${name}`),
              onOrder: (statusIds) => run('issues.ReorderStatuses', { statusIds }),
              onWaits: (statusId, waitsForPerson) => run('issues.SetStatusWaits', { statusId, waitsForPerson }, `${nameOf(statusId)} ${waitsForPerson ? 'waits' : 'no longer waits'} for a person`),
              onRemove: (id) => {
                remember()
                return run('issues.DeleteStatus', { statusId: id }, `Removed ${nameOf(id)}`, (users) => setInTheWay({ ...users, id, name: nameOf(id) }))
              },
            }} />
          {canEdit && (
            <NewEntry noun="status" others={statuses.map((s) => s.name)} button={button} busy={busy} testId="status"
              onAdd={(name) => run('issues.CreateStatus', { statusId: newId(), name, category: kind }, `Added ${name}`)}>
              <Select className={editableRow.categorySelect} value={kind} aria-label="New status kind" onChange={setKind} options={KINDS} />
            </NewEntry>
          )}
          {inTheWay && (
            <MoveIssues noun="status" {...inTheWay} returnFocus={back} onClose={() => setInTheWay(null)}
              targets={statuses.filter((s) => s.id !== inTheWay.id).map((s) => ({ value: s.id, label: s.name, icon: icon(s) }))}
              onMove={(moveTo) => run('issues.DeleteStatus', { statusId: inTheWay.id, moveTo }, `Removed ${inTheWay.name}. Its issues are in ${nameOf(moveTo)} now`)} />
          )}
        </>
      )}
    </Section>
  )
}

function TypeSection({ types, canEdit, busy, run }: Shared & { types: NonNullable<ProjectRow['types']> }) {
  const [inTheWay, setInTheWay] = useState<InTheWay | null>(null)
  const button = useRef<HTMLButtonElement>(null)
  const { remember, back } = useReturn(button)
  const nameOf = (id: string) => types.find((t) => t.id === id)?.name ?? ''
  return (
    <Section title="Issue types" testId="catalog-type">
      {(titleId) => (
        <>
          <EditList noun="issue type" labelledBy={titleId} busy={busy} next={button} rowTestId="catalog-row"
            entries={types.map((t) => ({ key: t.id, name: t.name, stays: types.length === 1 ? 'The only issue type' : undefined }))}
            actions={!canEdit ? undefined : {
              onRename: (typeId, name) => run('issues.RenameType', { typeId, name }, `Renamed ${nameOf(typeId)} to ${name}`),
              onOrder: (typeIds) => run('issues.ReorderTypes', { typeIds }),
              onRemove: (id) => {
                remember()
                return run('issues.DeleteType', { typeId: id }, `Removed ${nameOf(id)}`, (users) => setInTheWay({ ...users, id, name: nameOf(id) }))
              },
            }} />
          {canEdit && (
            <NewEntry noun="issue type" others={types.map((t) => t.name)} button={button} busy={busy} testId="type"
              onAdd={(name) => run('issues.CreateType', { typeId: newId(), name }, `Added ${name}`)} />
          )}
          {inTheWay && (
            <MoveIssues noun="issue type" {...inTheWay} returnFocus={back} onClose={() => setInTheWay(null)}
              targets={types.filter((t) => t.id !== inTheWay.id).map((t) => ({ value: t.id, label: t.name }))}
              onMove={(moveTo) => run('issues.DeleteType', { typeId: inTheWay.id, moveTo }, `Removed ${inTheWay.name}. Its issues are ${nameOf(moveTo)} now`)} />
          )}
        </>
      )}
    </Section>
  )
}

function LabelSection({ labels, canEdit, busy, run }: Shared & { labels: LabelJSON[] }) {
  const [color, setColor] = useState<LabelColor>('jade')
  const [deleting, setDeleting] = useState<LabelJSON | null>(null)
  const [error, setError] = useState<string>()
  const button = useRef<HTMLButtonElement>(null)
  const { remember, back } = useReturn(button)
  return (
    <Section title="Labels" testId="catalog-label">
      {(titleId) => (
        <>
          {labels.length === 0 && <p className={hint.quietNote}>No labels yet.</p>}
          <EditList noun="label" labelledBy={titleId} next={button} rowTestId="catalog-row" removeLabel="Remove…"
            entries={labels.map((l) => ({ key: l.id, name: l.name, mark: <LabelDot color={l.color} named /> }))}
            actions={!canEdit ? undefined : {
              onRename: (labelId, name) => run('issues.RenameLabel', { labelId, name }, `Renamed ${labels.find((l) => l.id === labelId)?.name} to ${name}`),
              onRemove: async (id) => {
                remember()
                setError(undefined)
                setDeleting(labels.find((l) => l.id === id) ?? null)
                return null
              },
            }} />
          {canEdit && (
            <NewEntry noun="label" others={labels.map((l) => l.name)} button={button} busy={busy} testId="label"
              onAdd={(name) => run('issues.CreateLabel', { labelId: newId(), name, color }, `Added ${name}`)}>
              <RadioTiles label="Label colour" className={styles.swatches} tileClassName={styles.swatch} tiles={swatches} value={color} onChange={setColor} busy={busy} />
            </NewEntry>
          )}
          {deleting && (
            <Confirm title={`Remove ${deleting.name}?`} testId="delete-label-dialog" action="Remove label" busy={busy} busyLabel="Removing…" error={error} returnFocus={back}
              onCancel={() => setDeleting(null)}
              onConfirm={() => void run('issues.DeleteLabel', { labelId: deleting.id }, `Removed ${deleting.name}`).then((refused) => {
                if (refused === null) setDeleting(null)
                else setError(refused)
              })}>
              Every issue that carries this label loses it. This can’t be undone.
            </Confirm>
          )}
        </>
      )}
    </Section>
  )
}
