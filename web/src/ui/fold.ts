/** Text compared ignoring case and accents, like the page and issue filters. */
export const fold = (s: string) => s.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase()
