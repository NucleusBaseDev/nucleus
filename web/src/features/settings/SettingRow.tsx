import { useQueryClient } from '@tanstack/react-query'
import { Dialog } from 'radix-ui'
import { useId, useRef, useState, type ReactNode } from 'react'
import {
  clearSetting,
  levelName,
  lockSetting,
  setSetting,
  settingsErrorCopy,
  type EffectiveSetting,
  type SettingLevel,
  type TemplateStatus,
  type TemplateType,
} from '../../data/settings'
import { Button, IconButton } from '../../ui/Button'
import { Switch } from '../../ui/Switch'
import { announce } from '../../ui/announce'
import { CloseIcon } from '../../ui/icons'
import { MegabytesEditor } from './MegabytesEditor'
import { useAbove, useLevelNames } from './levelNames'
import { SettingSource } from './SettingSource'
import { TemplateList } from './TemplateList'
import type { LevelChoice } from './useSettingLevels'
import settingRow from './settingRow.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'

const levelOrder: SettingLevel[] = ['instance', 'org', 'workspace', 'project']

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
    label: 'Keep old versions for',
    help: 'Older versions are removed by themselves. This period is fixed.',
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

/** A setting's value in words, as the help names the one of a level above. */
function inWords(type: string, value: unknown): string {
  if (type === 'bool') return value === true ? 'On' : 'Off'
  if (type === 'megabytes') return `${Number(value)} MB`
  return Array.isArray(value) ? value.map((v: TemplateStatus | TemplateType) => v.name).join(', ') : ''
}

/** One setting of a level: its value, where that comes from, and what an admin may do with it (EXPERIENCE Setting row). */
export function SettingRow({ s, choice, canEdit }: { s: EffectiveSetting; choice: LevelChoice; canEdit: boolean }) {
  const qc = useQueryClient()
  const id = useId()
  const above = useAbove()
  const nameOf = useLevelNames()
  const nameRef = useRef<HTMLParagraphElement>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [confirmOff, setConfirmOff] = useState(false)
  const lockedAbove = s.state === 'locked'
  const editable = canEdit && s.settable && !lockedAbove
  const hasBelow = s.levels.some((l) => levelOrder.indexOf(l) > levelOrder.indexOf(choice.level))
  const fixed = s.type === 'days'
  const name = copy[s.key]?.label ?? s.key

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
  const describedBy = `${id}-help ${id}-state`

  let value: ReactNode
  let list: ReactNode
  if (s.type === 'bool') {
    const on = s.value === true
    value = (
      <Switch
        checked={on}
        locked={!editable}
        busy={busy}
        aria-labelledby={`${id}-name`}
        aria-describedby={describedBy}
        data-testid={`setting-${s.key}`}
        onChange={() => {
          if (on && s.key === 'kb_enabled') setConfirmOff(true)
          else void set(!on)
        }}
      />
    )
  } else if (fixed || (s.type === 'megabytes' && !editable)) {
    const words = fixed ? (typeof s.value === 'number' ? `${s.value} days` : 'Unavailable') : `${Number(s.value)} MB`
    value = <span className={settingRow.fixedValue} role="group" tabIndex={0} aria-labelledby={`${id}-name`} aria-describedby={describedBy} data-testid={`setting-${s.key}`}>{words}</span>
  } else if (s.type === 'megabytes') {
    value = <MegabytesEditor key={String(s.value)} value={Number(s.value)} busy={busy} labelledBy={`${id}-name`} describedBy={describedBy} testId={`setting-${s.key}`} onSave={set} />
  } else {
    list = (
      <TemplateList statuses={s.type === 'status_template'} value={s.value as (TemplateStatus | TemplateType)[]} own={editable && s.state === 'overridden'}
        changeFor={editable ? (choice.level === 'instance' ? 'the instance' : nameOf(choice.level)) : undefined}
        busy={busy} labelledBy={`${id}-name`} describedBy={describedBy} next={nameRef}
        onSave={(next) => setSetting(qc, choice.at, s.key, next)} onOwn={() => void act(() => setSetting(qc, choice.at, s.key, s.value), `${nameOf(choice.level)} has its own list now`)} />
    )
  }
  const help = [
    copy[s.key]?.help,
    !fixed && above(s, (v) => inWords(s.type, v)),
    s.locked && 'Locked for the levels below.',
    !fixed && !s.settable && !lockedAbove && `Set at ${s.levels.map((l) => levelName[l].toLowerCase()).join(', ')}.`,
  ].filter(Boolean).join(' ')

  return (
    <li className={settingRow.settingRow} data-testid="setting-row" data-key={s.key} data-state={s.state} data-locked={lockedAbove || undefined} data-wide={!!list || undefined}>
      <div className={settingRow.settingWords}>
        <p className={settingRow.settingName} id={`${id}-name`} ref={nameRef} tabIndex={-1}>{name}</p>
        <p className={settingRow.settingHelp} id={`${id}-help`}>{help}</p>
      </div>
      {value && <div className={settingRow.settingValue}>{value}</div>}
      <SettingSource
        s={fixed ? { ...s, state: 'locked', source: 'instance' } : s}
        name={name}
        tagId={`${id}-state`}
        busy={busy}
        keepFocus={nameRef}
        onReset={editable ? () => void act(() => clearSetting(qc, choice.at, s.key), `${name} reset`) : undefined}
        onLock={editable && hasBelow ? () => void act(() => lockSetting(qc, choice.at, s.key, !s.locked), s.locked ? `${name} unlocked` : `${name} locked for levels below`) : undefined}
      />
      <div className={settingRow.settingWide}>
        {list}
        {error && <p className={field.fieldError} role="alert" data-testid="setting-error">{error}</p>}
      </div>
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
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <p className={dialog.dialogText} id={`${id}-text`}>
            Knowledge disappears for everyone in the workspaces this applies to. Its folders and pages are kept, and turning it back on restores them unchanged.
          </p>
          <div className={dialog.dialogActions}>
            <Dialog.Close asChild>
              <Button>
                Cancel
              </Button>
            </Dialog.Close>
            <Button kind="main" onClick={onConfirm} data-testid="confirm-kb-off">
              Turn off
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
