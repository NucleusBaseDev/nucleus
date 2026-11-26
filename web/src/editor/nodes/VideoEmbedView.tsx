import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useState } from 'react'
import { BlockHandle } from '../BlockHandle'
import { PlayIcon } from '../icons'
import { videoTarget } from '../schema/model'

/** Video link embed: a 16:9 frame that loads the YouTube, Vimeo or Loom player in place only when played. */
export function VideoEmbedView({ node, editor, getPos, selected }: ReactNodeViewProps) {
  const url = typeof node.attrs.url === 'string' ? node.attrs.url : ''
  const target = videoTarget(url)
  const [playing, setPlaying] = useState(false)
  return (
    <NodeViewWrapper className="nb-block nb-video" data-handled="" data-active={selected || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Video" />
      <div className="nb-video-card" contentEditable={false}>
        <div className="nb-video-frame">
          {!target ? (
            <span className="nb-video-none">Not a YouTube, Vimeo or Loom link</span>
          ) : playing ? (
            <iframe
              src={`${target.embed}?autoplay=1`}
              title={`${target.host} video`}
              allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
              referrerPolicy="strict-origin-when-cross-origin"
              sandbox="allow-scripts allow-same-origin allow-presentation allow-popups"
            />
          ) : (
            <button type="button" className="nb-video-play" onClick={() => setPlaying(true)} aria-label={`Play ${target.host} video`}>
              <PlayIcon />
            </button>
          )}
        </div>
        <div className="nb-video-meta">
          <span className="nb-video-title">{url || 'No link'}</span>
          <span className="nb-video-host">{target?.host ?? 'Video'}</span>
        </div>
      </div>
    </NodeViewWrapper>
  )
}
