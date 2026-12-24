import type { ReactNode } from 'react'
import { useKbContext } from '../../../data/kbContext'
import { useSingleKeysOn } from '../../../data/preferences'
import { CustomAttributes } from '../CustomAttributes'
import { AttributeFields } from './AttributeFields'
import type { AttributesProps } from './attributeTrigger'
import type { FieldError } from './useAttributeEdits'
import { useScrollEdges } from './useScrollEdges'

/** The attributes as the side panel's rows, with a hint of their keys. */
export function AttributeSidebar({ error, ...props }: AttributesProps & { error: FieldError | null }) {
  const { orgId } = useKbContext()
  const singleKeys = useSingleKeysOn()
  const { issue, project, canEdit } = props
  return (
    <div className="attrs">
      <AttributeFields {...props} chips={false} singleKeys={singleKeys} />
      <CustomAttributes orgId={orgId} issue={issue} project={project} canEdit={canEdit} />
      {canEdit && singleKeys && (
        <p className="attr-hint" aria-hidden="true">
          <span>Click or press</span> <kbd>A</kbd> <kbd>S</kbd> <kbd>T</kbd> <kbd>P</kbd> <kbd>L</kbd> <kbd>D</kbd> <span>to change</span>
        </p>
      )}
      <ErrorNote error={error} />
    </div>
  )
}

/** The attributes on a phone: a row of chips, with the custom ones below it. */
export function AttributeChips({ error, ...props }: AttributesProps & { error: FieldError | null }) {
  const { orgId } = useKbContext()
  const singleKeys = useSingleKeysOn()
  const { issue, project, canEdit } = props
  return (
    <>
      <ChipRow>
        <AttributeFields {...props} chips singleKeys={singleKeys} />
      </ChipRow>
      <CustomAttributes orgId={orgId} issue={issue} project={project} canEdit={canEdit} />
      <ErrorNote error={error} />
    </>
  )
}

function ErrorNote({ error }: { error: FieldError | null }) {
  if (!error) return null
  return (
    <p className="row-note row-error" data-testid={`${error.field}-error`}>
      {error.message}
    </p>
  )
}

/** A row that scrolls sideways. It shows a persistent cue only while it actually
 * overflows, including on systems where overlay scrollbars disappear when idle. */
function ChipRow({ children }: { children: ReactNode }) {
  const { row, overflow, left, right } = useScrollEdges(children)
  return (
    <div className="attr-chips-wrap">
      <div ref={row} className="attr-chips" role="group" aria-label={overflow ? 'Attributes, scroll horizontally for more' : 'Attributes'} tabIndex={overflow ? 0 : undefined}>
        {children}
      </div>
      <p className="attr-scroll-cue" aria-hidden="true" data-visible={overflow || undefined}>
        {left ? '← ' : ''}Scroll for more{right ? ' →' : ''}
      </p>
    </div>
  )
}
