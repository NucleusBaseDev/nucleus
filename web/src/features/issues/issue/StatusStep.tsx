import type { KeyboardEvent, ReactNode } from 'react'
import type { StatusJSON } from '../../../data/client'
import { buttonLook } from '../../../ui/buttonLook'
import { classes } from '../../../ui/classes'
import { ChevronDownIcon } from '../../../ui/icons'
import { StatusIcon } from '../../../ui/StatusIcon'
import statusStyles from '../../../ui/StatusIcon.module.css'
import { statusLook } from '../../../ui/statusLook'
import { StatusMenu } from '../../../ui/StatusMenu'
import { useCelebrating } from '../status'
import { openState, triggerProps, type AttributeFieldProps } from './attributeTrigger'
import { NextStepButton } from './NextStepButton'
import { nextStep } from './nextStep'
import styles from './StatusStep.module.css'

/** The key that moved the issue may still be held when the focus comes here: it opens nothing. */
const ignoreHeld = (e: KeyboardEvent) => { if (e.repeat && (e.key === 'Enter' || e.key === ' ')) e.preventDefault() }

/** The button that opens the project's statuses. `className` is its look, where it isn't an attribute's row. */
export function StatusPicker({ status, className, children, ...props }: AttributeFieldProps & { status: StatusJSON; className?: string; children: ReactNode }) {
  const { issue, project, choose } = props
  const celebrate = useCelebrating(issue.id)
  const trigger = triggerProps(props, 'status', 'S', status.name, { 'data-category': status.category, 'data-celebrate': celebrate ? '' : undefined })
  return (
    <StatusMenu
      statuses={project.statuses ?? []}
      current={issue.statusId}
      onChoose={choose.status}
      {...openState(props, 'status')}
      align="start"
      triggerProps={{ ...trigger, ...(className && { className }), onKeyDown: ignoreHeld }}
    >
      {children}
    </StatusMenu>
  )
}

/**
 * The status, which opens all of them, and one button for the next one
 * (DESIGN Issue view → Right column, Phone): a row of the side panel, or with
 * `overTitle` the phone's two buttons over the title. For who may change it. An
 * issue the server hasn't `confirmed` has no next step yet.
 */
export function StatusStep({ confirmed, overTitle = false, ...props }: AttributeFieldProps & { confirmed: boolean; overTitle?: boolean }) {
  const { issue, project, choose } = props
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  if (!status || !project.statuses) return null
  const step = confirmed ? nextStep(project.statuses, issue.statusId) : undefined
  return (
    <div className={overTitle ? styles.pair : styles.row} data-testid="status-step">
      <StatusPicker {...props} status={status} className={overTitle ? classes(buttonLook(), styles.half) : styles.status}>
        <span className={statusStyles.glyph}>
          <StatusIcon {...statusLook(status, project.statuses)} label={null} />
        </span>
        <span className={styles.name}>{status.name}</span>
        <span className={styles.chevron}><ChevronDownIcon size={14} /></span>
      </StatusPicker>
      {step && <NextStepButton issueId={issue.id} step={step} size={overTitle ? 'normal' : 'small'} className={overTitle ? styles.next : styles.nextInRow} onStep={choose.status} />}
    </div>
  )
}
