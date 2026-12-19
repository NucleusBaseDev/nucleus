/** User-facing auth copy (EXPERIENCE Voice and Tone → Drafted copy), keyed by error. */
export const copy = {
  invalidCredentials: "That username and password don't match.",
  deactivated: 'This account is deactivated. Ask the person who runs this instance.',
  unreachable: "Nucleus can't be reached right now. Try again in a moment.",
  lockoutLead: 'Too many attempts. Try again in ',
  localDataLeft: 'Signed out, but this browser’s unsent edits could not be cleared. Clear this site’s data before anyone else uses this browser.',
  lockoutOver: 'You can sign in again.',
  tokenInvalid: "That setup token isn't valid. Check the server log for the current one.",
  tokenUsed: 'This setup token was already used.',
  mismatch: "The passwords don't match.",
  passwordShort: 'Use at least 12 characters.',
  passwordLong: 'Use 1,024 characters or fewer.',
  orgEmpty: 'Give your organization a name.',
  orgTaken: 'An organization with that name already exists.',
  orgLong: 'Use 80 characters or fewer.',
}

/** The countdown value: minutes, then seconds under 60 s. */
export function lockoutValue(seconds: number) {
  if (seconds >= 60) return `${Math.ceil(seconds / 60)} min`
  return `${seconds} ${seconds === 1 ? 'second' : 'seconds'}`
}

export const lockoutSentence = (seconds: number) => `${copy.lockoutLead}${lockoutValue(seconds)}.`
