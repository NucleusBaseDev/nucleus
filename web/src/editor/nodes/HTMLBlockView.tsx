import { NodeViewContent, NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useEffect, useRef, useState } from 'react'
import { BlockHandle } from '../BlockHandle'
import { useEditable, useHTMLPreviewAllowed } from '../editable'

function Preview({ source }: { source: string }) {
  const sent = useRef(false)
  return (
    <iframe
      title="HTML preview"
      className="nb-html-preview"
      sandbox="allow-scripts"
      referrerPolicy="no-referrer"
      src="/html-preview"
      onLoad={(event) => {
        if (sent.current) return
        sent.current = true
        event.currentTarget.contentWindow?.postMessage({ source }, '*')
      }}
    />
  )
}

export function HTMLBlockView({ node, editor, getPos, selected, selectionInside }: ReactNodeViewProps) {
  const editable = useEditable()
  const previewAllowed = useHTMLPreviewAllowed()
  const [preview, setPreview] = useState<{ source: string; revision: number } | null>(null)
  useEffect(() => {
    // Once history closes the running frame, require an explicit new run.
    // oxlint-disable-next-line react/set-state-in-effect
    if (!previewAllowed) setPreview(null)
  }, [previewAllowed])
  return (
    <NodeViewWrapper className="nb-block nb-code nb-html" data-handled="" data-active={selected || selectionInside || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="HTML block" />
      <div className="nb-code-head" contentEditable={false}>
        <span className="nb-code-lang">HTML</span>
        {previewAllowed && <button type="button" className="nb-code-copy" onClick={() => setPreview((old) => ({ source: node.textContent, revision: (old?.revision ?? 0) + 1 }))}>{preview ? 'Refresh preview' : 'Run preview'}</button>}
        {preview && <button type="button" className="nb-code-copy nb-html-close" onClick={() => setPreview(null)}>Close preview</button>}
      </div>
      <p className="nb-html-help" contentEditable={false}>Preview runs scripts and can load external resources. Refresh it after editing.</p>
      <pre className="nb-code-body" spellCheck={false} onMouseDown={(event) => {
        if (!editable || node.content.size !== 0) return
        const pos = getPos()
        if (typeof pos !== 'number') return
        event.preventDefault()
        editor.commands.setTextSelection(pos + 1)
        editor.view.focus()
      }}><NodeViewContent<'code'> as="code" /></pre>
      {previewAllowed && preview && <Preview key={preview.revision} source={preview.source} />}
    </NodeViewWrapper>
  )
}
