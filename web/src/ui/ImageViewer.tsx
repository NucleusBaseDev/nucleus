import { Dialog } from 'radix-ui'
import { useRef, useState, type KeyboardEvent, type MouseEvent, type RefObject } from 'react'
import { classes } from './classes'
import { CloseIcon } from './icons'
import type { Size, View } from './imageZoom'
import { useImageZoom } from './useImageZoom'
import button from './button.module.css'
import dialog from './dialog.module.css'
import srOnly from './srOnly.module.css'
import styles from './ImageViewer.module.css'

type Props = {
  url: string
  /** What the image shows, for people who can't see it. */
  description?: string
  /** The line under the image on the page; shown when it says something else. */
  caption?: string
  /** A drawing without a size of its own: it opens as large as fits. */
  scalable?: boolean
  /** What opened the viewer; focus returns to it. */
  opener: RefObject<HTMLElement | null>
  onClose: () => void
}

/**
 * One image over the whole window, as large as fits and never enlarged. A
 * click on one that is larger shows its real size, which then moves by drag,
 * wheel and arrow keys; two fingers zoom. Escape, Close and a click beside
 * the image close it.
 */
export function ImageViewer({ url, description, caption, scalable = false, opener, onClose }: Props) {
  const close = useRef<HTMLButtonElement>(null)
  const [image, setImage] = useState<Size | null>(null)
  const [failed, setFailed] = useState(false)
  const zoom = useImageZoom(image, scalable, onClose)
  const onKeyDown = (e: KeyboardEvent) => {
    if (!e.metaKey && !e.ctrlKey && !e.altKey && zoom.moveByKey(e.key)) e.preventDefault()
  }
  const beside = (e: MouseEvent) => e.target === e.currentTarget && onClose()
  const note = description && caption !== description ? caption : undefined
  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        {/* Not seen under the viewer, but it is what keeps the page from scrolling. */}
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={styles.viewer}
          aria-modal="true"
          {...(note ? {} : { 'aria-describedby': undefined })}
          onKeyDown={onKeyDown}
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            close.current?.focus()
          }}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            opener.current?.focus({ preventScroll: true })
          }}
          data-testid="image-viewer"
        >
          <div className={styles.bar} onClick={beside}>
            {zoom.larger && (
              <button type="button" className={button.ghostButton} onClick={zoom.toggle}>
                {zoom.zoomed ? 'Fit to window' : 'Show real size'}
              </button>
            )}
            <Dialog.Close ref={close} className={classes(button.iconButton, styles.close)} aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <div className={styles.stage} data-click={zoom.zoomed ? 'move' : zoom.larger ? 'zoom' : undefined} data-testid="image-stage" {...zoom.stage}>
            {failed ? (
              <p className={styles.failed}>Image unavailable</p>
            ) : (
              <img
                className={styles.image}
                style={drawn(zoom.drawn, zoom.view)}
                src={url}
                alt={description ?? ''}
                referrerPolicy="no-referrer"
                draggable={false}
                onLoad={(e) => setImage(sizeOf(e.currentTarget))}
                onError={() => setFailed(true)}
              />
            )}
          </div>
          <div className={description || caption ? styles.words : srOnly.srOnly} onClick={beside}>
            <Dialog.Title className={styles.title}>{description || caption || 'Image'}</Dialog.Title>
            {note && <Dialog.Description className={styles.caption}>{note}</Dialog.Description>}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/** The browser may report no size for a drawing without one: then it is the one CSS gives it. */
const sizeOf = (img: HTMLImageElement): Size => ({ width: img.naturalWidth || 300, height: img.naturalHeight || 150 })

/** Where the image goes, on whole pixels so that its real size is sharp. Out of sight until its size is known. */
function drawn(image: Size | undefined, view: View | null) {
  if (!image || !view) return { visibility: 'hidden' as const }
  const [width, height] = [image.width * view.scale, image.height * view.scale]
  return { width, height, transform: `translate(${Math.round(view.x - width / 2)}px, ${Math.round(view.y - height / 2)}px)` }
}
