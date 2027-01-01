import { useLayoutEffect, useRef, useState } from 'react'
import { Button } from '../../ui/Button'
import { classes } from '../../ui/classes'
import styles from './PreviewFrame.module.css'

const MAX_PREVIEW_HEIGHT = 1_000_000

export interface PreviewFrameProps {
  /** The document the /html-preview shell writes into the frame. */
  source: string
  /** Size the frame by the shell's height reports (live read previews and diagrams). */
  automatic?: boolean
  /** The frame's accessible name. */
  title: string
  /** Shown while the shell is not ready (or while `pending`). */
  loadingText: string
  /** Shown when the shell does not answer in time (or when `failed`), with Retry. */
  failedText: string
  className?: string
  /** Messages other than the shell's from this frame (its window, opaque origin); the caller checks their shape. */
  onMessage?: (data: unknown) => void
  /** The caller is still waiting on the frame after the shell is ready: the loading text stays and the frame stays hidden. */
  pending?: boolean
  /** The caller saw the frame fail: the failed text and Retry show instead of the frame. */
  failed?: boolean
  /** Retry was chosen: the frame loads again. */
  onRetry?: () => void
}

/**
 * The opaque-origin preview frame (AD-35): the `/html-preview` shell in an
 * `allow-scripts` sandbox without same-origin, sent its document once by
 * postMessage. Only messages from this frame's window with origin `null`
 * are read; height reports must be whole numbers in range and are applied
 * at most every 100 ms. The shell has 5 s to say it is ready.
 */
export function PreviewFrame({
  source,
  automatic = false,
  title,
  loadingText,
  failedText,
  className,
  onMessage,
  pending = false,
  failed = false,
  onRetry,
}: PreviewFrameProps) {
  const frame = useRef<HTMLIFrameElement>(null)
  const sent = useRef(false)
  const [attempt, setAttempt] = useState(0)
  const [status, setStatus] = useState<'loading' | 'ready' | 'error'>('loading')
  const [height, setHeight] = useState<number | undefined>()
  const other = useRef(onMessage)
  useLayoutEffect(() => {
    other.current = onMessage
  }, [onMessage])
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
      if (!data || typeof data !== 'object' || !('type' in data)) return
      if (data.type !== 'nucleus-html-preview-height') {
        other.current?.(data)
        return
      }
      if (!automatic || !('height' in data) || typeof data.height !== 'number' || !Number.isInteger(data.height) || data.height < 1 || data.height > MAX_PREVIEW_HEIGHT) return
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
  const shown = failed ? 'error' : status === 'ready' && pending ? 'loading' : status
  const retry = () => {
    sent.current = false
    setStatus('loading')
    setAttempt((n) => n + 1)
    onRetry?.()
  }
  return (
    <div contentEditable={false}>
      {shown === 'loading' && <p className={styles.previewStatus} role="status">{loadingText}</p>}
      {shown === 'error' && <p className={styles.previewStatus} role="alert">{failedText} <Button kind="quiet" size="small" onClick={retry}>Retry</Button></p>}
      {shown !== 'error' && <iframe
        key={attempt}
        ref={frame}
        title={title}
        className={classes(styles.previewFrame, className)}
        height={automatic ? height : undefined}
        data-loading={shown === 'loading' || undefined}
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
