import type { Editor } from '@tiptap/core'
import { NodeViewContent, NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type PointerEvent } from 'react'
import { DropdownMenu } from 'radix-ui'
import { BlockHandle } from '../BlockHandle'
import { useEditable, useHTMLPreviewAllowed } from '../editable'
import { CopyIcon } from '../icons'
import { isMermaid, mermaidDocument, mermaidReport, mermaidScriptURL, mermaidTheme, type MermaidReport } from '../mermaid'
import { LANGUAGES } from '../schema/codeBlock'
import { PreviewFrame } from './PreviewFrame'
import { Button } from '../../ui/Button'
import { keepMovedFocus } from '../../ui/focus'
import { classes } from '../../ui/classes'
import block from '../block.module.css'
import spoken from '../spokenText.module.css'
import code from './codeFrame.module.css'
import styles from './CodeBlockView.module.css'
import previewStyles from './PreviewFrame.module.css'

type MermaidView = 'source' | 'diagram'

/** The app's theme name (data-theme on <html>), so a diagram redraws when it changes. */
function subscribeTheme(change: () => void) {
  const observer = new MutationObserver(change)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'style', 'class'] })
  return () => observer.disconnect()
}
const themeSnapshot = () => `${document.documentElement.dataset.theme ?? ''}|${document.documentElement.getAttribute('style') ?? ''}|${document.documentElement.className}`
const useThemeKey = () => useSyncExternalStore(subscribeTheme, themeSnapshot, () => '')

/** A Mermaid block's Diagram view: the diagram drawn in the sandboxed frame, or what kept it from drawing. */
function MermaidDiagram({ source, themeKey, onEditSource }: { source: string; themeKey: string; onEditSource?: () => void }) {
  const [report, setReport] = useState<MermaidReport | null>(null)
  const [slow, setSlow] = useState(false)
  const [attempt, setAttempt] = useState(0)
  const theme = useMemo(() => {
    void themeKey // the tokens are read again when the theme changes
    return mermaidTheme(document.documentElement)
  }, [themeKey])
  const doc = useMemo(() => mermaidDocument(source, { scriptURL: mermaidScriptURL(), theme }), [source, theme])
  // The shell answers within 5 s (PreviewFrame); mermaid itself has a while longer to load and draw.
  useEffect(() => {
    if (report) return
    const t = setTimeout(() => setSlow(true), 20000)
    return () => clearTimeout(t)
  }, [report, attempt])
  if (report && 'error' in report) {
    return (
      <div className={styles.diagramError} role="alert" contentEditable={false}>
        <p className={styles.diagramErrorTitle}>This diagram has an error.</p>
        <pre className={styles.diagramErrorText} data-testid="mermaid-error-message">{report.error}</pre>
        {onEditSource && (
          <Button size="small" className={styles.editSource} onClick={onEditSource}>
            Edit source
          </Button>
        )}
      </div>
    )
  }
  return (
    <PreviewFrame
      key={attempt}
      source={doc}
      automatic
      title="Mermaid diagram"
      loadingText="Rendering diagram…"
      failedText="Diagram could not load."
      className={styles.diagramFrame}
      onMessage={(data) => {
        const r = mermaidReport(data)
        if (r) setReport(r)
      }}
      pending={!report}
      failed={slow || (report !== null && 'unavailable' in report)}
      onRetry={() => {
        setReport(null)
        setSlow(false)
        setAttempt((n) => n + 1)
      }}
    />
  )
}

/** Puts the caret at the start of the source, once it shows. */
function focusSource(editor: Editor, getPos: () => number | undefined) {
  requestAnimationFrame(() => {
    const pos = getPos()
    if (editor.isDestroyed || typeof pos !== 'number') return
    editor.chain().focus().setTextSelection(pos + 1).scrollIntoView().run()
  })
}

/** Code block (DESIGN Editor & KB): language pill, Copy, exact whitespace, `syntax-*` highlighting. */
export function CodeBlockView({ node, editor, getPos, updateAttributes, selected, selectionInside }: ReactNodeViewProps) {
  const language = node.attrs.language as string
  const editable = useEditable()
  const previewAllowed = useHTMLPreviewAllowed()
  // A Mermaid block shows Source or Diagram; history previews and diffs show source only.
  const mermaid = isMermaid(language) && previewAllowed
  const source = node.textContent
  const themeKey = useThemeKey()
  const inside = !!selectionInside
  // Edit mode starts on Source when the block is empty or the caret is in it.
  const [view, setView] = useState<MermaidView>(() => (!editable || (source.trim() && !inside) ? 'diagram' : 'source'))
  // Leaving edit mode shows the diagram; entering it on an empty block, the
  // caret entering the block, or its text changing shows the source.
  const [seen, setSeen] = useState({ editable, inside, source })
  if (seen.editable !== editable || seen.inside !== inside || seen.source !== source) {
    setSeen({ editable, inside, source })
    if (!editable) setView('diagram')
    else if ((inside && !seen.inside) || (seen.editable && seen.source !== source) || (!seen.editable && !source.trim())) setView('source')
  }
  const showDiagram = mermaid && view === 'diagram'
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
    <NodeViewWrapper
      className={classes(block.block, block.ring, code.codeFrame)}
      data-testid={mermaid ? 'mermaid-block' : 'code-block'}
      data-handled=""
      data-active={selected || selectionInside || undefined}
      data-wide={mermaid ? 'full' : 'content'}
      data-view={mermaid ? view : undefined}
    >
      <BlockHandle editor={editor} getPos={getPos} name="Code block" />
      <div className={code.codeHead} contentEditable={false}>
        {editable ? (
          <DropdownMenu.Root>
            <DropdownMenu.Trigger className={code.languagePill} aria-label={`Code language: ${languageLabel}`}>
              <span className={styles.languageName}>{languageLabel}</span>
              <span aria-hidden="true">▾</span>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content className={styles.languageMenu} onCloseAutoFocus={keepMovedFocus} sideOffset={4} align="start">
                <DropdownMenu.RadioGroup value={language} onValueChange={(value) => updateAttributes({ language: value })}>
                  {options.map((option) => (
                    <DropdownMenu.RadioItem
                      className={styles.languageOption}
                      key={option.value}
                      value={option.value}
                      onPointerMove={(event) => stillPointer(event, true)}
                      onPointerLeave={(event) => stillPointer(event, false)}
                    >
                      <span className={styles.optionName} data-testid="language-option-text">{option.label}</span>
                      <DropdownMenu.ItemIndicator aria-hidden="true">✓</DropdownMenu.ItemIndicator>
                    </DropdownMenu.RadioItem>
                  ))}
                </DropdownMenu.RadioGroup>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        ) : (
          <span className={code.languagePill}>{languageLabel}</span>
        )}
        {mermaid && (
          <div className={styles.diagramViews} role="group" aria-label="Mermaid view">
            {(['source', 'diagram'] as const).map((v) => (
              <Button key={v} kind="quiet" size="small" aria-pressed={view === v} onClick={() => setView(v)}>
                {v === 'source' ? 'Source' : 'Diagram'}
              </Button>
            ))}
          </div>
        )}
        <Button
          kind="quiet"
          size="small"
          className={classes(code.headButton, styles.copyButton)}
          data-testid="code-copy"
          onClick={() => {
            void navigator.clipboard?.writeText(node.textContent).then(() => setCopied(true), () => setCopied(false))
          }}
        >
          <CopyIcon />
          Copy
        </Button>
        <span className={spoken.spoken} role="status">
          {copied ? 'Copied' : ''}
        </span>
      </div>
      <pre
        className={classes(code.codeBody, styles.codeSource)}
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
        <NodeViewContent<'code'> as="code" className={code.codeText} />
      </pre>
      {showDiagram &&
        (source.trim() ? (
          <MermaidDiagram
            // The frame takes its document once: a theme change draws it again.
            key={`${themeKey}\n${source}`}
            source={source}
            themeKey={themeKey}
            onEditSource={
              editable
                ? () => {
                    setView('source')
                    focusSource(editor, getPos)
                  }
                : undefined
            }
          />
        ) : (
          <p className={previewStyles.previewStatus} contentEditable={false}>
            Empty diagram
          </p>
        ))}
    </NodeViewWrapper>
  )
}
