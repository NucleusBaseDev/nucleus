import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useState } from 'react'
import { BlockHandle } from '../BlockHandle'
import { PlayIcon } from '../icons'
import { videoTarget } from '../schema/model'
import { classes } from '../../ui/classes'
import block from '../block.module.css'
import styles from './VideoEmbedView.module.css'

/** Video link embed: a 16:9 frame that loads the YouTube, Vimeo or Loom player in place only when played. */
export function VideoEmbedView({ node, editor, getPos, selected }: ReactNodeViewProps) {
  const url = typeof node.attrs.url === 'string' ? node.attrs.url : ''
  const target = videoTarget(url)
  const [playing, setPlaying] = useState(false)
  return (
    <NodeViewWrapper className={block.block} data-testid="video-block" data-handled="" data-active={selected || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Video" />
      <div className={classes(styles.videoCard, block.ring)} contentEditable={false}>
        <div className={styles.videoFrame}>
          {!target ? (
            <span className={styles.videoNone}>Not a YouTube, Vimeo or Loom link</span>
          ) : playing ? (
            <iframe
              src={`${target.embed}?autoplay=1`}
              title={`${target.host} video`}
              allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
              referrerPolicy="strict-origin-when-cross-origin"
              sandbox="allow-scripts allow-same-origin allow-presentation allow-popups"
            />
          ) : (
            <button type="button" className={styles.videoPlay} onClick={() => setPlaying(true)} aria-label={`Play ${target.host} video`}>
              <PlayIcon />
            </button>
          )}
        </div>
        <div className={styles.videoMeta}>
          <span className={styles.videoTitle}>{url || 'No link'}</span>
          <span className={styles.videoHost}>{target?.host ?? 'Video'}</span>
        </div>
      </div>
    </NodeViewWrapper>
  )
}
