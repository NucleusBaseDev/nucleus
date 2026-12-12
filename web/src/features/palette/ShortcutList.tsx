import { Dialog } from 'radix-ui'
import { CATALOG, GROUPS, keyCaps, type CommandDef } from '../../ui/commands/catalog'
import { CloseIcon } from '../../ui/icons'
import { setSurface, useSurface } from './state'

const ROWS = Object.entries(CATALOG as Record<string, CommandDef>).filter(([, d]) => d.keys?.length || d.chord)

/**
 * The shortcut list (FR-55; DESIGN Shortcut list): every shortcut, grouped
 * by screen, from the command registry's catalog. Opened from the palette.
 */
export function ShortcutList() {
  const open = useSurface() === 'shortcuts'
  return (
    <Dialog.Root open={open} onOpenChange={(o) => setSurface(o ? 'shortcuts' : null)}>
      <Dialog.Portal>
        <Dialog.Overlay className="sheet-scrim" />
        <Dialog.Content className="dialog shortcut-list" aria-describedby={undefined} data-testid="shortcut-list">
          <div className="dialog-head">
            <Dialog.Title className="dialog-title">Keyboard shortcuts</Dialog.Title>
            <Dialog.Close className="icon-btn" aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          {GROUPS.map((g) => {
            const rows = ROWS.filter(([, d]) => d.group === g)
            return (
              <section key={g} className="shortcut-group" aria-labelledby={`shortcuts-${g}`}>
                <h3 className="shortcut-group-title" id={`shortcuts-${g}`}>
                  {g}
                </h3>
                <dl className="shortcut-rows">
                  {rows.map(([id, d]) => (
                    <div key={id} className="shortcut-row" data-testid={`shortcut-${id}`}>
                      <dt>{d.title}</dt>
                      <dd>{[...(d.keys ?? []), ...(d.chord ? [d.chord] : [])].map((k, i) => <Keys key={k} k={k} or={i > 0} />)}</dd>
                    </div>
                  ))}
                </dl>
              </section>
            )
          })}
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
