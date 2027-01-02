import { createContext } from 'react'

/**
 * For what is in the phone's menu: closes it, gives the focus back to the
 * button that opened it, and then runs `then`, so that what opens next returns
 * the focus there. Null where the rail is no menu.
 */
export const PhoneMenuContext = createContext<((then: () => void) => void) | null>(null)

/**
 * The same for the rail while it is open over a tablet's content: closes it, puts
 * the focus on the button that shows it, and runs `then`. Null where the rail
 * stands beside the content, and in the phone's menu.
 */
export const LeaveRailContext = createContext<((then: () => void) => void) | null>(null)
