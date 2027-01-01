/**
 * Accessibility problems that don't fail accessibility.spec.ts: an axe rule on
 * known elements of some screens, and the issue that tracks it. The list may
 * only get shorter: an entry that a screen no longer needs fails that screen's
 * test, so take it out with the fix. Don't add an entry without an issue.
 */
export type KnownProblem = {
  issue: string
  /** The screens that have the problem, by their name in the spec. */
  screens: string[]
  /** Only in this project, where the other one doesn't have it. */
  project?: 'desktop' | 'phone-touch'
  /** The axe rule. */
  rule: string
  /** Matches the elements with the problem. */
  element: string
}

const NAME = 'label-content-name-mismatch'
/** The screens beside the left rail; on a phone it is a closed sheet. */
const BESIDE_RAIL = ['Today', 'List', 'Board', 'Issue', 'Page, reading', 'Page, editing', 'Link suggestions', 'Search', 'Activity', 'Workspace settings', 'Project settings']

export const KNOWN: KnownProblem[] = [
  { issue: 'FEN-333', rule: NAME, project: 'desktop', screens: BESIDE_RAIL, element: '[data-testid="context-row"]' },
  { issue: 'FEN-333', rule: NAME, project: 'desktop', screens: BESIDE_RAIL, element: '[data-testid="nav-today"]' },
  { issue: 'FEN-333', rule: NAME, project: 'desktop', screens: BESIDE_RAIL, element: '[data-testid="project-list"] a' },
  { issue: 'FEN-333', rule: NAME, screens: ['Today'], element: '[aria-label$=", change project"]' },
  { issue: 'FEN-333', rule: NAME, screens: ['Issue'], element: '[data-testid^="issue-"][aria-label*=", change "]' },
  { issue: 'FEN-333', rule: NAME, screens: ['Workspace settings', 'Project settings'], element: '[data-testid^="settings-level-"]' },
  { issue: 'FEN-334', rule: 'target-size', screens: ['Page, editing'], element: 'li[data-type="taskItem"] > label > input' },
  { issue: 'FEN-334', rule: 'target-size', screens: ['Page, editing'], element: '[aria-label^="Code language: "]' },
  // Radix hides the page behind an open menu and marks it so, but its button stays
  // focusable. The menu keeps the focus, so nobody reaches it (web/.storybook/a11yExceptions.ts).
  { issue: 'FEN-240', rule: 'aria-hidden-focus', screens: ['Menu'], element: '[data-aria-hidden]' },
  { issue: 'FEN-240', rule: 'aria-hidden-focus', screens: ['Sheet'], project: 'desktop', element: '[data-aria-hidden]' },
]
