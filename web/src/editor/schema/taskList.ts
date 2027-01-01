import { TaskList as BaseTaskList } from '@tiptap/extension-list'
import type { Node as PMNode } from '@tiptap/pm/model'
import { Plugin, PluginKey, type EditorState, type Transaction } from '@tiptap/pm/state'
import { CHOICES, type Choice } from './model'

/** What a screen reader hears before the items of a choice list. */
const CHOICE_LABEL: Record<Choice, string> = { one: 'Choose one', any: 'Choose any' }

/** What a task list asks for: to choose one or any of its items, or null for things to do. */
export function choiceOf(list: PMNode | null | undefined): Choice | null {
  const choice: unknown = list?.attrs.choice
  return CHOICES.find((c) => c === choice) ?? null
}

/** How many of a choice list's own items are chosen, in words. */
export function countWords(list: PMNode): string {
  const n = ticked(list, 0).length
  return choiceOf(list) === 'one' ? `${n || 'None'} chosen, pick one` : `${n} of ${list.childCount} chosen`
}

/** The positions and nodes of a list's ticked items; `at` is before the list. */
function ticked(list: PMNode, at: number) {
  const items: { pos: number; node: PMNode }[] = []
  list.forEach((node, offset) => {
    if (node.attrs.checked) items.push({ pos: at + 1 + offset, node })
  })
  return items
}

/**
 * Ticks or unticks the task item at `pos`, in one transaction. In a choose-one
 * list the item takes the place of the one ticked before. Null when there is
 * no task item there.
 */
export function tickItem(state: EditorState, pos: number, checked: boolean): Transaction | null {
  const item = state.doc.nodeAt(pos)
  if (item?.type.name !== 'taskItem') return null
  const tr = state.tr
  const $pos = state.doc.resolve(pos)
  if (checked && choiceOf($pos.parent) === 'one') {
    for (const other of ticked($pos.parent, $pos.before())) if (other.pos !== pos) tr.setNodeAttribute(other.pos, 'checked', false)
  }
  return tr.setNodeAttribute(pos, 'checked', checked)
}

/**
 * Unticks what an edit left ticked beside the choice of a choose-one list,
 * such as a pasted item or two joined lists: the server refuses two. The item
 * ticked by the edit stays, else the one that was ticked before it.
 */
function keepOneChoice(old: EditorState, state: EditorState): Transaction | null {
  const tr = state.tr
  let before: Map<unknown, boolean> | undefined
  const wasTicked = (item: PMNode) => {
    if (!before) {
      const seen = (before = new Map<unknown, boolean>())
      old.doc.descendants((n) => {
        if (n.type.name === 'taskItem' && n.attrs.id) seen.set(n.attrs.id, !!n.attrs.checked)
        return !n.isTextblock
      })
    }
    return before.get(item.attrs.id)
  }
  state.doc.descendants((node, pos) => {
    if (choiceOf(node) === 'one') {
      const items = ticked(node, pos)
      if (items.length > 1) {
        const keep = items.find((i) => wasTicked(i.node) === false) ?? items.find((i) => wasTicked(i.node)) ?? items[0]
        for (const i of items) if (i !== keep) tr.setNodeAttribute(i.pos, 'checked', false)
      }
    }
    return !node.isTextblock
  })
  return tr.docChanged ? tr : null
}

/**
 * taskList{choice?}: a list of things to do, or one that asks to choose
 * (`one` or `any`). The kind covers the list's own items; a list nested in
 * one of them has its own.
 */
export const TaskList = BaseTaskList.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      choice: {
        default: null,
        parseHTML: (el) => CHOICES.find((c) => c === el.getAttribute('data-choice')) ?? null,
        renderHTML: ({ choice }) => {
          const kind = CHOICES.find((c) => c === choice)
          return kind ? { 'data-choice': kind, 'aria-label': CHOICE_LABEL[kind], ...(kind === 'one' ? { role: 'radiogroup' } : {}) } : {}
        },
      },
    }
  },

  addProseMirrorPlugins() {
    return [
      ...(this.parent?.() ?? []),
      new Plugin({
        key: new PluginKey('oneChoice'),
        appendTransaction: (trs, old, state) => (trs.some((t) => t.docChanged) ? keepOneChoice(old, state) : null),
      }),
    ]
  },
})
