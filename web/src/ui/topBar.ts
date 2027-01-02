import { createContext, useContext } from 'react'

/**
 * The top strip of the content box (DESIGN components.top-strip): where the
 * open screen puts what it is (`start`), its buttons (`end`) and its side-panel
 * toggle (`side`), after the frame's navigation toggle and tile, and a slim bar
 * above the strip across the whole box (`banner`, DESIGN components.ai-banner).
 * Screens don't fill it themselves: ui/ScreenHeader.tsx does for a screen with
 * a title, ui/ItemHeader.tsx for an issue or page. Null on the phone, where
 * both fill the header row instead (ui/phoneHeader.ts).
 */
export type TopBar = { start: HTMLElement | null; end: HTMLElement | null; side: HTMLElement | null; banner: HTMLElement | null }

export const TopBarContext = createContext<TopBar | null>(null)

export const useTopBar = () => useContext(TopBarContext)
