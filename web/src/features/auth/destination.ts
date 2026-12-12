/** Accept local destinations only; never redirect to a different origin. */
export function safeDestination(value: unknown): string | undefined {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//') || value.includes('\\') || [...value].some((c) => c.charCodeAt(0) < 32 || c.charCodeAt(0) === 127)) return undefined
  try {
    const url = new URL(value, 'https://nucleus.invalid')
    if (url.origin !== 'https://nucleus.invalid' || url.pathname === '/login' || url.pathname === '/setup') return undefined
    return url.pathname + url.search + url.hash
  } catch { return undefined }
}
