import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { command } from '../../data/client'
import { clearSetting, setSetting, settingsErrorCopy, type SettingsAt } from '../../data/settings'
import { themeImageError, uploadThemeImage } from '../../data/themeImages'
import { announce } from '../../ui/announce'
import { ContextLogo } from '../../ui/ContextLogo'
import settingRow from './settingRow.module.css'
import button from '../../ui/button.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'

export function Branding({ at, name, logo, canEdit }: { at: SettingsAt; name: string; logo: unknown; canEdit: boolean }) {
  const qc = useQueryClient()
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
        <form onSubmit={(e) => { e.preventDefault(); void save(rename, `${label} saved`) }}>
          <label className={settingRow.settingName}>
            {label}
            <input className={field.fieldInput} value={draft} disabled={busy} onChange={(e) => setDraft(e.target.value)} />
          </label>
          <div className={settingRow.settingActions}>
            <button className={button.primaryButton} disabled={busy || !draft.trim() || draft.trim() === name}>Save name</button>
          </div>
        </form>
      )}
      <div className={settingRow.settingActions}>
        <ContextLogo name={name} logo={logo} />
        {canEdit ? (
          <>
            <label className={settingRow.settingName}>
              Logo
              <input
                className={field.fieldInput}
                type="file"
                accept="image/png,image/jpeg,image/webp,image/gif,image/avif"
                disabled={busy}
                onChange={(e) => {
                  const file = e.target.files?.[0]
                  e.target.value = ''
                  if (file) void save(async () => {
                    const id = await uploadThemeImage(at, file, 'logo')
                    await setSetting(qc, at, 'logo', id)
                  }, 'Logo saved', themeImageError)
                }}
              />
            </label>
            {!!logo && <button className={button.ghostButton} disabled={busy} onClick={() => void save(() => clearSetting(qc, at, 'logo'), 'Logo removed')}>Remove logo</button>}
          </>
        ) : <span className={settingRow.settingName}>{name}</span>}
      </div>
      {busy && <p role="status" className={hint.helpText}>Saving…</p>}
      {error && <p role="alert" className={field.fieldError}>{error}</p>}
    </li>
  )
}
