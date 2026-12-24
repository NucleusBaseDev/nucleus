import type { Doc } from '../editor/schema/model'

/** Plain text of a tree, one block per line: "Copy my text" (no Markdown). */
export function docText(doc: Doc): string {
  const lines: string[] = []
  const inline = (nodes: Doc['content'] | undefined): string =>
    (nodes ?? []).map((n) => {
      if (n.type === 'text') return n.text ?? ''
      if (n.type === 'hardBreak') return '\n'
      if (n.type === 'pageLink' || n.type === 'sectionLink' || n.type === 'issueRef') return String(n.attrs?.text ?? '')
      return inline(n.content)
    }).join('')
  const walk = (nodes: Doc['content'] | undefined) => {
    for (const n of nodes ?? []) {
      const kids = n.content ?? []
      if (n.type === 'image') lines.push(String(n.attrs?.alt ?? ''))
      else if (kids.length && kids.every((k) => k.type === 'text' || k.type === 'hardBreak' || !k.attrs?.id)) lines.push(inline(kids))
      else if (!kids.length && n.type !== 'horizontalRule') lines.push('')
      else walk(kids)
    }
  }
  walk(doc.content)
  return lines.join('\n')
}
