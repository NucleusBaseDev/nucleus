import { Node, textblockTypeInputRule } from '@tiptap/core'
import type { Node as PMNode } from '@tiptap/pm/model'
import { Plugin, PluginKey, TextSelection, type EditorState, type Transaction } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import bash from 'highlight.js/lib/languages/bash'
import css from 'highlight.js/lib/languages/css'
import go from 'highlight.js/lib/languages/go'
import java from 'highlight.js/lib/languages/java'
import javascript from 'highlight.js/lib/languages/javascript'
import json from 'highlight.js/lib/languages/json'
import markdown from 'highlight.js/lib/languages/markdown'
import python from 'highlight.js/lib/languages/python'
import rust from 'highlight.js/lib/languages/rust'
import sql from 'highlight.js/lib/languages/sql'
import typescript from 'highlight.js/lib/languages/typescript'
import xml from 'highlight.js/lib/languages/xml'
import yaml from 'highlight.js/lib/languages/yaml'
import { createLowlight } from 'lowlight'
import { LANGUAGE_RE } from './model'
import { changedRanges } from './table'

/** A small, bundled set of common languages (no network, no auto-detection). */
export const lowlight = createLowlight({ bash, css, go, java, javascript, json, markdown, python, rust, sql, typescript, xml, yaml })

/** The language picker: value is the stored `language` attr. */
export const LANGUAGES: { value: string; label: string }[] = [
  { value: '', label: 'Plain text' },
  { value: 'bash', label: 'Bash' },
  { value: 'css', label: 'CSS' },
  { value: 'go', label: 'Go' },
  { value: 'html', label: 'HTML' },
  { value: 'java', label: 'Java' },
  { value: 'javascript', label: 'JavaScript' },
  { value: 'json', label: 'JSON' },
  { value: 'markdown', label: 'Markdown' },
  { value: 'mermaid', label: 'Mermaid' },
  { value: 'python', label: 'Python' },
  { value: 'rust', label: 'Rust' },
  { value: 'sql', label: 'SQL' },
  { value: 'typescript', label: 'TypeScript' },
  { value: 'yaml', label: 'YAML' },
]

type Span = [from: number, to: number, cls: string]

interface HastNode {
  type: string
  value?: string
  properties?: { className?: string[] }
  children?: HastNode[]
}

/** Highlight spans (offsets into the code text), each class an `hljs-*` token. */
export function highlightSpans(code: string, language: string): Span[] {
  if (!language || !lowlight.registered(language)) return []
  const out: Span[] = []
  let offset = 0
  const walk = (nodes: HastNode[], classes: string[]) => {
    for (const n of nodes) {
      if (n.type === 'text') {
        const len = n.value?.length ?? 0
        if (classes.length && len) out.push([offset, offset + len, classes.join(' ')])
        offset += len
      } else if (n.children) {
        walk(n.children, [...classes, ...(n.properties?.className ?? [])])
      }
    }
  }
  walk(lowlight.highlight(language, code).children as HastNode[], [])
  return out
}

export const codeHighlightKey = new PluginKey<DecorationSet>('codeHighlight')

const spanCache = new WeakMap<PMNode, Span[]>()

function blockDecorations(node: PMNode, pos: number): Decoration[] {
  let spans = spanCache.get(node)
  if (!spans) {
    spans = highlightSpans(node.textContent, node.attrs.language as string)
    spanCache.set(node, spans)
  }
  return spans.map(([from, to, cls]) => Decoration.inline(pos + 1 + from, pos + 1 + to, { class: cls }))
}

export function allDecorations(doc: PMNode): DecorationSet {
  const decos: Decoration[] = []
  doc.descendants((node, pos) => {
    if (node.type.name !== 'codeBlock') return !node.isTextblock
    decos.push(...blockDecorations(node, pos))
    return false
  })
  return DecorationSet.create(doc, decos)
}

/** Map the existing highlighting and recompute only the code blocks the transaction touched. */
function updateDecorations(tr: Transaction, set: DecorationSet): DecorationSet {
  let next = set.map(tr.mapping, tr.doc)
  const touched = new Map<number, PMNode>()
  const size = tr.doc.content.size
  for (const [from, to] of changedRanges(tr)) {
    tr.doc.nodesBetween(Math.max(0, Math.min(from, size)), Math.max(0, Math.min(to, size)), (node, pos) => {
      if (node.type.name === 'codeBlock') {
        touched.set(pos, node)
        return false
      }
      return !node.isTextblock
    })
  }
  for (const [pos, node] of touched) {
    next = next.remove(next.find(pos, pos + node.nodeSize)).add(tr.doc, blockDecorations(node, pos))
  }
  return next
}

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    nucleusCodeBlock: {
      setCodeBlock: (attrs?: { language?: string }) => ReturnType
    }
  }
}

/**
 * codeBlock{language}: one unmarked text node, whitespace kept exactly.
 * Highlighting is decorations only (`hljs-*` classes styled with the
 * `syntax-*` tokens), so it never changes the text.
 */
export const CodeBlock = Node.create({
  name: 'codeBlock',
  group: 'block',
  content: 'text*',
  marks: '',
  code: true,
  defining: true,
  draggable: true,

  addAttributes() {
    return {
      language: {
        default: '',
        parseHTML: (el: HTMLElement) => {
          const cls = [...(el.firstElementChild?.classList ?? [])].find((c) => c.startsWith('language-'))
          const lang = cls ? cls.slice('language-'.length) : ''
          return LANGUAGE_RE.test(lang) ? lang : ''
        },
        rendered: false,
      },
    }
  },

  parseHTML() {
    return [{ tag: 'pre', preserveWhitespace: 'full' }]
  },

  renderHTML({ node }) {
    const lang = node.attrs.language as string
    return ['pre', ['code', { class: lang ? `language-${lang}` : null }, 0]]
  },

  addCommands() {
    return {
      setCodeBlock:
        (attrs) =>
        ({ commands }) =>
          commands.setNode(this.name, { language: attrs?.language ?? '' }),
    }
  },

  addKeyboardShortcuts() {
    return {
      'Mod-Alt-c': () => this.editor.commands.toggleNode(this.name, 'paragraph'),
      Enter: ({ editor }) => {
        const { $from, empty } = editor.state.selection
        if (!empty || $from.parentOffset !== $from.parent.content.size) return false
        // A paragraph holding only ```lang becomes a code block.
        if ($from.parent.type.name === 'paragraph') {
          const m = /^```([A-Za-z0-9_+#.-]*)$/.exec($from.parent.textContent)
          if (!m) return false
          return editor
            .chain()
            .command(({ tr }) => {
              tr.delete($from.start(), $from.end())
              return true
            })
            .setNode(this.name, { language: m[1] })
            .run()
        }
        // Enter on a second empty last line leaves the code block.
        if ($from.parent.type === this.type && $from.parent.textContent.endsWith('\n\n')) {
          return editor.commands.command(({ tr, state }) => {
            tr.delete($from.pos - 2, $from.pos)
            return exitCode(state, tr)
          })
        }
        return false
      },
      'Mod-Enter': ({ editor }) => editor.commands.command(({ tr, state }) => exitCode(state, tr)),
      // ArrowDown at the end of a code block that ends the document adds a paragraph to land in.
      ArrowDown: ({ editor }) => {
        const { $from, empty } = editor.state.selection
        if (!empty || $from.parent.type !== this.type || $from.parentOffset !== $from.parent.content.size) return false
        if ($from.after() !== editor.state.doc.content.size || $from.depth !== 1) return false
        return editor.commands.command(({ tr, state }) => exitCode(state, tr))
      },
      Backspace: ({ editor }) => {
        const { $from, empty } = editor.state.selection
        if (!empty || $from.parent.type !== this.type || $from.parent.content.size > 0 || $from.parentOffset > 0) return false
        return editor.commands.setNode('paragraph')
      },
    }
  },

  addInputRules() {
    return [
      textblockTypeInputRule({
        find: /^```([A-Za-z0-9_+#.-]*)[\s\n]$/,
        type: this.type,
        getAttributes: (match) => ({ language: match[1] ?? '' }),
      }),
    ]
  },

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: codeHighlightKey,
        state: {
          init: (_c, state) => allDecorations(state.doc),
          apply: (tr, set) => (tr.docChanged ? updateDecorations(tr, set) : set),
        },
        props: {
          decorations(state) {
            return this.getState(state)
          },
        },
      }),
    ]
  },
})

/** Insert a paragraph after the code block holding the caret and move there. */
function exitCode(state: EditorState, tr: Transaction): boolean {
  const { $head } = tr.selection
  if ($head.parent.type.name !== 'codeBlock') return false
  const after = $head.after()
  tr.insert(after, state.schema.nodes.paragraph.create())
  tr.setSelection(TextSelection.create(tr.doc, after + 1)).scrollIntoView()
  return true
}
