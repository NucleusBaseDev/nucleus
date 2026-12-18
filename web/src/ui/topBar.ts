import { createContext, useContext } from 'react'

/**
 * The frame's top row (DESIGN components.top-bar): where the open screen puts
 * what it is (`start`), its buttons (`end`) and its side-panel toggle (`side`),
 * after the frame's navigation toggle, and a slim bar above the row across the
 * whole box (`banner`, DESIGN components.ai-banner). Null on the phone, where
 * screens draw their own rows.
 */
export type TopBar = { start: HTMLElement | null; end: HTMLElement | null; side: HTMLElement | null; banner: HTMLElement | null }

export const TopBarContext = createContext<TopBar | null>(null)

export const useTopBar = () => useContext(TopBarContext)
