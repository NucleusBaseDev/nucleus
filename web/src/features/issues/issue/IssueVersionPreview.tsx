import { assigneeName, personName } from '../../../data/issuePeople'
import type { IssueRef, IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import type { Doc } from '../../../editor/schema/model'
import { DateText } from '../../../ui/DateText'
import { VersionPreview, type Versioning } from '../../history'

/** The chosen version of the issue against its current state, with the ids in both read as names. */
export function IssueVersionPreview({ orgId, issue, project, server, description, v }: {
  orgId: string
  issue: IssueRow
  project: ProjectRow
  server?: IssueRef
  description: Doc
  v: Versioning
}) {
  const issues = useIssues()
  return (
    <VersionPreview
      orgId={orgId}
      kind="issue"
      itemId={issue.id}
      v={v}
      current={{
        name: issue.title,
        tree: description,
        attributes: {
          title: issue.title, statusId: issue.statusId, typeId: issue.typeId, priority: issue.priority,
          assigneeId: issue.assigneeId ?? '', labelIds: issue.labelIds ?? [], dueDate: issue.dueDate ?? '', parentId: issue.parentId ?? '',
          // Custom values by attribute id, as versions keep them.
          custom: Object.fromEntries((project.attributes ?? []).filter((d) => issue.custom?.[d.name] !== undefined).map((d) => [d.id, issue.custom?.[d.name]])),
        },
      }}
      names={{
        status: (id) => project.statuses?.find((s) => s.id === id),
        type: (id) => project.types?.find((t) => t.id === id)?.name,
        assignee: (id) => personName(project, id) ?? (id === issue.assigneeId ? assigneeName(issue, project) : undefined),
        label: (id) => project.labels?.find((l) => l.id === id)?.name,
        attribute: (id) => project.attributes?.find((d) => d.id === id)?.name,
        attributeValue: (id, value) => {
          const d = project.attributes?.find((x) => x.id === id)
          if (d?.type === 'user') return personName(project, value) ?? 'Former member'
          if (d?.type === 'date' && typeof value === 'string') return <DateText date={value} exact />
          return String(value)
        },
        parent: (id) => {
          const r = issues.issue(orgId, id)
          if (r?.key) return `${r.key} ${r.title}`
          return server?.parent?.id === id ? `${server.parent.key} ${server.parent.title}` : undefined
        },
      }}
    />
  )
}
