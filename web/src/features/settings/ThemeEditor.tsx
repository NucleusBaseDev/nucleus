import { useQueryClient } from '@tanstack/react-query'
import { Dialog, Popover } from 'radix-ui'
import { useEffect, useId, useRef, useState, type CSSProperties } from 'react'
import {
  clearSetting, levelName, lockSetting, setSetting, settingsErrorCopy,
  type EffectiveSetting, type SettingLevel, type SettingsAt,
} from '../../data/settings'
import { themeImageError, uploadThemeImage } from '../../data/themeImages'
import { Button } from '../../ui/Button'
import { CheckBox } from '../../ui/CheckBox'
import { ColorField } from '../../ui/ColorField'
import { Segmented } from '../../ui/Segmented'
import { Select } from '../../ui/Select'
import { Slider } from '../../ui/Slider'
import { announce } from '../../ui/announce'
import { contrast, presets, themeTokens, type ContextTheme, type ThemeVariant } from '../../ui/contextTheme'
import type { Theme } from '../../ui/theme'
import { FileButton, IMAGE_TYPES } from '../../ui/FileButton'
import { useAbove, useLevelNames } from './levelNames'
import { SettingSource } from './SettingSource'
import { useUnsaved } from './unsaved'
import settingRow from './settingRow.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import styles from './ThemeEditor.module.css'

const modes = ['light', 'dark'] as const
const labels = { light: 'Light', dark: 'Dark' }
const PREVIEWS = modes.map((m) => ({ value: m, label: labels[m] }))
const FONTS = [
  { value: 'system', label: 'System' },
  { value: 'inter', label: 'Inter' },
  { value: 'source-sans-3', label: 'Source Sans 3' },
  { value: 'ibm-plex-mono', label: 'IBM Plex Mono (code)' },
] as const
const DENSITIES = [{ value: 'airy', label: 'Airy' }, { value: 'compact', label: 'Compact' }] as const
const images = ['cover', 'background'] as const
type ImageKind = typeof images[number]
type Preset = keyof typeof presets
const names: Record<Preset, string> = {
  nucleus: 'Nucleus Dark', deeper: 'Deeper', graphite: 'Graphite', ink: 'Ink',
  obsidian: 'Obsidian', slate: 'Slate', 'warm-charcoal': 'Warm charcoal',
}
type Files = Partial<Record<Theme, Partial<Record<ImageKind, { file: File; url: string }>>>>
type Props = { at: SettingsAt; level: SettingLevel; setting: EffectiveSetting; canEdit: boolean }

function Appearance({ theme, mode, files, disabled, busy, update, choose }: {
  theme: ContextTheme; mode: Theme; files: Files; disabled: boolean; busy: boolean
  update: (value: ThemeVariant) => void
  choose: (key: ImageKind, file?: File) => void
}) {
  const v = theme[mode] ?? {}
  const label = labels[mode]
  const tokens = themeTokens(theme, mode)
  const accent = v.accent ?? (mode === 'light' ? '#0e9f8c' : '#3be8b5')
  const radius = v.radius ?? 24
  const id = useId()
  const shared = { disabled, busy }
  return (
    <div className={styles.appearance}>
      <strong>{label}</strong>
      <div>
        <label className={styles.label} htmlFor={id + 'accent'}>Accent</label>
        <ColorField {...shared} id={id + 'accent'} label={label + ' accent'} value={accent} onChange={(next) => update({ accent: next })} />
      </div>
      <div>
        <label className={styles.label} htmlFor={id + 'font'}>Font</label>
        <Select {...shared} id={id + 'font'} aria-label={label + ' font'} options={FONTS} value={v.font ?? 'system'} onChange={(font) => update({ font })} />
      </div>
      <div>
        <label className={styles.label} htmlFor={id + 'density'}>Density</label>
        <Select {...shared} id={id + 'density'} aria-label={label + ' density'} options={DENSITIES} value={v.density ?? 'airy'} onChange={(density) => update({ density })} />
      </div>
      <div>
        <div className={styles.label}>Corner radius · <span className={styles.number}>{radius}px</span></div>
        <Slider {...shared} data-testid={mode + '-radius'} label={label + ' corner radius'} min={0} max={32} value={radius} valueText={radius + 'px'} onChange={(next) => update({ radius: next })} />
      </div>
      {images.map((key) => (
        <div key={key} className={styles.image}>
          {key === 'cover' ? 'Cover' : 'Background'}
          <div className={styles.imageRow}>
            <span className={styles.imageThumbnail} style={{ backgroundImage: files[mode]?.[key] ? 'url("' + files[mode][key].url + '")' : tokens['--theme-' + key] }} />
            <FileButton label={label + ' ' + key} text="Choose image" accept={IMAGE_TYPES} {...shared} onChoose={(file) => choose(key, file)} />
            {!disabled && (v[key] || files[mode]?.[key]) && (
              <Button busy={busy} aria-label={'Remove ' + label + ' ' + key} onClick={() => choose(key)}>Remove {key}</Button>
            )}
          </div>
          {files[mode]?.[key] && <span className={styles.fileName}>{files[mode][key].file.name}</span>}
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
  // A reset starts the fields again, also one that shows a color that isn't right yet.
  const [resets, setResets] = useState(0)
  const [preview, setPreview] = useState(false)
  const [mode, setMode] = useState<Theme>('light')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState<'apply' | 'clear' | 'lock'>()
  const saving = busy ? 'The theme is being saved.' : undefined
  const [confirmed, setConfirmed] = useState(false)
  const editable = canEdit && setting.settable && setting.state !== 'locked'
  useUnsaved(editable && !!draft)
  const saved = setting.value as ContextTheme
  const theme = editable && draft ? draft : saved
  const issues = warnings(theme)
  const inheritedImages = setting.state === 'inherited' && modes.some((m) => images.some((k) => saved[m]?.[k]))
  const lockedBy = useLevelNames()(setting.source === 'default' ? 'instance' : setting.source)
  const above = useAbove()
  const words = useRef<HTMLParagraphElement>(null)

  function edit(next: ContextTheme | null) {
    setDraft(next)
    setError('')
    setConfirmed(false)
  }

  /** Starts again from `next`, with new controls: one may hold a half-typed color. */
  function reset(next: ContextTheme | null) {
    setResets((n) => n + 1)
    begin(next)
  }

  function begin(next: ContextTheme | null) {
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
    setBusy(action)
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
      // The controls stay: one of them may have the focus.
      if (action !== 'lock') begin(null)
      announce(action === 'lock' ? 'Theme lock updated' : 'Theme saved')
    } catch (err) {
      setError(uploading ? themeImageError(err) : settingsErrorCopy(err))
    } finally {
      setBusy(undefined)
    }
  }

  const actions = editable && (
    <>
      {issues.map(({ mode: m, accent, ratio, box, fix }) => (
        <div key={m} className={styles.contrastWarning} role="alert">
          {labels[m]} accent <code>{accent}</code> is <strong>{(Math.floor(ratio * 100) / 100).toFixed(2)}:1</strong> on <code>{box}</code>. Text needs 4.5:1 (AA).
          <Button size="small" className={styles.fix} unavailable={saving} onClick={() => update(m, { accent: fix })}>Use {fix} for {labels[m]} accent</Button>
        </div>
      ))}
      {issues.length > 0 && draft && (
        <CheckBox checked={confirmed} busy={!!busy} onChange={setConfirmed}>Keep these colors anyway</CheckBox>
      )}
      {error && <p role="alert" className={field.fieldError}>{error}</p>}
      <div className={styles.actions}>
        <Dialog.Root>
          <Dialog.Trigger asChild>
            <Button unavailable={saving ?? (draft ? undefined : 'There are no changes.')}>Discard</Button>
          </Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className={dialog.scrim} />
            <Dialog.Content className={dialog.dialogBox}>
              <Dialog.Title className={dialog.dialogTitle}>Discard theme changes?</Dialog.Title>
              <Dialog.Description className={dialog.dialogText}>Restore the saved colors, layout and images.</Dialog.Description>
              <div className={dialog.dialogActions}>
                <Dialog.Close asChild>
                  <Button>Cancel</Button>
                </Dialog.Close>
                <Dialog.Close asChild>
                  <Button kind="main" onClick={() => reset(null)}>Discard changes</Button>
                </Dialog.Close>
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
        <Button kind="main" busy={busy === 'apply'} busyLabel="Saving…" unavailable={saving ?? (!draft ? 'There are no changes.' : issues.length > 0 && !confirmed ? 'Change the accent or keep the colors anyway first.' : undefined)} onClick={() => void save('apply')}>Apply to {levelName[level].toLowerCase()}</Button>
      </div>
    </>
  )

  return (
    <section className={styles.themeEditor} aria-label="Theme editor" aria-busy={!!busy}>
      <div className={styles.sourceRow}>
        <div className={settingRow.settingRow} data-wide="" data-testid="setting-row" data-key="theme" data-state={setting.state}>
          <p className={`${settingRow.settingWords} ${settingRow.settingHelp}`} ref={words} tabIndex={-1}>
            {[
              'Every preset pairs Nucleus Light with a dark theme. Choosing one resets both appearances.',
              above(setting, (v) => names[(v as ContextTheme).preset ?? 'nucleus']),
              setting.locked && 'Locked for the levels below.',
            ].filter(Boolean).join(' ')}
          </p>
          <SettingSource s={setting} name="the theme" busy={!!busy} keepFocus={words}
            onReset={editable ? () => void save('clear') : undefined}
            onLock={editable && level !== 'project' ? () => void save('lock') : undefined} />
        </div>
      </div>
      {inheritedImages && editable && <p className={hint.helpText}>Inherited images stay at their original level. Choose new images for this override.</p>}
      <fieldset>
        <legend>Preset</legend>
        <div className={styles.presets}>
          {(Object.keys(names) as Preset[]).map((preset) => (
            <Button key={preset} busy={!!busy} unavailable={editable ? undefined : setting.state === 'locked' ? `The theme is locked by ${lockedBy}.` : 'Only an admin of this level changes the theme.'} aria-pressed={(theme.preset ?? 'nucleus') === preset} onClick={() => reset({ preset })}>
              <span data-theme="dark" style={presets[preset] as CSSProperties} aria-hidden="true" />
              {names[preset]}
            </Button>
          ))}
        </div>
        <div className={styles.appearances}>
          {modes.map((m) => (
            <Appearance
              key={m + resets}
              theme={theme}
              mode={m}
              disabled={!editable}
              busy={!!busy}
              files={editable ? files : {}}
              update={(patch) => update(m, patch)}
              choose={(key, file) => choose(m, key, file)}
            />
          ))}
        </div>
      </fieldset>
      <Popover.Root modal open={preview} onOpenChange={setPreview}>
        <Popover.Trigger asChild>
          <Button>Preview</Button>
        </Popover.Trigger>
        <Popover.Portal>
          <Popover.Content className={styles.themePreview} aria-label="Theme preview" collisionPadding={12} sideOffset={8}>
            <div className={styles.previewHead}>
              <Segmented label="Preview in" value={mode} segments={PREVIEWS} onChange={setMode} />
              <Popover.Close asChild>
                <Button>Close</Button>
              </Popover.Close>
            </div>
            <Sample theme={theme} files={editable ? files : {}} mode={mode} />
            <p className={hint.helpText}>Preview only</p>
            {actions}
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
      {!preview && actions}
    </section>
  )
}
