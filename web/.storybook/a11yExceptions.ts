/**
 * Accessibility problems that don't fail a story: an axe rule, the elements it
 * still checks, and the issue that tracks the problem. Prefer a selector that
 * leaves out only the known elements to one that turns a rule off. Don't add an
 * entry without an issue.
 */
export const A11Y_EXCEPTIONS = [
  {
    issue: 'FEN-240',
    // Radix hides the page behind an open menu with aria-hidden, which it marks
    // with data-aria-hidden, and leaves the menu's button focusable. The menu
    // keeps the focus, so nobody reaches the button; axe knows this pattern only
    // for dialogs.
    id: 'aria-hidden-focus',
    selector: '[aria-hidden="true"]:not([data-aria-hidden])',
  },
]
