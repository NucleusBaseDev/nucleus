import { INLINE_TYPES, type DocNode } from './model'

const LISTS = new Set(['bulletList', 'orderedList', 'taskList'])
const INLINE = new Set<string>(INLINE_TYPES)

/** What a node that holds no text stands for. */
function atomText({ type, attrs = {} }: DocNode): string {
  if (type === 'hardBreak') return ' '
  return [attrs.text, attrs.src, attrs.alt, attrs.fileId, attrs.url].filter(Boolean).join(' ')
}

/** The text of an option without the lists nested in it. */
function optionText(node: DocNode): string {
  if (node.type === 'text') return node.text ?? ''
  if (!node.content) return atomText(node)
  return node.content.filter((c) => !LISTS.has(c.type)).map((c) => (INLINE.has(c.type) ? '' : ' ') + optionText(c)).join('')
}

/**
 * The choice lists in a tree, as one string to compare: each list's kind, and
 * the words and tick of its options, in reading order. It is equal exactly when
 * the server sees the same choices, whatever changed around them. Null for a
 * tree without a choice list.
 */
export function choicesIn(nodes: DocNode[]): string | null {
  const lists: unknown[] = []
  const visit = (node: DocNode) => {
    const items = node.content ?? []
    if (node.type === 'taskList' && node.attrs?.choice) {
      lists.push([node.attrs.choice, ...items.map((i) => [optionText(i).replace(/\s+/g, ' ').trim(), !!i.attrs?.checked])])
    }
    items.forEach(visit)
  }
  nodes.forEach(visit)
  return lists.length ? JSON.stringify(lists) : null
}
