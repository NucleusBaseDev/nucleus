import type { Tag } from '../../data/client'
import { LockIcon, SparkIcon } from '../../ui/icons'

/**
 * The AI (spark) or Non-AI (lock) badge of a tree row (FR-38). Its text is
 * the row's accessible description; the glyph shape, not color alone, tells
 * the tags apart.
 */
export function TagBadge({ id, tag, inherited }: { id: string; tag: Exclude<Tag, ''>; inherited: boolean }) {
  return (
    <span className="tree-badge" data-testid="tag-badge" data-tag={tag} data-inherited={inherited || undefined}>
      {tag === 'ai' ? <SparkIcon size={12} /> : <LockIcon size={12} />}
      <span className="sr-only" id={id}>
        {tag === 'ai' ? 'AI-tagged' : 'Non-AI'}
        {inherited && ' (from a folder above)'}
      </span>
    </span>
  )
}
