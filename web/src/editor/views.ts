import type { AnyExtension, Node as TiptapNode } from '@tiptap/core'
import { ReactNodeViewRenderer, type ReactNodeViewProps, type ReactNodeViewRendererOptions } from '@tiptap/react'
import type { ComponentType } from 'react'
import { AttachmentView } from './nodes/AttachmentView'
import { CalloutView } from './nodes/CalloutView'
import { ChipView } from './nodes/ChipView'
import { CodeBlockView } from './nodes/CodeBlockView'
import { HTMLBlockView } from './nodes/HTMLBlockView'
import { ImageView } from './nodes/ImageView'
import { TableView } from './nodes/TableView'
import { ToggleView } from './nodes/ToggleView'
import { VideoEmbedView } from './nodes/VideoEmbedView'

type Options = Partial<ReactNodeViewRendererOptions>

const CONTROLS = 'input, button, select, textarea, [role="button"]'

/**
 * Which events ProseMirror leaves to a block with a handle. TipTap's default
 * also swallows drag events from a <button>, so dragging by the grip never
 * reached ProseMirror's drag-and-drop; here the grip's drag events and every
 * drop go to ProseMirror, and the block's own controls keep their events.
 */
function handledStopEvent({ event }: { event: Event }): boolean {
  const t = event.target as HTMLElement | null
  if (!t?.closest) return false
  if (t.closest('[data-node-view-content]')) return false
  const type = event.type
  if (type.startsWith('drag') || type === 'drop') return !!t.closest('[data-action-menu]') && !t.closest('[data-drag-handle]')
  if (type === 'copy' || type === 'cut' || type === 'paste') return false
  // A press can land on the icon or image inside a control.
  if (t.closest(CONTROLS) || t.closest('[data-action-menu]')) return true
  // A click on the block's frame selects the block.
  return type !== 'mousedown'
}

const handled: Options = { stopEvent: handledStopEvent }

const views: Record<string, [ComponentType<ReactNodeViewProps>, Options?]> = {
  attachment: [AttachmentView, handled],
  callout: [CalloutView],
  codeBlock: [CodeBlockView, handled],
  htmlBlock: [HTMLBlockView, handled],
  image: [ImageView, handled],
  issueRef: [ChipView],
  pageLink: [ChipView],
  sectionLink: [ChipView],
  table: [TableView, { ...handled, contentDOMElementTag: 'tbody' }],
  toggle: [ToggleView],
  videoEmbed: [VideoEmbedView, handled],
}

/** The schema extensions with their React node views attached. */
export function withNodeViews(extensions: AnyExtension[]): AnyExtension[] {
  return extensions.map((ext) => {
    const v = views[ext.name]
    if (!v || ext.type !== 'node') return ext
    const [component, options] = v
    return (ext as TiptapNode).extend({
      addNodeView() {
        return ReactNodeViewRenderer(component, options)
      },
    })
  })
}
