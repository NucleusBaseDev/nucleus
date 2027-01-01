/** A heading of an issue's description or a page. */
type Heading = { id: string; text: string }

/** On one line, without the characters that act instead of showing. */
const oneLine = (text: string) => text.replace(/[\s\p{Cc}]+/gu, ' ').trim()

const line = (name: string, link: string, heading?: Heading) =>
  heading ? `${oneLine(name)}, section "${oneLine(heading.text)}" (nucleus://${link}#${heading.id})` : `${oneLine(name)} (nucleus://${link})`

/**
 * What "Copy for agent" copies: the name for a person, and the link with the
 * ids the MCP tools take. An issue starts with its key, which they ask for. A
 * heading's id stays when the heading is renamed.
 */
export const issueLine = (issue: { id: string; key: string; title: string }, heading?: Heading) => line(`${issue.key}: ${issue.title}`, `issue/${issue.id}`, heading)
export const pageLine = (page: { id: string; name: string }, heading?: Heading) => line(page.name, `page/${page.id}`, heading)
