import { useNavigate } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from 'react'
import { usePaletteTitles } from '../../data/linksHooks'
import { useSingleKeysOn } from '../../data/preferences'
import { useSearch } from '../../data/search'
import { Button } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { IS_MAC, keyCaps } from '../../ui/commands/catalog'
import { isCharacterKey, useBoundCommands, type BoundCommand } from '../../ui/commands/registry'
import { requestHeadingFocus } from '../../ui/focus'
import { IssueIcon, PageIcon, SearchIcon, SparkIcon } from '../../ui/icons'
import { commandKey, matchCommands, matchTitles, TITLE_LIMIT, type ItemRow } from './match'
import { SettingsCommands } from './SettingsCommands'
import { setSurface, usePaletteOpen } from './state'
import keyCap from './keyCap.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './Palette.module.css'
import { Kbd } from '../../ui/Kbd'

/** How long typing must pause before full-text search is asked (as the Search screen). */
const SETTLE_MS = 120
/** How many full-text results follow the title matches. */
const TEXT_LIMIT = 8

type Row =
  | { type: 'item'; item: ItemRow }
  | { type: 'search'; q: string }
  | { type: 'command'; command: BoundCommand }

/**
 * The command palette (FR-54; EXPERIENCE Palette & search): a modal
 * combobox opened by ⌘K / Ctrl-K or from the shortcut list. Typing matches
 * titles and keys from the title index at once, then full-text results
 * follow; commands come after. A leading `>` lists commands only. ↑ ↓ move
 * the active row, Enter opens or runs it, Esc closes and focus returns.
 */
export function Palette({ orgId = '', workspaceId }: { orgId?: string; workspaceId?: string }) {
  const open = usePaletteOpen()
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.isComposing || e.altKey || e.shiftKey || e.key.toLowerCase() !== 'k' || !(IS_MAC ? e.metaKey : e.ctrlKey)) return
      if (!open && document.querySelector('[role="dialog"][aria-modal="true"]:not([data-testid="palette"]), [role="alertdialog"]')) return
      e.preventDefault()
      e.stopPropagation()
      setSurface(open ? null : 'palette')
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [open])

  return (
    <>
      <SettingsCommands orgId={orgId} workspaceId={workspaceId} />
      <Dialog.Root open={open} onOpenChange={(o) => setSurface(o ? 'palette' : null)}>
        <Dialog.Portal>
          <Dialog.Overlay className={dialog.scrim} />
          {open && <PaletteBody orgId={orgId} workspaceId={workspaceId} />}
        </Dialog.Portal>
      </Dialog.Root>
    </>
  )
}

function PaletteBody({ orgId, workspaceId }: { orgId: string; workspaceId?: string }) {
  const navigate = useNavigate()
  const [text, setText] = useState('')
  const [settled, setSettled] = useState('')
  const [active, setActive] = useState(0)
  const listId = useId()
  const list = useRef<HTMLDivElement>(null)
  // What runs once the palette has closed and focus is back where it was.
  const after = useRef<(() => void) | null>(null)
  const invoker = useRef<HTMLElement | null>(document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null)

  const hasCommandPrefix = text.trimStart().startsWith('>')
  const commandsOnly = !orgId || hasCommandPrefix
  const query = hasCommandPrefix ? text.trimStart().slice(1).trim() : text.trim()
  const label = orgId ? 'Search or run a command' : 'Run a command'
  const titles = usePaletteTitles(orgId, true)
  useEffect(() => {
    const t = setTimeout(() => setSettled(query), SETTLE_MS)
    return () => clearTimeout(t)
  }, [query])
  const fullText = useSearch(orgId, commandsOnly ? '' : settled, {})
  const bound = useBoundCommands()
  const singleKeys = useSingleKeysOn()

  const items = useMemo(() => {
    if (commandsOnly || !query) return []
    const fromTitles = matchTitles(titles, query, TITLE_LIMIT)
    const shown = new Set(fromTitles.map((r) => r.id))
    const fromText: ItemRow[] =
      settled === query && fullText.data
        ? fullText.data
            .filter((r) => !shown.has(r.id))
            .slice(0, TEXT_LIMIT)
            .map((r) => ({ kind: r.kind, id: r.id, title: r.title, key: r.key, where: r.kind === 'issue' ? (r.projectName ?? '') : [r.workspaceName, r.folderName].filter(Boolean).join(' / ') }))
        : []
    return [...fromTitles, ...fromText]
  }, [commandsOnly, query, titles, settled, fullText.data])
  const commands = useMemo(() => matchCommands(bound, query), [bound, query])
  const rows: Row[] = useMemo(
    () => [
      ...items.map((item): Row => ({ type: 'item', item })),
      ...(!commandsOnly && query ? [{ type: 'search', q: query } as Row] : []),
      ...commands.map((command): Row => ({ type: 'command', command })),
    ],
    [items, commandsOnly, query, commands],
  )
  const at = Math.min(active, Math.max(rows.length - 1, 0))
  useEffect(() => {
    list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView?.({ block: 'nearest' })
  }, [at, rows.length])

  // The count is announced as typing pauses (EXPERIENCE Live regions).
  const textDone = commandsOnly || !query || (settled === query && !fullText.isFetching)
  const count = items.length + commands.length
  useEffect(() => {
    if (!query || !textDone) return
    const t = setTimeout(() => announce(count === 0 ? 'No matches.' : count === 1 ? '1 result' : `${count} results`), 300)
    return () => clearTimeout(t)
  }, [query, textDone, count])

  const choose = (row: Row | undefined) => {
    if (!row) return
    if (row.type === 'command') {
      const run = row.command.run
      after.current = () => {
        invoker.current?.focus()
        run()
      }
    } else {
      after.current = () => {
        requestHeadingFocus()
        if (row.type === 'search') void navigate({
          to: '/o/$orgId/search', params: { orgId }, search: { q: row.q }, state: { searchWorkspaceId: workspaceId },
        })
        else if (row.item.kind === 'issue' && row.item.key) void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: row.item.key } })
        else void navigate({ to: '/o/$orgId/page/$pageId', params: { orgId, pageId: row.item.id } })
      }
    }
    setSurface(null)
  }

  const onKeyDown = (e: ReactKeyboardEvent<HTMLInputElement>) => {
    if (e.nativeEvent.isComposing) return
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (rows.length) setActive((at + (e.key === 'ArrowDown' ? 1 : -1) + rows.length) % rows.length)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      choose(rows[at])
    }
  }

  const optionId = (i: number) => `${listId}-${i}`
  const firstCommand = items.length + (!commandsOnly && query ? 1 : 0)
  const noItems = !commandsOnly && !!query && textDone && items.length === 0
  return (
    <Dialog.Content
      className={styles.paletteBox}
      data-palette=""
      aria-describedby={undefined}
      data-testid="palette"
      // There is no trigger to return to: focus goes back where the palette was opened, then a chosen row runs.
      onCloseAutoFocus={(e) => {
        e.preventDefault()
        const run = after.current
        after.current = null
        if (run) run()
        else invoker.current?.focus()
      }}
    >
      <Dialog.Title className={srOnly.srOnly}>Command palette</Dialog.Title>
      <div className={styles.paletteField}>
        <SearchIcon size={16} />
        <input
          className={`${field.fieldInput} ${styles.paletteInput}`}
          role="combobox"
          aria-label={label}
          aria-expanded="true"
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={rows.length ? optionId(at) : undefined}
          placeholder={label}
          value={text}
          maxLength={200}
          autoComplete="off"
          spellCheck={false}
          onChange={(e) => {
            setText(e.target.value)
            setActive(0)
          }}
          onKeyDown={onKeyDown}
          data-testid="palette-input"
        />
        {/* Touch has no Esc: the full-screen sheet closes here. */}
        <Dialog.Close asChild>
          <Button className={styles.cancelButton}>Cancel</Button>
        </Dialog.Close>
      </div>
      <div className={styles.paletteList} id={listId} role="listbox" aria-label="Results and commands" ref={list}>
        {noItems && (
          <p className={styles.noMatches} data-testid="palette-empty">
            No matches.
          </p>
        )}
        {rows.map((row, i) => (
          <PaletteRow key={rowKey(row)} row={row} singleKeys={singleKeys} id={optionId(i)} selected={i === at} header={i === firstCommand && commands.length > 0} onHover={() => setActive(i)} onChoose={() => choose(row)} />
        ))}
      </div>
      <p className={styles.paletteFoot} aria-hidden="true">
        ↑↓ choose · ↵ open · esc close · &gt; commands
      </p>
    </Dialog.Content>
  )
}

const rowKey = (row: Row) => (row.type === 'item' ? `i:${row.item.id}` : row.type === 'search' ? 'search' : `c:${row.command.id}`)

function PaletteRow({ row, singleKeys, id, selected, header, onHover, onChoose }: { row: Row; singleKeys: boolean; id: string; selected: boolean; header: boolean; onHover: () => void; onChoose: () => void }) {
  const key = row.type === 'command' ? commandKey(row.command) : undefined
  return (
    <>
      {header && (
        <div className={styles.commandsTitle} aria-hidden="true">
          Commands
        </div>
      )}
      <div
        id={id}
        role="option"
        aria-selected={selected}
        className={styles.paletteRow}
        onMouseMove={selected ? undefined : onHover}
        onMouseDown={(e) => e.preventDefault()}
        onClick={onChoose}
        data-testid={row.type === 'item' ? `palette-item-${row.item.kind}` : row.type === 'search' ? 'palette-search' : 'palette-command'}
      >
        <span className={styles.rowIcon} aria-hidden="true">
          {row.type === 'item' ? row.item.kind === 'issue' ? <IssueIcon size={16} /> : <PageIcon size={16} /> : row.type === 'search' ? <SearchIcon size={16} /> : <SparkIcon size={16} />}
        </span>
        {row.type === 'item' ? (
          <>
            {row.item.key && <span className={styles.rowKey}>{row.item.key}</span>}
            <span className={styles.rowTitle}>{row.item.title}</span>
            {row.item.where && <span className={styles.rowPlace}>{row.item.where}</span>}
          </>
        ) : row.type === 'search' ? (
          <span className={styles.rowTitle}>
            Search for “<span className={styles.searchedText}>{row.q}</span>”
          </span>
        ) : (
          <>
            <span className={styles.rowTitle}>{row.command.title}</span>
            {key && (singleKeys || !isCharacterKey(key)) && (
              <span className={styles.commandKeys} aria-hidden="true">
                {keyCaps(key).map((k) => (
                  <Kbd key={k} className={keyCap.keyCap}>{k}</Kbd>
                ))}
              </span>
            )}
          </>
        )}
      </div>
    </>
  )
}
