import type { ComponentPropsWithoutRef, ReactNode } from 'react'
import { classes } from './classes'
import styles from './Kbd.module.css'

type KbdProps = ComponentPropsWithoutRef<'kbd'> & {
  /** The key or keys of the shortcut. */
  children?: ReactNode
  /** Added to the key cap's own class. */
  className?: string
}

/** A key cap: the key or keys of a shortcut. */
export function Kbd({ className, ...rest }: KbdProps) {
  return <kbd className={classes(styles.kbd, className)} {...rest} />
}
