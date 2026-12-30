import { useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { command } from '../../data/client'
import { clearSetting, setSetting, settingsErrorCopy, type SettingsAt } from '../../data/settings'
import { themeImageError, uploadThemeImage } from '../../data/themeImages'
import { announce } from '../../ui/announce'
import { ContextLogo } from '../../ui/ContextLogo'
import { FileButton } from './FileButton'
import styles from './Branding.module.css'
import settingRow from './settingRow.module.css'
import button from '../../ui/button.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'

export function Branding({ at, name, logo, canEdit }: { at: SettingsAt; name: string; logo: unknown; canEdit: boolean }) {
  const qc = useQueryClient()
  const nameId = useId()
  const [draft, setDraft] = useState(name)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const label = at.workspaceId ? 'Workspace name' : 'Organization name'

  async function save(action: () => Promise<unknown>, message: string, describe = settingsErrorCopy) {
    if (busy || !canEdit) return
    setBusy(true)
    setError('')
    try {
      await action()
      announce(message)
    } catch (err) {
      setError(describe(err))
    } finally {
      setBusy(false)
    }
  }

  async function rename() {
    await command(at.workspaceId ? 'org.RenameWorkspace' : 'org.RenameOrg', { ...at, name: draft.trim() })
    await Promise.all([qc.invalidateQueries({ queryKey: ['org', at.orgId] }), qc.invalidateQueries({ queryKey: ['orgs'] })])
  }

  return (
    <li className={settingRow.settingRow} aria-busy={busy}>
      {!at.projectId && canEdit && (
        <form className={styles.nameForm} onSubmit={(e) => { e.preventDefault(); void save(rename, `${label} saved`) }}>
          <label className={settingRow.settingName} htmlFor={nameId}>{label}</label>
          <div className={styles.nameRow}>
            <input id={nameId} className={`${field.fieldInput} ${styles.nameInput}`} value={draft} disabled={busy} onChange={(e) => setDraft(e.target.value)} />
            <button className={button.primaryButton} disabled={busy || !draft.trim() || draft.trim() === name}>Save name</button>
          </div>
        </form>
      )}
      <div className={styles.logoRow} data-testid="logo-row">
        <ContextLogo name={name} logo={logo} />
        {canEdit ? (
          <>
            <span className={settingRow.settingName}>Logo</span>
            <div className={styles.logoControls}>
              <FileButton label="Logo" disabled={busy} onChoose={(file) => void save(async () => {
                const id = await uploadThemeImage(at, file, 'logo')
                await setSetting(qc, at, 'logo', id)
              }, 'Logo saved', themeImageError)} />
              {!!logo && <button className={button.ghostButton} disabled={busy} onClick={() => void save(() => clearSetting(qc, at, 'logo'), 'Logo removed')}>Remove logo</button>}
            </div>
          </>
        ) : <span className={settingRow.settingName}>{name}</span>}
      </div>
      {busy && <p role="status" className={hint.helpText}>Saving…</p>}
      {error && <p role="alert" className={field.fieldError}>{error}</p>}
    </li>
  )
}
