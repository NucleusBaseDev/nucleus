import { Link } from '@tanstack/react-router'
import { useRef } from 'react'
import { Dialog } from 'radix-ui'
import { useSingleKeysOn } from '../../data/preferences'
import { CATALOG, GROUPS, keyCaps, type CommandDef } from '../../ui/commands/catalog'
import { isCharacterKey } from '../../ui/commands/registry'
import { CloseIcon } from '../../ui/icons'
import { useKbContext } from '../../data/kbContext'
import { setSurface, useSurface } from './state'

const ROWS = Object.entries(CATALOG as Record<string, CommandDef>).filter(([, d]) => d.keys?.length || d.chord)

/**
 * The shortcut list (FR-55; DESIGN Shortcut list): every shortcut, grouped
 * by screen, from the command registry's catalog. Opened with `?` or from
 * the palette. With the Single-key shortcuts switch off, the character keys
 * are marked off; arrows and ⌘ shortcuts stay.
 */
export function ShortcutList() {
  const open = useSurface() === 'shortcuts'
  const { orgId } = useKbContext()
  const on = useSingleKeysOn()
  const invoker = useRef<HTMLElement | null>(null)
  return (
    <Dialog.Root open={open} onOpenChange={(o) => setSurface(o ? 'shortcuts' : null)}>
      <Dialog.Portal>
        <Dialog.Overlay className="sheet-scrim" />
        <Dialog.Content
          className="dialog shortcut-list"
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
          <div className="dialog-head">
            <Dialog.Title className="dialog-title">Keyboard shortcuts</Dialog.Title>
            <Dialog.Close className="icon-btn" aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <p className="shortcut-note" id="shortcut-note" data-testid="shortcut-note">
            {on ? 'Single-key shortcuts never fire while you type. ' : 'Single-key shortcuts are off: use the palette (⌘K) for those actions. '}
            <Link to="/settings/accessibility" search={{ org: orgId }} onClick={() => setSurface(null)}>
              {on ? 'Turn them off' : 'Turn them on'}
            </Link>
          </p>
          {GROUPS.map((g) => (
            <section key={g} className="shortcut-group" aria-labelledby={`shortcuts-${g}`}>
              <h3 className="shortcut-group-title" id={`shortcuts-${g}`}>
                {g}
              </h3>
              <dl className="shortcut-rows">
                {ROWS.filter(([, d]) => d.group === g).map(([id, d]) => {
                  const keys = [...(d.keys ?? []), ...(d.chord ? [d.chord] : [])]
                  const live = on ? keys : keys.filter((k) => !isCharacterKey(k))
                  return (
                    <div key={id} className="shortcut-row" data-testid={`shortcut-${id}`} data-off={live.length ? undefined : 'true'}>
                      <dt>{d.title}</dt>
                      <dd>
                        {live.length ? (
                          live.map((k, i) => <Keys key={k} k={k} or={i > 0} />)
                        ) : (
                          <>
                            <span className="shortcut-off">Off</span>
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
      {or && <span className="shortcut-or">or</span>}
      {keyCaps(k).map((cap) => (
        <kbd key={cap}>{cap}</kbd>
      ))}
    </>
  )
}
