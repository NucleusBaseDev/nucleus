import { useQueryClient } from '@tanstack/react-query'
import { Dialog, Popover } from 'radix-ui'
import { useEffect, useRef, useState, type CSSProperties } from 'react'
import {
  clearSetting, levelName, lockSetting, setSetting, settingsErrorCopy,
  type EffectiveSetting, type SettingLevel, type SettingsAt,
} from '../../data/settings'
import { themeImageError, uploadThemeImage } from '../../data/themeImages'
import { announce } from '../../ui/announce'
import { contrast, presets, themeTokens, type ContextTheme, type ThemeVariant } from '../../ui/contextTheme'
import type { Theme } from '../../ui/theme'
import settingRow from './settingRow.module.css'
import choiceButtons from './choiceButtons.module.css'
import button from '../../ui/button.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import styles from './ThemeEditor.module.css'

const modes = ['light', 'dark'] as const
const labels = { light: 'Light', dark: 'Dark' }
const images = ['cover', 'background'] as const
type ImageKind = typeof images[number]
type Preset = keyof typeof presets
const names: Record<Preset, string> = {
  nucleus: 'Nucleus Dark', deeper: 'Deeper', graphite: 'Graphite', ink: 'Ink',
  obsidian: 'Obsidian', slate: 'Slate', 'warm-charcoal': 'Warm charcoal',
}
type Files = Partial<Record<Theme, Partial<Record<ImageKind, { file: File; url: string }>>>>
type Props = { at: SettingsAt; level: SettingLevel; setting: EffectiveSetting; canEdit: boolean }

function Appearance({ theme, mode, files, update, choose }: {
  theme: ContextTheme; mode: Theme; files: Files
  update: (value: ThemeVariant) => void
  choose: (key: ImageKind, file?: File) => void
}) {
  const v = theme[mode] ?? {}
  const label = labels[mode]
  const tokens = themeTokens(theme, mode)
  const accent = v.accent ?? (mode === 'light' ? '#0e9f8c' : '#3be8b5')
  return (
    <div className={styles.appearance}>
      <strong>{label}</strong>
      <label>Accent
        <span><input type="color" aria-label={label + ' accent'} value={accent} onChange={(e) => update({ accent: e.target.value })} /> <code>{accent.toUpperCase()}</code></span>
      </label>
      <label>Font
        <select className={field.fieldInput} aria-label={label + ' font'} value={v.font ?? 'system'} onChange={(e) => update({ font: e.target.value as ThemeVariant['font'] })}>
          <option value="system">System</option>
          <option value="inter">Inter</option>
          <option value="source-sans-3">Source Sans 3</option>
          <option value="ibm-plex-mono">IBM Plex Mono (code)</option>
        </select>
      </label>
      <label>Density
        <select className={field.fieldInput} aria-label={label + ' density'} value={v.density ?? 'airy'} onChange={(e) => update({ density: e.target.value as ThemeVariant['density'] })}>
          <option value="airy">Airy</option>
          <option value="compact">Compact</option>
        </select>
      </label>
      <label>Corner radius · {v.radius ?? 24}px
        <input type="range" min="0" max="32" aria-label={label + ' corner radius'} value={v.radius ?? 24} onChange={(e) => update({ radius: e.target.valueAsNumber })} />
      </label>
      {images.map((key) => (
        <div key={key}>
          <label>{key === 'cover' ? 'Cover' : 'Background'}
            <span className={styles.imageThumbnail} style={{ backgroundImage: files[mode]?.[key] ? 'url("' + files[mode][key].url + '")' : tokens['--theme-' + key] }} />
            <input type="file" aria-label={label + ' ' + key} accept="image/png,image/jpeg,image/webp,image/gif,image/avif" onChange={(e) => {
              const file = e.target.files?.[0]
              e.target.value = ''
              if (file) choose(key, file)
            }} />
          </label>
          {(v[key] || files[mode]?.[key]) && (
            <button className={`${button.ghostButton} ${button.smallButton}`} aria-label={'Remove ' + label + ' ' + key} onClick={() => choose(key)}>Remove {key}</button>
          )}
        </div>
      ))}
    </div>
  )
}

function Sample({ theme, mode, files }: { theme: ContextTheme; mode: Theme; files: Files }) {
  const tokens = themeTokens(theme, mode)
  const cover = files[mode]?.cover?.url
  const background = files[mode]?.background?.url
  return (
    <div className={styles.themeSample} data-theme-sample="" data-theme={mode} data-density={theme[mode]?.density} style={{
      ...tokens,
      '--theme-background': background ? 'url("' + background + '")' : tokens['--theme-background'] ?? 'none',
      '--theme-cover': cover ? 'url("' + cover + '")' : tokens['--theme-cover'] ?? 'none',
    } as CSSProperties}>
      <section>
        <div className={styles.sampleCover} />
        <strong>Today</strong>
        <p>Review the roadmap</p>
        <strong>Board</strong>
        <div className={styles.sampleBoard}>
          <div>To do<p><code>DES-4</code> Sketch</p></div>
          <div>In progress<p><code>DES-3</code> Review</p></div>
        </div>
      </section>
    </div>
  )
}

function warnings(theme: ContextTheme) {
  return modes.flatMap((mode) => {
    const accent = theme[mode]?.accent
    if (!accent) return []
    const tokens = themeTokens(theme, mode)
    const surfaces = mode === 'light' ? ['#FFFFFF'] : [
      tokens['--box'] ?? '#111214', tokens['--card'] ?? '#18191C', tokens['--menu'] ?? '#16171A',
    ]
    const box = surfaces.reduce((a, b) => contrast(accent, a) < contrast(accent, b) ? a : b)
    const ratio = contrast(accent, box)
    return ratio >= 4.5 ? [] : [{ mode, accent, box, ratio, fix: tokens['--accent-text'] }]
  })
}

export function ThemeEditor({ at, level, setting, canEdit }: Props) {
  const qc = useQueryClient()
  const [draft, setDraft] = useState<ContextTheme | null>(null)
  const [files, setFiles] = useState<Files>({})
  const urls = useRef(new Set<string>())
  useEffect(() => {
    const active = urls.current
    return () => active.forEach((url) => URL.revokeObjectURL(url))
  }, [])
  const [preview, setPreview] = useState(false)
  const [mode, setMode] = useState<Theme>('light')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirmed, setConfirmed] = useState(false)
  const editable = canEdit && setting.settable && setting.state !== 'locked'
  const saved = setting.value as ContextTheme
  const theme = editable && draft ? draft : saved
  const issues = warnings(theme)
  const inheritedImages = setting.state === 'inherited' && modes.some((m) => images.some((k) => saved[m]?.[k]))
  const source = levelName[setting.source].toLowerCase()

  function edit(next: ContextTheme | null) {
    setDraft(next)
    setError('')
    setConfirmed(false)
  }

  function reset(next: ContextTheme | null) {
    urls.current.forEach((url) => URL.revokeObjectURL(url))
    urls.current.clear()
    setFiles({})
    edit(next)
    setPreview(false)
  }

  function update(m: Theme, patch: ThemeVariant) {
    const next = { ...theme, [m]: { ...theme[m], ...patch } }
    // Asset IDs belong to one level. A new override needs its own images.
    if (inheritedImages) for (const variant of modes) {
      if (!next[variant]) continue
      next[variant] = { ...next[variant] }
      for (const key of images) delete next[variant][key]
    }
    edit(next)
  }

  function choose(m: Theme, key: ImageKind, file?: File) {
    const old = files[m]?.[key]
    if (old) {
      URL.revokeObjectURL(old.url)
      urls.current.delete(old.url)
    }
    const pending = file && { file, url: URL.createObjectURL(file) }
    if (pending) urls.current.add(pending.url)
    setFiles({ ...files, [m]: { ...files[m], [key]: pending } })
    update(m, { [key]: undefined })
  }

  async function save(action: 'apply' | 'clear' | 'lock') {
    if (busy || !editable) return
    setError('')
    setBusy(true)
    let uploading = false
    try {
      if (action === 'lock') await lockSetting(qc, at, 'theme', !setting.locked)
      else if (action === 'clear') await clearSetting(qc, at, 'theme')
      else {
        const value = structuredClone(theme)
        uploading = true
        for (const m of modes) for (const key of images) {
          const file = files[m]?.[key]?.file
          if (file) (value[m] ??= {})[key] = await uploadThemeImage(at, file, key)
        }
        uploading = false
        await setSetting(qc, at, 'theme', value)
      }
      if (action !== 'lock') reset(null)
      announce(action === 'lock' ? 'Theme lock updated' : 'Theme saved')
    } catch (err) {
      setError(uploading ? themeImageError(err) : settingsErrorCopy(err))
    } finally {
      setBusy(false)
    }
  }

  const actions = editable && (
    <>
      {issues.map(({ mode: m, accent, ratio, box, fix }) => (
        <div key={m} className={styles.contrastWarning} role="alert">
          {labels[m]} accent <code>{accent}</code> is <strong>{(Math.floor(ratio * 100) / 100).toFixed(2)}:1</strong> on <code>{box}</code>. Text needs 4.5:1 (AA).
          <button className={`${button.ghostButton} ${button.smallButton}`} disabled={busy} onClick={() => update(m, { accent: fix })}>Use {fix} for {labels[m]} accent</button>
        </div>
      ))}
      {issues.length > 0 && draft && (
        <label><input type="checkbox" checked={confirmed} disabled={busy} onChange={(e) => setConfirmed(e.target.checked)} /> Keep these colors anyway</label>
      )}
      {error && <p role="alert" className={field.fieldError}>{error}</p>}
      <div className={settingRow.settingActions}>
        <Dialog.Root>
          <Dialog.Trigger className={button.ghostButton} disabled={busy || !draft}>Discard</Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className={dialog.scrim} />
            <Dialog.Content className={dialog.dialogBox}>
              <Dialog.Title className={dialog.dialogTitle}>Discard theme changes?</Dialog.Title>
              <Dialog.Description className={dialog.dialogText}>Restore the saved colors, layout and images.</Dialog.Description>
              <div className={dialog.dialogActions}>
                <Dialog.Close className={button.ghostButton}>Cancel</Dialog.Close>
                <Dialog.Close className={button.primaryButton} onClick={() => reset(null)}>Discard changes</Dialog.Close>
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
        <button className={button.primaryButton} disabled={busy || !draft || (issues.length > 0 && !confirmed)} onClick={() => void save('apply')}>Apply to {levelName[level].toLowerCase()}</button>
      </div>
    </>
  )

  return (
    <section className={styles.themeEditor} aria-label="Theme editor" aria-busy={busy}>
      <p className={settingRow.settingState}>
        {setting.state === 'locked' ? 'Locked by ' + source : setting.state === 'overridden' ? 'Set here' : setting.source === 'default' ? 'Default' : 'Inherited from ' + source}
        {setting.locked && ' · Locked for levels below'}
      </p>
      <p className={hint.helpText}>Every preset pairs Nucleus Light with a dark theme. Choosing one resets both appearances.</p>
      {inheritedImages && editable && <p className={hint.helpText}>Inherited images stay at their original level. Choose new images for this override.</p>}
      <fieldset disabled={!editable || busy}>
        <legend>Preset</legend>
        <div className={`${choiceButtons.choiceButtons} ${styles.presets}`}>
          {(Object.keys(names) as Preset[]).map((preset) => (
            <button key={preset} aria-pressed={(theme.preset ?? 'nucleus') === preset} onClick={() => reset({ preset })}>
              <span data-theme="dark" style={presets[preset] as CSSProperties} aria-hidden="true" />
              {names[preset]}
            </button>
          ))}
        </div>
        <div className={styles.appearances}>
          {modes.map((m) => (
            <Appearance
              key={m}
              theme={theme}
              mode={m}
              files={editable ? files : {}}
              update={(patch) => update(m, patch)}
              choose={(key, file) => choose(m, key, file)}
            />
          ))}
        </div>
      </fieldset>
      <Popover.Root modal open={preview} onOpenChange={setPreview}>
        <Popover.Trigger className={button.ghostButton}>Preview</Popover.Trigger>
        <Popover.Portal>
          <Popover.Content className={styles.themePreview} aria-label="Theme preview" collisionPadding={12} sideOffset={8}>
            <div className={`${choiceButtons.choiceButtons} ${styles.previewTabs}`}>
              {modes.map((m) => <button key={m} aria-pressed={mode === m} onClick={() => setMode(m)}>{labels[m]}</button>)}
              <Popover.Close>Close</Popover.Close>
            </div>
            <Sample theme={theme} files={editable ? files : {}} mode={mode} />
            <p className={hint.helpText}>Preview only</p>
            {actions}
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
      {!preview && actions}
      {editable && (
        <div className={settingRow.settingActions}>
          {setting.state === 'overridden' && <button className={`${button.ghostButton} ${button.smallButton} ${settingRow.smallAction}`} disabled={busy} onClick={() => void save('clear')}>
            {level === 'instance' ? 'Revert to instance default' : 'Revert to inherited'}
          </button>}
          {level !== 'project' && <button className={`${button.ghostButton} ${button.smallButton} ${settingRow.smallAction}`} disabled={busy} aria-pressed={setting.locked} onClick={() => void save('lock')}>
            {setting.locked ? 'Unlock' : 'Lock for levels below'}
          </button>}
        </div>
      )}
    </section>
  )
}
