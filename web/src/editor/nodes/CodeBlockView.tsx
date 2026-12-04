import { NodeViewContent, NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useEffect, useRef, useState, type PointerEvent } from 'react'
import { DropdownMenu } from 'radix-ui'
import { BlockHandle } from '../BlockHandle'
import { useEditable } from '../editable'
import { CopyIcon } from '../icons'
import { LANGUAGES } from '../schema/codeBlock'

/** Code block (DESIGN Editor & KB): language pill, Copy, exact whitespace, `syntax-*` highlighting. */
export function CodeBlockView({ node, editor, getPos, updateAttributes, selected, selectionInside }: ReactNodeViewProps) {
  const language = node.attrs.language as string
  const editable = useEditable()
  const [copied, setCopied] = useState(false)
  // Safari sends pointer events to a resting mouse when the list scrolls under
  // it; the menu would take them as hovering and steal the keyboard's focus.
  // Events from a pointer that has not moved leave focus alone.
  const pointer = useRef('')
  const stillPointer = (event: PointerEvent, record: boolean) => {
    const at = `${event.clientX},${event.clientY}`
    if (at === pointer.current) event.preventDefault()
    if (record) pointer.current = at
  }
  useEffect(() => {
    if (!copied) return
    const t = setTimeout(() => setCopied(false), 1500)
    return () => clearTimeout(t)
  }, [copied])
  const known = LANGUAGES.some((l) => l.value === language)
  const options = known ? LANGUAGES : [...LANGUAGES, { value: language, label: language }]
  const languageLabel = options.find((option) => option.value === language)?.label ?? language

  return (
    <NodeViewWrapper className="nb-block nb-code" data-handled="" data-active={selected || selectionInside || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Code block" />
      <div className="nb-code-head" contentEditable={false}>
        {editable ? (
          <DropdownMenu.Root>
            <DropdownMenu.Trigger className="nb-code-lang" aria-label={`Code language: ${languageLabel}`}>
              <span className="nb-code-lang-value">{languageLabel}</span>
              <span aria-hidden="true">▾</span>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content className="nb-language-menu" sideOffset={4} align="start">
                <DropdownMenu.RadioGroup value={language} onValueChange={(value) => updateAttributes({ language: value })}>
                  {options.map((option) => (
                    <DropdownMenu.RadioItem
                      className="nb-language-option"
                      key={option.value}
                      value={option.value}
                      onPointerMove={(event) => stillPointer(event, true)}
                      onPointerLeave={(event) => stillPointer(event, false)}
                    >
                      <span className="nb-language-option-text">{option.label}</span>
                      <DropdownMenu.ItemIndicator aria-hidden="true">✓</DropdownMenu.ItemIndicator>
                    </DropdownMenu.RadioItem>
                  ))}
                </DropdownMenu.RadioGroup>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        ) : (
          <span className="nb-code-lang">{languageLabel}</span>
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
      <pre
        className="nb-code-body"
        spellCheck={false}
        onMouseDown={(event) => {
          // An empty code element occupies no width. Clicking its padded frame
          // can focus the editor without creating a browser selection after a
          // menu closes; place the caret in the empty block synchronously.
          if (!editable || node.content.size !== 0) return
          const pos = getPos()
          if (typeof pos !== 'number') return
          event.preventDefault()
          editor.commands.setTextSelection(pos + 1)
          editor.view.focus()
        }}
      >
        <NodeViewContent<'code'> as="code" />
      </pre>
    </NodeViewWrapper>
  )
}
