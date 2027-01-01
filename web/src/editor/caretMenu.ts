import type { EditorProps, EditorView } from '@tiptap/pm/view'
import type { EditorState } from '@tiptap/pm/state'

/** A list at the caret that keys drive while focus stays in the text. */
export interface CaretMenu {
  /** Whether it follows what is typed, shown or not. */
  active: (state: EditorState) => boolean
  /** How many options it shows: undefined while they load; with none it is hidden and leaves every key alone. */
  count: (state: EditorState) => number | undefined
  move: (step: 1 | -1) => void
  pick: () => void
  close: () => void
}

/** The keys of a list at the caret: ↑/↓ choose, Enter and Tab pick, Escape closes; leaving the editor closes it too. */
export function caretMenuProps(menu: CaretMenu): EditorProps {
  const pickOnEnter = (state: EditorState, event: Event) => {
    if (!menu.active(state) || (event as KeyboardEvent).shiftKey || !menu.count(state)) return false
    event.preventDefault()
    menu.pick()
    return true
  }
  return {
    handleKeyDown(view, event) {
      if (!menu.active(view.state)) return false
      const count = menu.count(view.state)
      if (count === 0) return false
      if (event.key === 'Escape') menu.close()
      else if (!count) return false
      else if (event.key === 'ArrowDown') menu.move(1)
      else if (event.key === 'ArrowUp') menu.move(-1)
      else if (event.key === 'Enter' || event.key === 'Tab') menu.pick()
      else return false
      return true
    },
    handleDOMEvents: {
      // Enter picks the highlighted item before ProseMirror sees it:
      // Chrome on Android drops Enter keydowns (it waits for a DOM
      // change), and soft keyboards may send only keyCode 229 or a
      // beforeinput insertParagraph.
      keydown: (view, event) => isEnter(event) && pickOnEnter(view.state, event),
      beforeinput: (view, event) => {
        const type = (event as InputEvent).inputType
        return (type === 'insertParagraph' || type === 'insertLineBreak') && pickOnEnter(view.state, event)
      },
      blur: (view) => {
        // A click on an option keeps focus; see the menus.
        if (menu.active(view.state)) setTimeout(() => closeWhenLeft(view, menu))
        return false
      },
    },
  }
}

/** Enter, unless it confirms the characters an input method composes (Safari ends the composition first, but still sends 229). */
function isEnter(event: KeyboardEvent) {
  return !event.isComposing && event.keyCode !== 229 && (event.key === 'Enter' || event.keyCode === 13)
}

function closeWhenLeft(view: EditorView, menu: CaretMenu) {
  if (!view.isDestroyed && !view.hasFocus()) menu.close()
}
