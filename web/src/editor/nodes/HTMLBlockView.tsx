import { NodeViewContent, NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { BlockHandle } from '../BlockHandle'
import { useEditable, useHTMLPreviewAllowed } from '../editable'

const MAX_PREVIEW_HEIGHT = 1_000_000

function Preview({ source, automatic = false }: { source: string; automatic?: boolean }) {
  const frame = useRef<HTMLIFrameElement>(null)
  const sent = useRef(false)
  const [attempt, setAttempt] = useState(0)
  const [status, setStatus] = useState<'loading' | 'ready' | 'error'>('loading')
  const [height, setHeight] = useState<number | undefined>()
  useLayoutEffect(() => {
    let lastResize = 0
    let pendingHeight: number | undefined
    let resizeTimer: ReturnType<typeof setTimeout> | undefined
    const onMessage = (event: MessageEvent) => {
      if (event.source !== frame.current?.contentWindow || event.origin !== 'null') return
      if (event.data === 'nucleus-html-preview-ready') {
        clearTimeout(timeout)
        setStatus('ready')
        return
      }
      const data: unknown = event.data
      if (!automatic || !data || typeof data !== 'object' || !('type' in data) || data.type !== 'nucleus-html-preview-height' || !('height' in data) || typeof data.height !== 'number' || !Number.isInteger(data.height) || data.height < 1 || data.height > MAX_PREVIEW_HEIGHT) return
      pendingHeight = data.height
      if (resizeTimer) return
      const apply = () => {
        resizeTimer = undefined
        lastResize = Date.now()
        setHeight(pendingHeight)
      }
      const delay = Math.max(0, 100 - (Date.now() - lastResize))
      if (delay) resizeTimer = setTimeout(apply, delay)
      else apply()
    }
    window.addEventListener('message', onMessage)
    const timeout = setTimeout(() => setStatus('error'), 5000)
    return () => {
      clearTimeout(timeout)
      clearTimeout(resizeTimer)
      window.removeEventListener('message', onMessage)
    }
  }, [attempt, automatic])
  return (
    <div contentEditable={false}>
      {status === 'loading' && <p className="nb-html-status" role="status">Loading HTML…</p>}
      {status === 'error' && <p className="nb-html-status" role="alert">HTML could not load. <button type="button" className="nb-html-retry" onClick={() => { sent.current = false; setStatus('loading'); setAttempt((n) => n + 1) }}>Retry</button></p>}
      {status !== 'error' && <iframe
        key={attempt}
        ref={frame}
        title="HTML preview"
        className="nb-html-preview"
        height={automatic ? height : undefined}
        data-loading={status === 'loading' || undefined}
        sandbox="allow-scripts"
        referrerPolicy="no-referrer"
        src="/html-preview"
        onLoad={(event) => {
          if (sent.current) return
          sent.current = true
          event.currentTarget.contentWindow?.postMessage({ source, automatic }, '*')
        }}
      />}
    </div>
  )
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
