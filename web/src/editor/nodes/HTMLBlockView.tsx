import { NodeViewContent, NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useEffect, useState } from 'react'
import { BlockHandle } from '../BlockHandle'
import { useEditable, useHTMLPreviewAllowed } from '../editable'
import { PreviewFrame } from './PreviewFrame'

function Preview({ source, automatic = false }: { source: string; automatic?: boolean }) {
  return <PreviewFrame source={source} automatic={automatic} title="HTML preview" loadingText="Loading HTML…" failedText="HTML could not load." />
}

export function HTMLBlockView({ node, editor, getPos, selected, selectionInside }: ReactNodeViewProps) {
  const editable = useEditable()
  const previewAllowed = useHTMLPreviewAllowed()
  const automatic = !editable && previewAllowed
  const [preview, setPreview] = useState<{ source: string; revision: number } | null>(null)
  useEffect(() => {
    // Leaving edit mode or opening history closes the explicit preview.
    // oxlint-disable-next-line react/set-state-in-effect
    if (!previewAllowed || !editable) setPreview(null)
  }, [previewAllowed, editable])
  return (
    <NodeViewWrapper className="nb-block nb-code nb-html" data-handled="" data-active={selected || selectionInside || undefined} data-automatic={automatic || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="HTML block" />
      {!automatic && <div className="nb-code-head" contentEditable={false}>
        <span className="nb-code-lang">HTML</span>
        {editable && previewAllowed && <button type="button" className="nb-code-copy" onClick={() => setPreview((old) => ({ source: node.textContent, revision: (old?.revision ?? 0) + 1 }))}>{preview ? 'Refresh preview' : 'Run preview'}</button>}
        {editable && previewAllowed && preview && <button type="button" className="nb-code-copy nb-html-close" onClick={() => setPreview(null)}>Close preview</button>}
      </div>}
      {editable && <p className="nb-html-help" contentEditable={false}>Preview runs scripts and can load external resources. Refresh it after editing.</p>}
      <pre className="nb-code-body" aria-hidden={automatic || undefined} spellCheck={false} onMouseDown={(event) => {
        if (!editable || node.content.size !== 0) return
        const pos = getPos()
        if (typeof pos !== 'number') return
        event.preventDefault()
        editor.commands.setTextSelection(pos + 1)
        editor.view.focus()
      }}><NodeViewContent<'code'> as="code" /></pre>
      {automatic && (node.textContent.trim() ? <Preview key={`read:${node.textContent}`} source={node.textContent} automatic /> : <p className="nb-html-status" contentEditable={false}>Empty HTML block</p>)}
      {editable && previewAllowed && preview && <Preview key={`edit:${preview.revision}`} source={preview.source} />}
    </NodeViewWrapper>
  )
}
