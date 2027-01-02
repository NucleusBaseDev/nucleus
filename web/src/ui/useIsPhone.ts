import { PHONE, useMedia } from './breakpoints'

/** True below 600 CSS px, where the phone layout applies (EXPERIENCE Responsive). */
export const useIsPhone = () => useMedia(PHONE)
