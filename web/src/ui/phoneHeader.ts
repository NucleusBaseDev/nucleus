import { createContext } from 'react'

/**
 * The phone's header row, for a screen that has its title there (EXPERIENCE,
 * phone): `back` takes the place of the menu button and `title` that of the
 * brand and the avatar, while something is in them (ui/AreaHeading.tsx). Both
 * are null until the frame is there. No header at all outside the phone's frame.
 */
export type PhoneHeader = { back: HTMLElement | null; title: HTMLElement | null }

export const PhoneHeaderContext = createContext<PhoneHeader | null>(null)
