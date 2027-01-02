import { TABLET, useMedia } from './breakpoints'

/** True from 600 to 1,024 CSS px, where the rail and the right column open over the content (EXPERIENCE Responsive). */
export const useIsTablet = () => useMedia(TABLET)
