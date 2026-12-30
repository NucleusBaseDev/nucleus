import button from '../../ui/button.module.css'
import srOnly from '../../ui/srOnly.module.css'
import { classes } from '../../ui/classes'
import styles from './FileButton.module.css'

/** An image file input drawn as the app's ghost button. The native input stays, unseen, for keyboards and screen readers. */
export function FileButton({ label, disabled, onChoose }: {
  /** What the image is, for its accessible name: "Logo". */
  label: string
  disabled?: boolean
  onChoose: (file: File) => void
}) {
  return (
    <label className={classes(button.ghostButton, styles.fileButton)} data-focus-ring="within">
      Choose image
      <input
        className={srOnly.srOnly}
        type="file"
        accept="image/png,image/jpeg,image/webp,image/gif,image/avif"
        aria-label={`${label}: choose image`}
        data-focus-ring="none"
        disabled={disabled}
        onChange={(e) => {
          const file = e.target.files?.[0]
          // The same file can be chosen again.
          e.target.value = ''
          if (file) onChoose(file)
        }}
      />
    </label>
  )
}
