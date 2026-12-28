import { useQueries, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Dialog, Tabs } from 'radix-ui'
import { useId, useRef, useState, type ReactNode } from 'react'
import { atLeast, roleFor, useAccess } from '../../data/access'
import { getProjects, type StatusCategory } from '../../data/client'
import { useOrg, useSession } from '../../data/queries'
import {
  clearSetting,
  levelName,
  lockSetting,
  setSetting,
  settingsErrorCopy,
  useLevelSettings,
  type EffectiveSetting,
  type SettingLevel,
  type SettingsAt,
  type TemplateStatus,
  type TemplateType,
} from '../../data/settings'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import { ChevronDownIcon, ChevronUpIcon, CloseIcon, LockIcon, PlusIcon } from '../../ui/icons'
import { StatusIcon } from '../../ui/StatusIcon'
import { ThemeBinding } from '../../ui/ThemeBinding'
import { ThemeEditor } from './ThemeEditor'
import { Backup } from './Backup'
import { Branding } from './Branding'
import { IssueAttributes } from './IssueAttributes'
import { ProjectCatalog } from './ProjectCatalog'
import { ContainerTrash, DeleteContainer, OrgTrash } from './TrashSettings'
import settingsScreen from './settingsScreen.module.css'
import settingRow from './settingRow.module.css'
import editableRow from './editableRow.module.css'
import nativeSelect from './nativeSelect.module.css'
import choiceButtons from './choiceButtons.module.css'
import button from '../../ui/button.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import rowList from '../../ui/rowList.module.css'
import styles from './LevelSettingsScreen.module.css'

/** Every project of a workspace the user can see, following the cursor page by page. */
async function allProjects(orgId: string, workspaceId: string, signal: AbortSignal) {
  const out: Awaited<ReturnType<typeof getProjects>>['projects'] = []
  let cursor: string | undefined
  do {
    const page = await getProjects(orgId, workspaceId, cursor, signal)
    out.push(...page.projects)
    cursor = page.nextCursor
  } while (cursor)
  return { projects: out }
}

/** One choice of the level picker. */
type LevelChoice = { level: SettingLevel; id: string; label: string; name: string; at: SettingsAt }

const levelOrder: SettingLevel[] = ['instance', 'org', 'workspace', 'project']

const choiceKey = (c: { level: SettingLevel; id: string }) => `${c.level}:${c.id}`

const copy: Record<string, { label: string; help: string }> = {
  allow_project_logos: {
    label: 'Allow project logos',
    help: 'Project admins can set a logo. Turning this off hides existing project logos until you allow them again.',
  },
  root_access: {
    label: 'Root access',
    help: 'On: root is Admin in every organization. Off: root keeps instance administration (users, organizations, instance settings) and sees nothing inside organizations.',
  },
  upload_limit: {
    label: 'Upload limit',
    help: 'The largest file anyone can upload, in megabytes (1 to 1024). Applies to new uploads; files already stored stay.',
  },
  version_retention: {
    label: 'Version retention',
    help: 'Older versions are pruned automatically. The retention period is fixed through v1.',
  },
  kb_enabled: {
    label: 'Knowledge base',
    help: 'Show the workspace’s knowledge base. Turning it off hides its pages from everyone and keeps them; turning it on brings them back unchanged.',
  },
  status_template: {
    label: 'Statuses for new projects',
    help: 'The statuses a new project starts with. Each project owns its copy: changes here affect only projects created afterwards.',
  },
  type_template: {
    label: 'Issue types for new projects',
    help: 'The issue types a new project starts with. Changes here affect only projects created afterwards.',
  },
}

const categoryName: Record<StatusCategory, string> = { backlog: 'Backlog', unstarted: 'To do', started: 'In progress', done: 'Done' }
const categories: StatusCategory[] = ['backlog', 'unstarted', 'started', 'done']

/**
 * Level settings (EXPERIENCE Settings level picker and Setting row; FR-17..
 * FR-19): one layout for the instance, an organization, a workspace and a
 * project. Each setting shows its effective value, whether it is inherited,
 * overridden or locked, and the level it comes from; an admin sets it,
 * reverts it to inherited in one action, and locks or unlocks it for the
 * levels below. Readers see it view-only.
 */
export function LevelSettingsScreen({ orgId, level, id }: { orgId?: string; level?: SettingLevel; id?: string }) {
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  const navigate = useNavigate()
  const root = !!useSession().data?.user?.root
  const org = useOrg(orgId ?? '')
  const access = useAccess(root || !orgId ? undefined : orgId)
  const workspaces = org.data?.workspaces ?? []
  const projectLists = useQueries({
    queries: workspaces.map((w) => ({
      queryKey: ['members-projects', orgId, w.id],
      queryFn: ({ signal }: { signal: AbortSignal }) => allProjects(orgId!, w.id, signal),
      enabled: !!orgId,
      staleTime: 30_000,
    })),
  })

  const choices: LevelChoice[] = []
  const reads = (scope: Parameters<typeof roleFor>[1]) => root || atLeast(roleFor(access.data, scope), 'read_only')
  if (root) choices.push({ level: 'instance', id: '', label: 'Instance', name: 'Instance', at: {} })
  if (org.data && orgId) {
    if (reads({})) choices.push({ level: 'org', id: orgId, label: `${org.data.name} (organization)`, name: org.data.name, at: { orgId } })
    workspaces.forEach((w, i) => {
      if (reads({ workspaceId: w.id })) choices.push({ level: 'workspace', id: w.id, label: `${w.name} (workspace)`, name: w.name, at: { orgId, workspaceId: w.id } })
      for (const p of projectLists[i]?.data?.projects ?? []) {
        if (reads({ workspaceId: w.id, projectId: p.id }))
          choices.push({ level: 'project', id: p.id, label: `${w.name} › ${p.name} (${p.keyPrefix})`, name: p.name, at: { orgId, workspaceId: w.id, projectId: p.id } })
      }
    })
  }
  // Opens scoped to where the user came from, else the nearest level they can see.
  const wanted = level ? choiceKey({ level, id: id ?? (level === 'org' ? orgId ?? '' : '') }) : undefined
  const chosen = wanted
    ? choices.find((c) => choiceKey(c) === wanted)
    : choices.find((c) => c.level === 'workspace') ?? choices[0]
  const selectId = useId()
  // A project may be the only level there is, so wait for the projects before saying there is none.
  const loading = !!orgId && (org.isPending || (!root && access.isPending) ||
    (!chosen && (level === 'project' || choices.length === 0) && projectLists.some((q) => q.isPending)))
  const failed = !!orgId && (org.isError || (!chosen && (access.isError || projectLists.some((q) => q.isError))))

  let body
  if (loading) body = <p className={hint.quietNote}>Loading…</p>
  else if (failed || (wanted && !chosen)) body = <p className={hint.quietNote}>Not found or no access.</p>
  else if (!chosen) body = <p className={hint.quietNote}>{orgId ? 'There are no settings for you to view in this organization.' : 'Open Settings from an organization.'}</p>
  else
    body = (
      <>
        <label className={field.fieldLabel} htmlFor={selectId}>
          Level
        </label>
        <select
          id={selectId}
          className={`${field.fieldInput} ${nativeSelect.nativeSelect}`}
          value={choiceKey(chosen)}
          data-testid="settings-level"
          onChange={(e) => {
            const c = choices.find((x) => choiceKey(x) === e.target.value)
            if (c) void navigate({ to: '/settings/level', search: { org: orgId, level: c.level, ...(c.id && c.level !== 'org' ? { id: c.id } : {}) }, replace: true })
          }}
        >
          {choices.map((c) => (
            <option key={choiceKey(c)} value={choiceKey(c)}>
              {c.label}
            </option>
          ))}
        </select>
        <ThemeBinding at={chosen.at} />
        <LevelBody key={choiceKey(chosen)} choice={chosen} />
      </>
    )

  return (
    <section className={settingsScreen.settingsScreen} aria-labelledby="level-settings-title" data-testid="level-settings">
      <h1 className={settingsScreen.screenTitle} id="level-settings-title" ref={heading} tabIndex={-1}>
        Settings
      </h1>
      {(loading || choices.length > 0) && (
        <p className={settingsScreen.screenLead}>A level inherits each setting from the level above unless it sets its own. A lock applies to every level below.</p>
      )}
      {org.data?.rootAccess && (chosen?.level ?? level) !== 'instance' && (
        <p className={styles.rootAccessNote} data-testid="root-access-note">
          The root user of this Nucleus instance can see and change everything in this organization, without appearing in its member list.
        </p>
      )}
      {body}
    </section>
  )
}

function LevelBody({ choice }: { choice: LevelChoice }) {
  const settings = useLevelSettings(choice.at)
  if (settings.isPending) return <p className={hint.quietNote}>Loading…</p>
  if (settings.isError) return <p className={hint.quietNote}>{settingsErrorCopy(settings.error)}</p>
  const { canEdit } = settings.data
  const isGeneral = (s: EffectiveSetting) => s.type === 'bool' || s.type === 'days'
  const general = settings.data.settings.filter(isGeneral)
  const theme = settings.data.settings.find((s) => s.type === 'theme')
  const logo = settings.data.settings.find((s) => s.key === 'logo')
  const templates = settings.data.settings.filter((s) => !isGeneral(s) && s.type !== 'theme' && s.type !== 'logo')
  return (
    <div data-testid="settings-body" data-level={choice.level}>
      {!canEdit && (
        <p className={settingsScreen.viewOnly} data-testid="settings-viewonly">
          <LockIcon size={14} /> View only: only an admin of this level changes its settings.
        </p>
      )}
      <Tabs.Root defaultValue="general">
        <Tabs.List aria-label="Settings sections" className={choiceButtons.choiceButtons}>
          <Tabs.Trigger value="general">General</Tabs.Trigger>
          {theme && <Tabs.Trigger value="theme">Theme</Tabs.Trigger>}
          {choice.level === 'instance' && <Tabs.Trigger value="backup">Backup</Tabs.Trigger>}
        </Tabs.List>
        <Tabs.Content value="general" className={styles.settingsPanel} forceMount>
          {settings.data.settings.length === 0 && choice.level !== 'project' && (
            <p className={hint.quietNote} data-testid="settings-empty">
              No settings can be set at this level yet.
            </p>
          )}
          {choice.level === 'project' && choice.at.orgId && choice.at.workspaceId && choice.at.projectId && (
            <ProjectCatalog orgId={choice.at.orgId} workspaceId={choice.at.workspaceId} projectId={choice.at.projectId} />
          )}
          {logo && (
            <SettingsSection title="Branding">
              <Branding key={choice.name} at={choice.at} name={choice.name} logo={logo.value} canEdit={canEdit && logo.settable} />
            </SettingsSection>
          )}
          {general.length > 0 && (
            <SettingsSection title="General">
              {general.map((s) => (
                <SettingRow key={s.key} s={s} choice={choice} canEdit={canEdit} />
              ))}
            </SettingsSection>
          )}
          {(choice.level === 'org' || choice.level === 'workspace') && choice.at.orgId && (
            <IssueAttributes orgId={choice.at.orgId} workspaceId={choice.at.workspaceId} canEdit={canEdit} />
          )}
          {templates.length > 0 && (
            <SettingsSection title="New projects">
              {templates.map((s) => (
                <SettingRow key={s.key} s={s} choice={choice} canEdit={canEdit} />
              ))}
            </SettingsSection>
          )}
          {/* The trash of this level (what was deleted below it), then deleting the level itself: admins only. */}
          {canEdit && choice.level === 'instance' && <OrgTrash />}
          {canEdit && (choice.level === 'org' || choice.level === 'workspace') && choice.at.orgId && (
            <ContainerTrash orgId={choice.at.orgId} level={choice.level} scopeId={choice.id} />
          )}
          {canEdit && choice.level !== 'instance' && choice.at.orgId && (
            <DeleteContainer level={choice.level} orgId={choice.at.orgId} id={choice.id} name={choice.name} workspaceId={choice.at.workspaceId} />
          )}
        </Tabs.Content>
        {theme && (
          <Tabs.Content value="theme" forceMount className={styles.settingsPanel}>
            <ThemeEditor at={choice.at} level={choice.level} setting={theme} canEdit={canEdit} />
          </Tabs.Content>
        )}
        {choice.level === 'instance' && (
          <Tabs.Content value="backup" className={styles.settingsPanel}>
            <Backup />
          </Tabs.Content>
        )}
      </Tabs.Root>
    </div>
  )
}

function SettingsSection({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section className={settingsScreen.settingsSection} aria-labelledby={id}>
      <h2 className={settingsScreen.sectionTitle} id={id}>
        {title}
      </h2>
      <ul className={styles.settingList}>{children}</ul>
    </section>
  )
}

/** The state tag of a setting row (EXPERIENCE Setting row). */
function stateText(s: EffectiveSetting) {
  if (s.state === 'locked') return `Locked by ${levelName[s.source].toLowerCase()}`
  if (s.state === 'inherited') return s.source === 'default' ? 'Default' : `Inherited from ${levelName[s.source].toLowerCase()}`
  return null
}

function SettingRow({ s, choice, canEdit }: { s: EffectiveSetting; choice: LevelChoice; canEdit: boolean }) {
  const qc = useQueryClient()
  const id = useId()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [confirmOff, setConfirmOff] = useState(false)
  const lockedAbove = s.state === 'locked'
  const editable = canEdit && s.settable && !lockedAbove
  const hasBelow = s.levels.some((l) => levelOrder.indexOf(l) > levelOrder.indexOf(choice.level))
  const name = copy[s.key]?.label ?? s.key
  const tag = stateText(s)

  const act = async (what: () => Promise<unknown>, done: string) => {
    if (busy) return
    setBusy(true)
    setError(null)
    try {
      await what()
      announce(done)
    } catch (err) {
      setError(settingsErrorCopy(err))
      announce(settingsErrorCopy(err), 'assertive')
    } finally {
      setBusy(false)
    }
  }
  const set = (value: unknown) => act(() => setSetting(qc, choice.at, s.key, value), `${name} saved`)

  let control
  if (s.type === 'bool') {
    const on = s.value === true
    control = (
      <button
        type="button"
        role="switch"
        className={`${styles.switchTrack} ${settingRow.settingValue}`}
        aria-checked={on}
        aria-labelledby={`${id}-name`}
        aria-describedby={`${id}-help ${id}-state`}
        aria-disabled={!editable || busy || undefined}
        data-testid={`setting-${s.key}`}
        onClick={() => {
          if (!editable || busy) return
          if (on && s.key === 'kb_enabled') setConfirmOff(true)
          else void set(!on)
        }}
      >
        <span className={styles.switchKnob} aria-hidden="true" />
      </button>
    )
  } else if (s.type === 'days') {
    control = <p className={settingRow.settingState} data-testid={`setting-${s.key}`}>{typeof s.value === 'number' ? `${s.value} days` : 'Unavailable'}</p>
  } else if (s.type === 'megabytes') {
    control = <MegabytesEditor key={String(s.value)} value={Number(s.value)} editable={editable} busy={busy} labelledBy={`${id}-name`} testId={`setting-${s.key}`} onSave={set} />
  } else if (s.type === 'status_template') {
    control = <StatusTemplateEditor key={JSON.stringify(s.value)} value={s.value as TemplateStatus[]} editable={editable} busy={busy} labelledBy={`${id}-name`} onSave={set} />
  } else {
    control = <TypeTemplateEditor key={JSON.stringify(s.value)} value={s.value as TemplateType[]} editable={editable} busy={busy} labelledBy={`${id}-name`} onSave={set} />
  }

  return (
    <li className={settingRow.settingRow} data-testid="setting-row" data-key={s.key} data-state={s.state} data-locked={lockedAbove || undefined}>
      <div className={styles.settingMain}>
        <div className={styles.settingWords}>
          <p className={settingRow.settingName} id={`${id}-name`}>
            {name}
          </p>
          <p className={hint.helpText} id={`${id}-help`}>
            {copy[s.key]?.help}
          </p>
          <p className={settingRow.settingState} id={`${id}-state`} data-testid="setting-state">
            {lockedAbove && <LockIcon size={13} />}
            {s.type === 'days' ? 'Instance policy' : tag ?? (s.inheritedSource === 'default' ? 'Set here' : `Set here, overriding ${levelName[s.inheritedSource].toLowerCase()}`)}
            {s.locked && <span> · Locked for levels below</span>}
            {s.type !== 'days' && !s.settable && !lockedAbove && <span> · Set at {s.levels.map((l) => levelName[l].toLowerCase()).join(', ')}</span>}
          </p>
        </div>
        {s.type === 'bool' && control}
      </div>
      {s.type !== 'bool' && control}
      {canEdit && s.settable && !lockedAbove && (
        <div className={settingRow.settingActions}>
          {s.state === 'overridden' && (
            <button type="button" className={`${button.ghostButton} ${button.smallButton} ${settingRow.smallAction}`} data-testid="setting-revert" aria-disabled={busy || undefined}
              onClick={() => void act(() => clearSetting(qc, choice.at, s.key), `${name} reverted to inherited`)}>
              Revert to inherited
            </button>
          )}
          {hasBelow && (
            <button type="button" className={`${button.ghostButton} ${button.smallButton} ${settingRow.smallAction}`} data-testid="setting-lock" aria-pressed={s.locked} aria-disabled={busy || undefined}
              onClick={() => void act(() => lockSetting(qc, choice.at, s.key, !s.locked), s.locked ? `${name} unlocked` : `${name} locked for levels below`)}>
              <LockIcon size={13} /> {s.locked ? 'Unlock' : 'Lock for levels below'}
            </button>
          )}
        </div>
      )}
      {error && (
        <p className={field.fieldError} role="alert" data-testid="setting-error">
          {error}
        </p>
      )}
      {confirmOff && (
        <ConfirmKBOff
          onCancel={() => setConfirmOff(false)}
          onConfirm={() => {
            setConfirmOff(false)
            void set(false)
          }}
        />
      )}
    </li>
  )
}

/** Turning a KB off confirms first and says its pages are kept (FR-14, FEN-56). */
function ConfirmKBOff({ onCancel, onConfirm }: { onCancel: () => void; onConfirm: () => void }) {
  const id = useId()
  return (
    <Dialog.Root open onOpenChange={(o) => !o && onCancel()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content className={dialog.dialogBox} aria-describedby={`${id}-text`} data-testid="kb-off-dialog">
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>Turn off the knowledge base?</Dialog.Title>
            <Dialog.Close className={button.iconButton} aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <p className={dialog.dialogText} id={`${id}-text`}>
            Knowledge disappears for everyone in the workspaces this applies to. Its folders and pages are kept, and turning it back on restores them unchanged.
          </p>
          <div className={dialog.dialogActions}>
            <Dialog.Close className={button.ghostButton} type="button">
              Cancel
            </Dialog.Close>
            <button type="button" className={button.primaryButton} onClick={onConfirm} data-testid="confirm-kb-off">
              Turn off
            </button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/** Move item i by d places. */
function moved<T>(list: T[], i: number, d: number): T[] {
  const j = i + d
  if (j < 0 || j >= list.length) return list
  const out = [...list]
  ;[out[i], out[j]] = [out[j], out[i]]
  return out
}

type EditorProps<T> = { value: T[]; editable: boolean; busy: boolean; labelledBy: string; onSave: (v: T[]) => Promise<void> }

/** Shared list editing for templates: rename in place, reorder, remove, add, then Save (FEN-57). */
function useDraft<T>(value: T[]) {
  // The editor is keyed by the saved value, so a new value remounts it with a fresh draft.
  const [draft, setDraft] = useState<T[]>(value)
  return { draft, setDraft, dirty: JSON.stringify(draft) !== JSON.stringify(value), reset: () => setDraft(value) }
}

function RowControls({ i, n, label, editable, onMove, onRemove }: { i: number; n: number; label: string; editable: boolean; onMove: (d: number) => void; onRemove: () => void }) {
  if (!editable) return null
  return (
    <span className={rowList.rowActions}>
      <button type="button" className={`${button.iconButton} ${editableRow.rowButton}`} aria-label={`Move ${label} up`} aria-disabled={i === 0 || undefined} onClick={() => i > 0 && onMove(-1)}>
        <ChevronUpIcon size={14} />
      </button>
      <button type="button" className={`${button.iconButton} ${editableRow.rowButton}`} aria-label={`Move ${label} down`} aria-disabled={i === n - 1 || undefined} onClick={() => i < n - 1 && onMove(1)}>
        <ChevronDownIcon size={14} />
      </button>
      <button type="button" className={`${button.iconButton} ${editableRow.rowButton}`} aria-label={`Remove ${label}`} aria-disabled={n === 1 || undefined} onClick={() => n > 1 && onRemove()}>
        <CloseIcon size={14} />
      </button>
    </span>
  )
}

function SaveBar({ dirty, busy, onSave, onReset }: { dirty: boolean; busy: boolean; onSave: () => void; onReset: () => void }) {
  if (!dirty) return null
  return (
    <div className={styles.saveBar}>
      <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={onReset}>
        Discard
      </button>
      <button type="button" className={button.primaryButton} aria-disabled={busy || undefined} onClick={onSave} data-testid="template-save">
        {busy ? 'Saving…' : 'Save'}
      </button>
    </div>
  )
}

/** A whole number of megabytes (the upload limit), saved with Save. */
function MegabytesEditor({
  value,
  editable,
  busy,
  labelledBy,
  testId,
  onSave,
}: {
  value: number
  editable: boolean
  busy: boolean
  labelledBy: string
  testId: string
  onSave: (v: number) => Promise<void>
}) {
  const [draft, setDraft] = useState(String(value))
  const n = Number(draft)
  const valid = /^\d+$/.test(draft.trim()) && n >= 1 && n <= 1024
  if (!editable) return <p className={`${settingRow.settingValue} ${styles.megabytesValue}`}>{value} MB</p>
  return (
    <div className={styles.templateEditor} role="group" aria-labelledby={labelledBy}>
      <label className={styles.megabytesRow}>
        <input
          className={`${field.fieldInput} ${styles.megabytesInput}`}
          type="number"
          inputMode="numeric"
          min={1}
          max={1024}
          step={1}
          value={draft}
          aria-labelledby={labelledBy}
          aria-invalid={!valid || undefined}
          data-testid={testId}
          onChange={(e) => setDraft(e.target.value)}
        />
        <span className={styles.megabytesUnit}>MB</span>
      </label>
      {!valid && <p className={field.fieldError}>Enter a whole number from 1 to 1024.</p>}
      <SaveBar dirty={draft.trim() !== String(value)} busy={busy} onReset={() => setDraft(String(value))} onSave={() => valid && void onSave(n)} />
    </div>
  )
}

function StatusTemplateEditor({ value, editable, busy, labelledBy, onSave }: EditorProps<TemplateStatus>) {
  const { draft, setDraft, dirty, reset } = useDraft(value)
  const update = (i: number, patch: Partial<TemplateStatus>) => setDraft(draft.map((s, j) => (j === i ? { ...s, ...patch } : s)))
  return (
    <div className={styles.templateEditor} role="group" aria-labelledby={labelledBy} data-testid="status-template">
      <ol className={rowList.rowList}>
        {draft.map((s, i) => (
          <li key={i} className={rowList.listRow} data-testid="template-row">
            <StatusIcon category={s.category} label={null} />
            {editable ? (
              <>
                <input className={`${field.fieldInput} ${editableRow.nameInput}`} value={s.name} maxLength={30} aria-label={`Status ${i + 1} name`} onChange={(e) => update(i, { name: e.target.value })} />
                <select className={`${field.fieldInput} ${nativeSelect.nativeSelect} ${editableRow.categorySelect} ${styles.templateCategory}`} value={s.category} aria-label={`Status ${i + 1} category`} onChange={(e) => update(i, { category: e.target.value as StatusCategory })}>
                  {categories.map((c) => (
                    <option key={c} value={c}>
                      {categoryName[c]}
                    </option>
                  ))}
                </select>
              </>
            ) : (
              <span className={`${editableRow.rowText} ${settingRow.settingValue}`}>
                {s.name} <span className={hint.monoHint}>{categoryName[s.category]}</span>
              </span>
            )}
            <RowControls i={i} n={draft.length} label={s.name || `status ${i + 1}`} editable={editable} onMove={(d) => setDraft(moved(draft, i, d))} onRemove={() => setDraft(draft.filter((_, j) => j !== i))} />
          </li>
        ))}
      </ol>
      {editable && draft.length < 30 && (
        <button type="button" className={`${button.ghostButton} ${button.smallButton}`} data-testid="template-add" onClick={() => setDraft([...draft, { name: '', category: 'unstarted' }])}>
          <PlusIcon size={14} /> Add status
        </button>
      )}
      <SaveBar dirty={dirty && editable} busy={busy} onReset={reset} onSave={() => void onSave(draft.map((s) => ({ ...s, name: s.name.trim() })))} />
    </div>
  )
}

function TypeTemplateEditor({ value, editable, busy, labelledBy, onSave }: EditorProps<TemplateType>) {
  const { draft, setDraft, dirty, reset } = useDraft(value)
  return (
    <div className={styles.templateEditor} role="group" aria-labelledby={labelledBy} data-testid="type-template">
      <ol className={rowList.rowList}>
        {draft.map((t, i) => (
          <li key={i} className={rowList.listRow} data-testid="template-row">
            {editable ? (
              <input className={`${field.fieldInput} ${editableRow.nameInput}`} value={t.name} maxLength={30} aria-label={`Issue type ${i + 1} name`} onChange={(e) => setDraft(draft.map((x, j) => (j === i ? { name: e.target.value } : x)))} />
            ) : (
              <span className={`${editableRow.rowText} ${settingRow.settingValue}`}>{t.name}</span>
            )}
            <RowControls i={i} n={draft.length} label={t.name || `type ${i + 1}`} editable={editable} onMove={(d) => setDraft(moved(draft, i, d))} onRemove={() => setDraft(draft.filter((_, j) => j !== i))} />
          </li>
        ))}
      </ol>
      {editable && draft.length < 30 && (
        <button type="button" className={`${button.ghostButton} ${button.smallButton}`} data-testid="template-add" onClick={() => setDraft([...draft, { name: '' }])}>
          <PlusIcon size={14} /> Add issue type
        </button>
      )}
      <SaveBar dirty={dirty && editable} busy={busy} onReset={reset} onSave={() => void onSave(draft.map((t) => ({ name: t.name.trim() })))} />
    </div>
  )
}
