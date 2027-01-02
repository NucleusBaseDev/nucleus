import { useEffect, useRef, useSyncExternalStore } from 'react'
import { panelShortcutsHeld, shortcutAllowed } from '../shortcuts'
import { CATALOG, type CommandDef, type CommandGroup, type CommandId } from './catalog'

/** Runs a command; false means not handled here, and a key is left to the page. */
export type Handler = (e?: KeyboardEvent) => unknown

/** A command the palette can run now: a catalog entry bound by a screen, or one made at run time (Switch to a workspace). */
export type BoundCommand = { id: string; title: string; group: CommandGroup; def: CommandDef; run: Handler }

type Entry = BoundCommand & { seq: number }

const entries = new Map<number, Entry>()
const listeners = new Set<() => void>()
let seq = 0
let snapshot: BoundCommand[] = []
let installed = false
// The user's Single-key shortcuts switch (FEN-80): off, character keys do nothing; arrows and ⌘ shortcuts stay.
let singleKeys = true

/** Follows the user's switch; the palette still runs every command. */
export function setSingleKeyShortcuts(on: boolean) {
  singleKeys = on
}

/** A character key (a letter, `[`, `?`): what the switch turns off (WCAG 2.1.4). */
export const isCharacterKey = (key: string) => [...key].length === 1

function changed() {
  // Newest first: the screen bound last (the one on top) wins a shared key.
  snapshot = [...entries.values()].sort((a, b) => b.seq - a.seq)
  for (const l of listeners) l()
}

function onKey(e: KeyboardEvent) {
  if (e.defaultPrevented) return
  const key = e.key.length === 1 ? e.key.toLowerCase() : e.key
  const candidates = snapshot.filter((c) => c.def.keys?.includes(key))
  // `?` is typed with Shift on most layouts; any other key with Shift is not a shortcut.
  if (!candidates.length || !shortcutAllowed(e) || (e.shiftKey && key !== '?')) return
  if (!singleKeys && isCharacterKey(key)) return
  for (const c of candidates) {
    // The panel keys rest in edit mode, and a held key toggles once.
    if (c.def.restsInEdit && (panelShortcutsHeld() || e.repeat)) {
      e.preventDefault()
      return
    }
    if (c.run(e) !== false) {
      e.preventDefault()
      return
    }
  }
}

function add(list: BoundCommand[]): () => void {
  if (!installed && typeof document !== 'undefined') {
    document.addEventListener('keydown', onKey)
    installed = true
  }
  const ids = list.map((c) => {
    const id = ++seq
    entries.set(id, { ...c, seq: id })
    return id
  })
  changed()
  return () => {
    for (const id of ids) entries.delete(id)
    changed()
  }
}

/** Every command bound now, newest first. */
export function boundCommands(): BoundCommand[] {
  return snapshot
}

/** The commands bound now, re-read as screens bind and unbind them. */
export function useBoundCommands(): BoundCommand[] {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    boundCommands,
    boundCommands,
  )
}

/**
 * Binds catalog commands to handlers while mounted: their single keys fire
 * (never while typing, with a modifier, or with a menu open), and the palette
 * offers them. A missing or false handler leaves the command unbound (the
 * user can't do it here). Handlers may change every render.
 */
export function useCommands(handlers: Partial<Record<CommandId, Handler | false | undefined>>) {
  const ref = useRef(handlers)
  useEffect(() => {
    ref.current = handlers
  })
  const ids = (Object.keys(handlers) as CommandId[]).filter((id) => handlers[id])
  const key = ids.join(',')
  useEffect(() => {
    if (!key) return
    return add(
      (key.split(',') as CommandId[]).map((id) => ({
        id,
        title: CATALOG[id].title,
        group: CATALOG[id].group,
        def: CATALOG[id],
        run: (e) => {
          const fn = ref.current[id]
          return fn ? fn(e) : false
        },
      })),
    )
  }, [key])
}

/** Palette-only commands made at run time, such as Switch to <workspace>; `id`s must be unique. */
export type DynamicCommand = { id: string; title: string; group: CommandGroup; whenTyped?: boolean; run: () => unknown }

export function useDynamicCommands(list: DynamicCommand[]) {
  const ref = useRef(list)
  useEffect(() => {
    ref.current = list
  })
  const key = list.map((c) => `${c.id}\u0000${c.title}\u0000${c.group}\u0000${c.whenTyped ? 'typed' : ''}`).join('\u0001')
  useEffect(() => {
    if (!key) return
    return add(
      key.split('\u0001').map((s) => {
        const [id, title, group, typed] = s.split('\u0000') as [string, string, CommandGroup, string]
        return { id, title, group, def: { title, group, palette: true, whenTyped: !!typed }, run: () => ref.current.find((c) => c.id === id)?.run() }
      }),
    )
  }, [key])
}
