import type { MoreAction } from '../../ui/MoreMenu'
import type { Versioning } from '../history'

/** The menu's Save version. */
export const saveVersion = (v: Versioning, paused: boolean): MoreAction => ({ label: 'Save version', run: () => void v.save(), disabled: paused, testId: 'save-version' })
