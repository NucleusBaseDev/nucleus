import { useState } from 'react'

/**
 * Whether a screen shows its field for something new. The phone has + in its
 * tab bar instead, but a field that holds text as the window gets that narrow
 * stays, with the focus and the caret, until the window is wide again or the
 * screen is left.
 */
export function useFieldStays(phone: boolean, typed: boolean) {
  const [wasPhone, setWasPhone] = useState(phone)
  const [stays, setStays] = useState(false)
  if (wasPhone !== phone) {
    setWasPhone(phone)
    setStays(phone && typed)
  }
  return !phone || stays
}
