import { useRef, type RefObject } from 'react'
import type { EffectiveSetting } from '../../data/settings'
import { Button } from '../../ui/Button'
import { useKeepFocus } from '../../ui/focus'
import { ChevronUpIcon, LockIcon } from '../../ui/icons'
import { MoreMenu } from '../../ui/MoreMenu'
import { Pill } from '../../ui/Pill'
import { useLevelNames } from './levelNames'
import settingRow from './settingRow.module.css'

/** Where a value comes from (EXPERIENCE Setting row): in words and an icon, so the colour only helps. */
export function SourceTag({ s, id }: { s: Pick<EffectiveSetting, 'state' | 'source'>; id?: string }) {
  const nameOf = useLevelNames()
  const from = s.source === 'default' ? undefined : nameOf(s.source)
  let tag = <Pill tone="neutral">Default</Pill>
  if (s.state === 'locked') tag = <Pill tone="neutral" icon={<LockIcon size={12} />}>Locked by {from}</Pill>
  else if (s.state === 'overridden') tag = <Pill tone="set">Set here</Pill>
  else if (from) tag = <Pill tone="neutral" icon={<ChevronUpIcon size={12} />}>From {from}</Pill>
  return <span className={settingRow.settingTag} id={id} title={from && s.state !== 'overridden' ? from : undefined} data-testid="setting-state">{tag}</span>
}

/** The end of a setting's row: the source tag, Reset when the level has a value of its own, and Lock for levels below in the ⋯ menu. */
export function SettingSource({ s, name, tagId, busy, keepFocus, onReset, onLock }: {
  s: EffectiveSetting
  /** The setting's name, for the buttons. */
  name: string
  tagId?: string
  busy: boolean
  /** Takes the focus when Reset goes away with it. */
  keepFocus: RefObject<HTMLElement | null>
  /** Given to who may change the setting here. */
  onReset?: () => void
  /** Given where there is a level below. */
  onLock?: () => void
}) {
  return (
    <div className={settingRow.settingSource}>
      <SourceTag s={s} id={tagId} />
      {s.state === 'overridden' && onReset && <ResetButton name={name} busy={busy} next={keepFocus} onReset={onReset} />}
      {onLock && (
        <span className={settingRow.settingMore}>
          <MoreMenu label={`More actions for ${name}`} testId="setting-more"
            actions={[{ label: 'Lock for levels below', checked: s.locked, run: onLock, testId: 'setting-lock' }]} />
        </span>
      )}
    </div>
  )
}

function ResetButton({ name, busy, next, onReset }: { name: string; busy: boolean; next: RefObject<HTMLElement | null>; onReset: () => void }) {
  const button = useRef<HTMLButtonElement>(null)
  useKeepFocus(button, next)
  return <Button ref={button} kind="quiet" size="small" busy={busy} aria-label={`Reset ${name}`} onClick={onReset} data-testid="setting-revert">Reset</Button>
}
