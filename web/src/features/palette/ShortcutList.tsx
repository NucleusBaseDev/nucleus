import { Link } from '@tanstack/react-router'
import { useRef } from 'react'
import { Dialog } from 'radix-ui'
import { useSingleKeysOn } from '../../data/preferences'
import { settingsFrom } from '../../data/settings'
import { IconButton } from '../../ui/Button'
import { CATALOG, GROUPS, keyCaps, type CommandDef } from '../../ui/commands/catalog'
import { isCharacterKey } from '../../ui/commands/registry'
import { CloseIcon } from '../../ui/icons'
import { useKbContext } from '../../data/kbContext'
import { setSurface, useSurface } from './state'
import { Kbd } from '../../ui/Kbd'
import keyCap from './keyCap.module.css'
import dialog from '../../ui/dialog.module.css'
import styles from './ShortcutList.module.css'

const ROWS = Object.entries(CATALOG as Record<string, CommandDef>).filter(([, d]) => d.keys?.length || d.chord)

/**
 * The shortcut list (FR-55; DESIGN Shortcut list): every shortcut, grouped
 * by screen, from the command registry's catalog. Opened with `?` or from
 * the palette. With the Single-key shortcuts switch off, the character keys
 * are marked off; arrows and ⌘ shortcuts stay.
 */
export function ShortcutList() {
  const open = useSurface() === 'shortcuts'
  const { orgId, ws } = useKbContext()
  const on = useSingleKeysOn()
  const invoker = useRef<HTMLElement | null>(null)
  return (
    <Dialog.Root open={open} onOpenChange={(o) => setSurface(o ? 'shortcuts' : null)}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={`${dialog.dialogBox} ${styles.shortcutList}`}
          aria-describedby="shortcut-note"
          data-testid="shortcut-list"
          onOpenAutoFocus={() => {
            invoker.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
          }}
          onCloseAutoFocus={(event) => {
            // The shortcut list has no Radix trigger. The palette refocuses its own invoker before running Show shortcuts.
            event.preventDefault()
            invoker.current?.focus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>Keyboard shortcuts</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <p className={styles.switchNote} id="shortcut-note" data-testid="shortcut-note">
            {on ? 'Single-key shortcuts never fire while you type. ' : 'Single-key shortcuts are off: use the palette (⌘K) for those actions. '}
            <Link to="/settings/accessibility" search={settingsFrom(orgId, ws.id)} onClick={() => setSurface(null)}>
              {on ? 'Turn them off' : 'Turn them on'}
            </Link>
          </p>
          {GROUPS.map((g) => (
            <section key={g} className={styles.shortcutGroup} aria-labelledby={`shortcuts-${g}`}>
              <h3 className={styles.groupTitle} id={`shortcuts-${g}`}>
                {g}
              </h3>
              <dl className={styles.shortcutRows}>
                {ROWS.filter(([, d]) => d.group === g).map(([id, d]) => {
                  const keys = [...(d.keys ?? []), ...(d.chord ? [d.chord] : [])]
                  const live = on ? keys : keys.filter((k) => !isCharacterKey(k))
                  return (
                    <div key={id} className={styles.shortcutRow} data-testid={`shortcut-${id}`} data-off={live.length ? undefined : 'true'}>
                      <dt>{d.title}</dt>
                      <dd>
                        {live.length ? (
                          live.map((k, i) => <Keys key={k} k={k} or={i > 0} />)
                        ) : (
                          <>
                            <span className={styles.shortcutOff}>Off</span>
                            {keys.map((k) => (
                              <Keys key={k} k={k} or={false} />
                            ))}
                          </>
                        )}
                      </dd>
                    </div>
                  )
                })}
              </dl>
            </section>
          ))}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

function Keys({ k, or }: { k: string; or: boolean }) {
  return (
    <>
      {or && <span className={styles.betweenKeys}>or</span>}
      {keyCaps(k).map((cap) => (
        <Kbd key={cap} className={keyCap.keyCap}>{cap}</Kbd>
      ))}
    </>
  )
}
