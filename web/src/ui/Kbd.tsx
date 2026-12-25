import type { ComponentPropsWithoutRef } from 'react'
import { classes } from './classes'
import styles from './Kbd.module.css'

/** A key cap: the key or keys of a shortcut. */
export function Kbd({ className, ...rest }: ComponentPropsWithoutRef<'kbd'>) {
  return <kbd className={classes(styles.kbd, className)} {...rest} />
}
