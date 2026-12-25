import type { ReactNode } from 'react'
import { useKbContext } from '../../../data/kbContext'
import { useSingleKeysOn } from '../../../data/preferences'
import { CustomAttributes } from '../CustomAttributes'
import { AttributeFields } from './AttributeFields'
import type { AttributesProps } from './attributeTrigger'
import type { FieldError } from './useAttributeEdits'
import { useScrollEdges } from './useScrollEdges'
import { Kbd } from '../../../ui/Kbd'
import rowNote from '../../../ui/rowNote.module.css'
import styles from './Attributes.module.css'

/** The attributes as the side panel's rows, with a hint of their keys. */
export function AttributeSidebar({ error, ...props }: AttributesProps & { error: FieldError | null }) {
  const { orgId } = useKbContext()
  const singleKeys = useSingleKeysOn()
  const { issue, project, canEdit } = props
  return (
    <div className={styles.attrs}>
      <AttributeFields {...props} chips={false} singleKeys={singleKeys} />
      <CustomAttributes orgId={orgId} issue={issue} project={project} canEdit={canEdit} />
      {canEdit && singleKeys && (
        <p className={styles.hint} data-testid="attr-hint" aria-hidden="true">
          <span>Click or press</span> <Kbd>A</Kbd> <Kbd>S</Kbd> <Kbd>T</Kbd> <Kbd>P</Kbd> <Kbd>L</Kbd> <Kbd>D</Kbd> <span>to change</span>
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
      <CustomAttributes className={styles.belowChips} orgId={orgId} issue={issue} project={project} canEdit={canEdit} />
      <ErrorNote error={error} />
    </>
  )
}

function ErrorNote({ error }: { error: FieldError | null }) {
  if (!error) return null
  return (
    <p className={`${rowNote.note} ${rowNote.error}`} data-testid={`${error.field}-error`}>
      {error.message}
    </p>
  )
}

/** A row that scrolls sideways. It shows a persistent cue only while it actually
 * overflows, including on systems where overlay scrollbars disappear when idle. */
function ChipRow({ children }: { children: ReactNode }) {
  const { row, overflow, left, right } = useScrollEdges(children)
  return (
    <div>
      <div ref={row} className={styles.chips} data-focus-ring="self" role="group" aria-label={overflow ? 'Attributes, scroll horizontally for more' : 'Attributes'} tabIndex={overflow ? 0 : undefined}>
        {children}
      </div>
      <p className={styles.scrollCue} data-testid="attr-scroll-cue" aria-hidden="true" data-visible={overflow || undefined}>
        {left ? '← ' : ''}Scroll for more{right ? ' →' : ''}
      </p>
    </div>
  )
}
