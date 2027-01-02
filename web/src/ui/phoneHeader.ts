import { createContext } from 'react'

/**
 * The phone's one header row (DESIGN components.phone-header): `back` takes the
 * place of the Menu button while something is in it, `title` says where the
 * user is, and `actions` holds the screen's buttons. Screens don't fill it
 * themselves: ui/ScreenHeader.tsx, ui/ItemHeader.tsx and ui/AreaHeading.tsx do.
 * The places are null until the frame is there. No header at all outside the
 * phone's frame.
 */
export type PhoneHeader = { back: HTMLElement | null; title: HTMLElement | null; actions: HTMLElement | null }

export const PhoneHeaderContext = createContext<PhoneHeader | null>(null)
