// The words for a knowledge base command that the server refused.

import { HTML_BLOCK_TOO_LARGE } from './issueErrors'
import { MAX_PURPOSE } from './kbInput'

/** UI copy for a refused KB command, keyed by code and reason (Conventions: Copy). */
export function kbErrorCopy(err: { code: string; details?: Record<string, unknown> }): string {
  const reason = err.details?.reason
  switch (err.code) {
    case 'conflict':
      if (reason === 'name_taken') return 'That name is already used here.'
      if (reason === 'cycle') return 'A folder can’t move into itself or a folder inside it.'
      if (reason === 'home') return 'Home can’t be moved or renamed.'
      if (reason === 'tagged') return 'It already has a tag. Remove that tag first.'
      return 'That change conflicts with the knowledge base.'
    case 'validation':
      if (reason === 'name_control') return 'Names can’t contain line breaks or control characters.'
      if (reason === 'purpose_long') return `Purpose can be up to ${MAX_PURPOSE} characters.`
      if (reason === 'purpose_control') return 'Purpose is one line, without control characters.'
      if (typeof reason === 'string' && reason.startsWith('name_')) return 'Names need 1–50 characters and no “/”.'
      if (reason === 'content') return 'This page has content that can’t be saved.'
      if (reason === 'not_template') return 'That page is no longer a template.'
      if (reason === 'template_workspace') return 'Templates can only be used in their own workspace.'
      return 'That change isn’t valid.'
    case 'not_found':
      return 'Not found or no access.'
    case 'forbidden':
      return 'You don’t have access to change this.'
    case 'too_large':
      return reason === 'html_block' ? HTML_BLOCK_TOO_LARGE : 'This page is too large to save.'
    default:
      return 'Couldn’t save. Try again.'
  }
}
