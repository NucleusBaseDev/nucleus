import type { IssueRow, ProjectRow } from './issueRows'

/** A name as it is written for someone whose account is deactivated. */
const deactivated = (name: string) => `${name} (deactivated)`

/** The username of a person with a role on the project, marked when their account is deactivated; undefined for anyone else. */
export function personName(project: ProjectRow, userId: unknown): string | undefined {
  const member = project.members?.find((m) => m.userId === userId)
  if (member) return member.username
  const gone = project.deactivatedMembers?.find((m) => m.userId === userId)
  return gone && deactivated(gone.username)
}

/** Whether the issue is assigned to someone whose account is deactivated. */
export const assigneeDeactivated = (issue: IssueRow, project: ProjectRow): boolean =>
  !!issue.assigneeDeactivated || !!project.deactivatedMembers?.some((m) => m.userId === issue.assigneeId)

/** The assignee's name ('' for no one): as the project has it, else as the server last named them (someone who left). */
export function assigneeName(issue: IssueRow, project: ProjectRow): string {
  if (!issue.assigneeId) return ''
  const left = issue.assigneeName ?? 'Someone'
  return personName(project, issue.assigneeId) ?? (issue.assigneeDeactivated ? deactivated(left) : left)
}
