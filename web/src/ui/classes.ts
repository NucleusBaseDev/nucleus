/** The class names that apply, as one className. */
export const classes = (...names: (string | false | undefined)[]) => names.filter(Boolean).join(' ')
