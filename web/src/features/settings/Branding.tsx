import { useQueryClient } from '@tanstack/react-query'
import { useId, useRef, useState } from 'react'
import { command } from '../../data/client'
import { clearSetting, setSetting, settingsErrorCopy, type EffectiveSetting, type SettingsAt } from '../../data/settings'
import { themeImageError, uploadThemeImage } from '../../data/themeImages'
import { Button } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { ContextLogo } from '../../ui/ContextLogo'
import { FileButton, IMAGE_TYPES } from '../../ui/FileButton'
import { SourceTag } from './SettingSource'
import { useUnsaved } from './unsaved'
import styles from './Branding.module.css'
import settingRow from './settingRow.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'

/** A level's name and logo, as two rows; the name has a level of its own only for an organization and a workspace. */
export function Branding({ at, name, logo, canEdit }: { at: SettingsAt; name: string; logo: EffectiveSetting; canEdit: boolean }) {
  const qc = useQueryClient()
  const nameId = useId()
  const [draft, setDraft] = useState(name)
  const [last, setLast] = useState(name)
  // Saved, or renamed elsewhere: the field follows, unless something else is being typed in it.
  if (name !== last) {
    setLast(name)
    if (draft === last || draft.trim() === name) setDraft(name)
  }
  const [busy, setBusy] = useState<'name' | 'logo' | 'remove'>()
  const [error, setError] = useState('')
  const errorId = useId()
  useUnsaved(!at.projectId && canEdit && draft.trim() !== name)
  const label = at.workspaceId ? 'Workspace name' : 'Organization name'
  const nameInput = useRef<HTMLInputElement>(null)
  const changed = draft.trim() !== name

  async function save(what: 'name' | 'logo' | 'remove', action: () => Promise<unknown>, message: string, describe = settingsErrorCopy) {
    if (busy || !canEdit) return
    setBusy(what)
    setError('')
    try {
      await action()
      announce(message)
    } catch (err) {
      setError(describe(err))
    } finally {
      setBusy(undefined)
    }
  }

  async function rename() {
    await command(at.workspaceId ? 'org.RenameWorkspace' : 'org.RenameOrg', { ...at, name: draft.trim() })
    await Promise.all([qc.invalidateQueries({ queryKey: ['org', at.orgId] }), qc.invalidateQueries({ queryKey: ['orgs'] })])
  }

  return (
    <>
      {!at.projectId && canEdit && (
        <li aria-busy={busy === 'name'}>
          <form className={settingRow.settingRow} onSubmit={(e) => {
            e.preventDefault()
            // The button goes once the name is saved.
            nameInput.current?.focus()
            void save('name', rename, `${label} saved`)
          }}>
            <div className={settingRow.settingWords}>
              <label className={settingRow.settingName} htmlFor={nameId}>{label}</label>
              <p className={settingRow.settingHelp} id={`${nameId}-help`}>Shown in the navigation and in links.</p>
            </div>
            <div className={settingRow.settingValue}>
              <input id={nameId} ref={nameInput} className={field.fieldInput} value={draft} readOnly={!!busy} aria-describedby={`${nameId}-help`} onChange={(e) => setDraft(e.target.value)} />
            </div>
            <div className={settingRow.settingSource}>
              {changed
                ? <Button type="submit" kind="main" busy={busy === 'name'} busyLabel="Saving…" unavailable={busy ? 'The logo is being saved.' : draft.trim() ? undefined : 'Type a name first.'}>Save name</Button>
                : <SourceTag s={{ state: 'overridden', source: 'org' }} />}
            </div>
          </form>
        </li>
      )}
      {!at.projectId && !canEdit && (
        <li className={settingRow.settingRow}>
          <div className={settingRow.settingWords}><span className={settingRow.settingName}>{label}</span></div>
          <div className={`${settingRow.settingValue} ${settingRow.fixedValue}`}>{name}</div>
        </li>
      )}
      <li className={settingRow.settingRow} aria-busy={!!busy && busy !== 'name'} data-testid="logo-row">
        <div className={settingRow.settingWords}>
          <span className={settingRow.settingName}>Logo</span>
          <p className={settingRow.settingHelp}>Shown beside the title of every screen here.</p>
        </div>
        <div className={`${settingRow.settingValue} ${styles.logoControls}`}>
          <ContextLogo name={name} logo={logo.value} />
          {canEdit && (
            <>
              <FileButton label="Logo" text="Choose image" accept={IMAGE_TYPES} busy={busy === 'logo'} disabled={!!busy && busy !== 'logo'} aria-describedby={error ? errorId : undefined} onChoose={(file) => void save('logo', async () => {
                const id = await uploadThemeImage(at, file, 'logo')
                await setSetting(qc, at, 'logo', id)
              }, 'Logo saved', themeImageError)} />
              {!!logo.value && <Button busy={busy === 'remove'} disabled={!!busy && busy !== 'remove'} onClick={() => void save('remove', () => clearSetting(qc, at, 'logo'), 'Logo removed')}>Remove logo</Button>}
            </>
          )}
        </div>
        <div className={settingRow.settingSource}>{!!logo.value && <SourceTag s={logo} />}</div>
        <div className={settingRow.settingWide}>
          {busy && <p role="status" className={hint.helpText}>Saving…</p>}
          {error && <p role="alert" id={errorId} className={field.fieldError}>{error}</p>}
        </div>
      </li>
    </>
  )
}
