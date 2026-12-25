import type { Editor } from '@tiptap/core'
import { useEditorState } from '@tiptap/react'
import { useEffect, useId, useLayoutEffect, useRef, useState, type RefObject } from 'react'
import { filterSlashItems, linksOn, runSlashItem, setSlashIndex, slashFilesOn, slashKey, type SlashItem } from './slash'
import { useRelayout } from './useRelayout'
import styles from './SlashMenu.module.css'
import spoken from './spokenText.module.css'

/**
 * The `/` insert menu: a labelled listbox the keys drive while focus stays
 * in the text. The text area stays a plain textbox (no combobox attributes);
 * the open menu and the highlighted block are announced in a live region.
 */
export function SlashMenu({ editor, host }: { editor: Editor; host: RefObject<HTMLDivElement | null> }) {
  const s = useEditorState({ editor, selector: ({ editor: e }) => slashKey.getState(e.state) ?? null })
  const listId = useId()
  const menu = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState<{ left: number; top: number; above: boolean } | null>(null)
  const relayout = useRelayout(host, !!s?.active)
  const items = s?.active ? filterSlashItems(s.query, editor.state, linksOn(editor), slashFilesOn(editor)) : []
  const optionId = (i: number) => `${listId}-opt-${i}`
  const current = items[s?.index ?? 0]

  useLayoutEffect(() => {
    if (!s?.active || !host.current || !menu.current) {
      setPos(null)
      return
    }
    const box = host.current.getBoundingClientRect()
    const c = editor.view.coordsAtPos(s.from)
    const w = menu.current.offsetWidth
    const h = menu.current.offsetHeight
    // Below the caret, unless that leaves the viewport and there is more room above.
    const above = c.bottom + 8 + h > window.innerHeight && c.top - 8 - h >= 0
    const top = above ? c.top - box.top - 8 - h : c.bottom - box.top + 8
    setPos({ left: Math.max(0, Math.min(c.left - box.left, box.width - w)), top, above })
  }, [s?.active, s?.from, s?.query, editor, host, relayout])

  useEffect(() => {
    if (s?.active) menu.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [s?.active, s?.index])

  // Always mounted, so the announcement is read when the menu opens.
  const live = (
    <div className={spoken.spoken} role="status">
      {s?.active && current ? `${items.length} blocks. ${current.label}, ${(s.index % items.length) + 1} of ${items.length}. Enter inserts, Escape closes.` : ''}
    </div>
  )
  if (!s?.active) return live

  const choose = (it: SlashItem) => runSlashItem(editor, it)

  return (
    <>
      {live}
      <div
        ref={menu}
        className={styles.slashMenu}
        data-testid="slash-menu"
        data-above={pos?.above || undefined}
        style={pos ? { left: pos.left, top: pos.top } : { visibility: 'hidden' }}
        // Keep the caret in the text while pointing at the menu.
        onMouseDown={(e) => e.preventDefault()}
      >
        <div id={listId} role="listbox" aria-label="Insert block" className={styles.slashList}>
          {items.map((it, i) => {
            const header = i === 0 || items[i - 1].group !== it.group ? it.group : null
            return (
              <div key={it.id} role="presentation">
                {header && (
                  <div className={styles.slashGroup} role="presentation">
                    {header}
                  </div>
                )}
                <div
                  id={optionId(i)}
                  role="option"
                  aria-selected={i === s.index}
                  className={styles.slashItem}
                  onPointerEnter={(e) => e.pointerType === 'mouse' && i !== s.index && setSlashIndex(editor, i)}
                  onClick={() => choose(it)}
                >
                  <span className={styles.slashTile} aria-hidden="true">
                    {it.glyph}
                  </span>
                  <span>{it.label}</span>
                  {it.hint && (
                    <span className={styles.slashHint} aria-hidden="true">
                      {it.hint}
                    </span>
                  )}
                </div>
              </div>
            )
          })}
        </div>
        <div className={styles.slashFoot} aria-hidden="true">
          ↑↓ choose · ↵ insert · esc close
        </div>
      </div>
    </>
  )
}
