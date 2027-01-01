import { Button } from '../../ui/Button'
import hint from '../../ui/hint.module.css'

/** In a settings screen whose data couldn't be read, though the user may see it. */
export function NotLoaded({ what, onRetry }: { what: string; onRetry: () => void }) {
  return (
    <div role="alert">
      <p className={hint.quietNote}>{what} couldn’t be loaded.</p>
      <Button onClick={onRetry}>
        Retry
      </Button>
    </div>
  )
}
