import { classes } from './classes'
import button from './button.module.css'

/** main: the one main action of a screen area. quiet: inside text and rows. delete: trash, delete, revoke. normal: everything else. */
export type ButtonKind = 'main' | 'normal' | 'quiet' | 'delete'
/** 36px, or 28px in rows, bars and notices. Both are 44px on the phone, on a tablet and on touch. */
export type ButtonSize = 'normal' | 'small'

const KINDS: Record<ButtonKind, string | false> = { main: button.main, normal: false, quiet: button.quiet, delete: button.delete }

/** The look of a button for an element that isn't one: a link, or the label of a file input. */
export const buttonLook = (kind: ButtonKind = 'normal', size: ButtonSize = 'normal') =>
  classes(button.button, KINDS[kind], size === 'small' && button.small)

/** The look of an icon button for a link. Give the link a name. */
export const iconButtonLook = (size: ButtonSize = 'normal') => classes(button.iconButton, size === 'small' && button.small)
