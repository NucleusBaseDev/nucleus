import type { Editor } from '@tiptap/core'
import { closeHistory } from '@tiptap/pm/history'
import type { LinkPick } from './links'

function linkNode(p: LinkPick) {
  if (p.kind === 'issue') return { type: 'issueRef', attrs: { issueId: p.issue.id, text: p.issue.key } }
  if (p.kind === 'section') return { type: 'sectionLink', attrs: { pageId: p.page.id, blockId: p.heading.id, text: p.heading.text } }
  return { type: 'pageLink', attrs: { pageId: p.page.id, text: p.page.name } }
}

/** Puts a link and a space in place of the range. It is an undo step of its own, so undo brings back what was typed there. */
export function insertLink(editor: Editor, range: { from: number; to: number }, pick: LinkPick) {
  const size = editor.state.doc.content.size
  editor
    .chain()
    .focus()
    .command(({ tr }) => {
      closeHistory(tr)
      return true
    })
    .insertContentAt({ from: Math.min(range.from, size), to: Math.min(range.to, size) }, [linkNode(pick), { type: 'text', text: ' ' }])
    .run()
}
