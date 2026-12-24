// The words for a project or issue command that the server refused.

/** UI copy for content refused because one HTML block is over the server's cap (doc.MaxHTMLBlockBytes). */
export const HTML_BLOCK_TOO_LARGE = 'An HTML block can hold up to 512 KB. Shorten it to save.'

/** UI copy for a refused issues command, keyed by code and reason (Conventions: Copy). */
export function issuesErrorCopy(err: { code: string; details?: Record<string, unknown> }): string {
  const reason = err.details?.reason
  switch (err.code) {
    case 'conflict':
      if (reason === 'prefix_taken') return 'That key prefix is already used in this organization.'
      return 'That change conflicts with the project.'
    case 'validation':
      if (reason === 'status') return 'That status isn’t one of this project’s.'
      if (reason === 'type') return 'That type isn’t one of this project’s.'
      if (reason === 'priority') return 'That priority isn’t valid.'
      if (reason === 'assignee') return 'That person isn’t a member of this project.'
      if (reason === 'label' || reason === 'labels') return 'That label isn’t one of this project’s.'
      if (reason === 'due_date') return 'Use a real date.'
      if (reason === 'cycle') return 'An issue can’t be the parent of itself or of an issue above it.'
      if (reason === 'parent_project') return 'The parent must be an issue of this project.'
      if (reason === 'sub_issues') return 'This issue has sub-issues: choose what happens to them.'
      if (reason === 'attribute_value') return attributeValueCopy(err.details?.type)
      if (reason === 'attribute') return 'That attribute no longer applies here.'
      if (reason === 'place') return 'That place isn’t there any more. Try again.'
      if (reason === 'prefix_invalid') return 'Use 2–10 letters A–Z and digits, starting with a letter.'
      if (typeof reason === 'string' && reason.startsWith('title_')) return 'Titles need 1–50 characters.'
      if (typeof reason === 'string' && reason.startsWith('name_')) return 'Names need 1–200 characters.'
      if (reason === 'content') return 'This description has content that can’t be saved.'
      return 'That change isn’t valid.'
    case 'not_found':
      if (reason === 'parent') return 'That parent issue isn’t there any more.'
      if (reason === 'place') return 'That place isn’t there any more. Try again.'
      return 'Not found or no access.'
    case 'forbidden':
      if (reason === 'sub_issues') return 'Some sub-issues were created by someone else: only an admin can trash them with it.'
      if (reason === 'created_by') return 'Someone else created this issue: only an admin can move it to the trash.'
      return 'You don’t have access to change this.'
    case 'too_large':
      if (reason === 'html_block') return HTML_BLOCK_TOO_LARGE
      return 'This description is too large to save.'
    default:
      return 'Couldn’t save. Try again.'
  }
}

/** UI copy for a custom attribute value of the type that the server refused. */
function attributeValueCopy(type: unknown): string {
  switch (type) {
    case 'number':
      return 'Use a number.'
    case 'select':
      return 'Choose one of its options.'
    case 'date':
      return 'Use a real date.'
    case 'user':
      return 'That person isn’t a member of this project.'
    default:
      return 'Use up to 500 characters.'
  }
}
