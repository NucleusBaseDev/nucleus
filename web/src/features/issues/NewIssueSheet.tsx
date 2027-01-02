import { useRef, useState, type ComponentProps } from 'react'
import type { ProjectRow } from '../../data/issues'
import { useKbContext } from '../../data/kbContext'
import { ProjectPicker } from './ProjectPicker'
import { QuickAddSheet } from './project/QuickAddSheet'

/** New issue from + in the phone's tab bar, on any screen: the new-issue sheet with a project to change. */
export function NewIssueSheet({ projects, project, onPick, draft, onAdded, onClose, returnFocus }: {
  projects: ProjectRow[]
  /** The project the next issue goes in. It is kept outside the sheet, as the text is. */
  project: ProjectRow
  onPick: (projectId: string) => void
  /** The text typed so far: it is there when the sheet opens again. */
  draft: ComponentProps<typeof QuickAddSheet>['draft']
  onAdded: (issueId: string, title: string, project: ProjectRow) => void
  onClose: () => void
  returnFocus: () => void
}) {
  const { orgId, org } = useKbContext()
  const [picking, setPicking] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  return (
    <QuickAddSheet
      project={project}
      draft={draft}
      input={input}
      picker={
        <ProjectPicker orgId={orgId} projects={projects} workspaces={org.workspaces} selected={project} open={picking} onOpenChange={setPicking} onChoose={onPick} titleRef={input} />
      }
      onAdded={(id, title) => onAdded(id, title, project)}
      onClose={onClose}
      returnFocus={returnFocus}
    />
  )
}
