import { NodeViewContent, NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useEffect, useState } from 'react'
import { BlockHandle } from '../BlockHandle'
import { useEditable } from '../editable'
import { CopyIcon } from '../icons'
import { LANGUAGES } from '../schema/codeBlock'

/** Code block (DESIGN Editor & KB): language pill, Copy, exact whitespace, `syntax-*` highlighting. */
export function CodeBlockView({ node, editor, getPos, updateAttributes, selected, selectionInside }: ReactNodeViewProps) {
  const language = node.attrs.language as string
  const editable = useEditable()
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!copied) return
    const t = setTimeout(() => setCopied(false), 1500)
    return () => clearTimeout(t)
  }, [copied])
  const known = LANGUAGES.some((l) => l.value === language)
  const options = known ? LANGUAGES : [...LANGUAGES, { value: language, label: language }]

  return (
    <NodeViewWrapper className="nb-block nb-code" data-handled="" data-active={selected || selectionInside || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Code block" />
      <div className="nb-code-head" contentEditable={false}>
        {editable ? (
          <select
            className="nb-code-lang"
            aria-label="Code language"
            value={language}
            onChange={(e) => updateAttributes({ language: e.target.value })}
          >
            {options.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        ) : (
          <span className="nb-code-lang">{options.find((o) => o.value === language)?.label}</span>
        )}
        <button
          type="button"
          className="nb-code-copy"
          onClick={() => {
            void navigator.clipboard?.writeText(node.textContent).then(() => setCopied(true), () => setCopied(false))
          }}
        >
          <CopyIcon />
          Copy
        </button>
        <span className="nb-sr" role="status">
          {copied ? 'Copied' : ''}
        </span>
      </div>
      <pre className="nb-code-body" spellCheck={false}>
        <NodeViewContent<'code'> as="code" />
      </pre>
    </NodeViewWrapper>
  )
}
