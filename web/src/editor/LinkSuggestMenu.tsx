import type { Editor } from '@tiptap/core'
import { useEditorState } from '@tiptap/react'
import { useEffect, useId, useLayoutEffect, type RefObject } from 'react'
import type { EditorLinks, LinkSuggestion, SuggestionKind } from './links'
import { IssueRow, PageRow } from './LinkRows'
import { highlighted, pickSuggestion, setSuggestIndex, setSuggestionFinder, suggestKey } from './linkSuggest'
import { useCaretPlace } from './useCaretPlace'
import list from './linkList.module.css'
import spoken from './spokenText.module.css'
import styles from './LinkSuggestMenu.module.css'

type Props = { editor: Editor; host: RefObject<HTMLDivElement | null>; links: EditorLinks }

const GROUP: Record<SuggestionKind, string> = { page: 'Pages', issue: 'Issues' }

const NONE: LinkSuggestion[] = []

const idOf = (it: LinkSuggestion) => (it.kind === 'page' ? it.page.id : it.issue.id)

function spokenItem(it: LinkSuggestion) {
  if (it.kind === 'issue') return `${it.issue.key} ${it.issue.title}, ${it.issue.statusName}`
  return it.page.path ? `${it.page.name}, in ${it.page.path}` : it.page.name
}

function announcement(kind: SuggestionKind, items: LinkSuggestion[] | undefined, at: number) {
  if (!items) return `Loading ${GROUP[kind].toLowerCase()}…`
  if (!items.length) return ''
  const total = `${items.length} ${items.length === 1 ? kind : GROUP[kind].toLowerCase()}`
  return `${total}. ${spokenItem(items[at])}, ${at + 1} of ${items.length}. Enter inserts, Escape closes.`
}

/** The pages suggested after [[ and the issues after @. The titles are read once the text has focus, so an editor nobody types in costs no request. */
export function LinkSuggestMenu(props: Props) {
  const focused = useEditorState({ editor: props.editor, selector: ({ editor: e }) => e.isFocused })
  return focused ? <SuggestList {...props} /> : null
}

/**
 * Works like the `/` menu: a labelled listbox the keys drive while focus
 * stays in the text, which stays a plain textbox; a live region announces the
 * list and the highlighted item.
 */
function SuggestList({ editor, host, links }: Props) {
  const find = links.useSuggestions()
  useLayoutEffect(() => {
    setSuggestionFinder(editor, find)
    return () => setSuggestionFinder(editor, undefined)
  }, [editor, find])
  const s = useEditorState({ editor, selector: ({ editor: e }) => suggestKey.getState(e.state) ?? null })
  const items = s?.active ? find(s.kind, s.query) : NONE
  const at = s && items ? highlighted(s, items.length) : -1
  const open = !!s?.active && items?.length !== 0
  const groupId = useId()
  const { ref: menu, style, above } = useCaretPlace({ editor, host, open, from: s?.from ?? 0, content: items })

  useEffect(() => {
    if (open) menu.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [menu, open, at, items])

  return (
    <>
      {/* Mounted before the list opens, so its first announcement is read. */}
      <div className={spoken.spoken} role="status">
        {s?.active ? announcement(s.kind, items, at) : ''}
      </div>
      {open && (
        <div
          ref={menu}
          className={styles.menu}
          data-testid="link-suggestions"
          data-above={above}
          style={style ?? { visibility: 'hidden' }}
          // Keep the caret in the text while pointing at the list.
          onMouseDown={(e) => e.preventDefault()}
        >
          <div id={groupId} className={list.group}>
            {GROUP[s.kind]}
          </div>
          {items ? (
            <div role="listbox" aria-labelledby={groupId} className={list.list}>
              {items.map((it, i) => (
                <div
                  key={idOf(it)}
                  role="option"
                  aria-selected={i === at}
                  className={list.item}
                  data-done={(it.kind === 'issue' && it.issue.category === 'done') || undefined}
                  onPointerEnter={(e) => e.pointerType === 'mouse' && i !== at && setSuggestIndex(editor, i)}
                  onClick={() => pickSuggestion(editor, it)}
                >
                  {it.kind === 'page' ? <PageRow page={it.page} /> : <IssueRow issue={it.issue} note={it.issue.statusName} />}
                </div>
              ))}
            </div>
          ) : (
            <div className={list.empty}>Loading…</div>
          )}
          <div className={list.foot} aria-hidden="true">
            ↑↓ choose · ↵ insert · esc close
          </div>
        </div>
      )}
    </>
  )
}
