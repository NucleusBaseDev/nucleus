import { useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { command } from '../../data/client'
import { clearSetting, setSetting, settingsErrorCopy, type SettingsAt } from '../../data/settings'
import { themeImageError, uploadThemeImage } from '../../data/themeImages'
import { Button } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { ContextLogo } from '../../ui/ContextLogo'
import { FileButton, IMAGE_TYPES } from '../../ui/FileButton'
import styles from './Branding.module.css'
import settingRow from './settingRow.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'

export function Branding({ at, name, logo, canEdit }: { at: SettingsAt; name: string; logo: unknown; canEdit: boolean }) {
  const qc = useQueryClient()
  const nameId = useId()
  const [draft, setDraft] = useState(name)
  const [busy, setBusy] = useState<'name' | 'logo' | 'remove'>()
  const [error, setError] = useState('')
  const errorId = useId()
  const label = at.workspaceId ? 'Workspace name' : 'Organization name'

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
    <li className={settingRow.settingRow} aria-busy={!!busy}>
      {!at.projectId && canEdit && (
        <form className={styles.nameForm} onSubmit={(e) => { e.preventDefault(); void save('name', rename, `${label} saved`) }}>
          <label className={settingRow.settingName} htmlFor={nameId}>{label}</label>
          <div className={styles.nameRow}>
            <input id={nameId} className={`${field.fieldInput} ${styles.nameInput}`} value={draft} disabled={!!busy} onChange={(e) => setDraft(e.target.value)} />
            <Button type="submit" kind="main" busy={busy === 'name'} busyLabel="Saving…" unavailable={busy ? 'The logo is being saved.' : !draft.trim() ? 'Type a name first.' : draft.trim() === name ? 'The name hasn’t changed.' : undefined}>Save name</Button>
          </div>
        </form>
      )}
      <div className={styles.logoRow} data-testid="logo-row">
        <ContextLogo name={name} logo={logo} />
        {canEdit ? (
          <>
            <span className={settingRow.settingName}>Logo</span>
            <div className={styles.logoControls}>
              <FileButton label="Logo" text="Choose image" accept={IMAGE_TYPES} busy={busy === 'logo'} disabled={!!busy && busy !== 'logo'} aria-describedby={error ? errorId : undefined} onChoose={(file) => void save('logo', async () => {
                const id = await uploadThemeImage(at, file, 'logo')
                await setSetting(qc, at, 'logo', id)
              }, 'Logo saved', themeImageError)} />
              {!!logo && <Button busy={busy === 'remove'} disabled={!!busy && busy !== 'remove'} onClick={() => void save('remove', () => clearSetting(qc, at, 'logo'), 'Logo removed')}>Remove logo</Button>}
            </div>
          </>
        ) : <span className={settingRow.settingName}>{name}</span>}
      </div>
      {busy && <p role="status" className={hint.helpText}>Saving…</p>}
      {error && <p role="alert" id={errorId} className={field.fieldError}>{error}</p>}
    </li>
  )
}
