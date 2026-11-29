import { useLayoutEffect, useRef, useState, type ChangeEvent, type CompositionEvent } from 'react'
import { capEdit, LIMIT_COPY, type NameKind } from '../data/names'
import { announce } from './announce'

type Field = HTMLInputElement | HTMLTextAreaElement

const asTyped = (v: string) => v

/**
 * The shared behavior of a name or title field (EXPERIENCE Name fields): it
 * never holds more than the server accepts. Typing past the cap is refused, a
 * paste inserts what fits, and the attempt is shown (`problem`) and announced
 * until characters are removed. While an input method composes, the field is
 * left alone; the cap applies when the composition ends. Spread `props` on a
 * controlled input or textarea.
 */
export function useCappedField(kind: NameKind, value: string, onValue: (v: string) => void, clean: (v: string) => string = asTyped) {
  const [problem, setProblem] = useState<string | null>(null)
  // The last value the field accepted, and the one a running composition started from.
  const accepted = useRef(value)
  const composing = useRef<string | null>(null)
  useLayoutEffect(() => {
    if (composing.current === null) accepted.current = value
  }, [value])

  const settle = (el: Field, prev: string) => {
    const next = clean(el.value)
    const r = capEdit(prev, next, el.selectionEnd ?? next.length)
    if (el.value !== r.value) {
      el.value = r.value
      el.setSelectionRange(r.caret, r.caret)
    }
    accepted.current = r.value
    onValue(r.value)
    if (r.refused) {
      setProblem(LIMIT_COPY[kind])
      announce(LIMIT_COPY[kind], 'assertive')
    } else if (r.value.length < prev.length) setProblem(null)
  }

  return {
    problem,
    clear: () => setProblem(null),
    props: {
      value,
      onChange: (e: ChangeEvent<Field>) => {
        if (composing.current === null) settle(e.currentTarget, accepted.current)
        else onValue(e.currentTarget.value)
      },
      onCompositionStart: () => {
        composing.current = accepted.current
      },
      onCompositionEnd: (e: CompositionEvent<Field>) => {
        const prev = composing.current
        composing.current = null
        if (prev !== null) settle(e.currentTarget, prev)
      },
    },
  }
}
