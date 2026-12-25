// Password managers draw buttons on sign-in fields, each in its own way. They
// are found by where they sit, not by whose they are: something React did not
// render, over the end of a field, that neither crosses the field nor reaches
// below it. What is marked stays hidden (ui/base.css), after sign-in too,
// until it is seen to cross a field or reach below one: then it holds a list,
// which stays. Filling is untouched.

const MARK = 'data-field-overlay'
// Where the end of a field is probed: from the input's right edge (the first
// past it, over the reveal button), at these parts of its height.
const INSETS = [-24, 6, 18, 30, 44, 60]
const HEIGHTS = [0.25, 0.5, 0.75]
// How far under a field a list shows: clear of the next field's own icons.
const BELOW = 14

const rendered = (el: Element) => Object.keys(el).some((key) => key.startsWith('__react'))
const page = (el: Element) => el === document.body || el === document.documentElement

/** Not the page, not the app's, and not something put around one of its fields. */
const added = (el: Element) => !page(el) && !rendered(el) && !el.querySelector('input')

/** The whole of what was added around `el`, or null when there is nothing of that kind to hide. */
function addition(el: Element): Element | null {
  if (!added(el)) return null
  let whole = el
  while (whole.parentElement && added(whole.parentElement)) whole = whole.parentElement
  return whole
}

const reaches = (el: Element, x: number, y: number) => document.elementsFromPoint(x, y).some((hit) => el.contains(hit))

/** Whether `el` shows across the field or under it, as a list to pick from does. */
const lists = (el: Element, r: DOMRect) =>
  reaches(el, r.left + 8, r.top + r.height / 2) || INSETS.some((inset) => reaches(el, r.right - Math.max(inset, 6), r.bottom + BELOW))

export function hideFieldOverlays() {
  if (!document.elementsFromPoint) return
  const fields = [...document.querySelectorAll('[data-auth-input] input')].map((input) => ({ input, r: input.getBoundingClientRect() })).filter(({ r }) => r.width)
  if (!fields.length) return
  // A list opened under one field may lie over the next: it is asked of every field.
  const isList = (el: Element) => fields.some(({ r }) => lists(el, r))
  // What was hidden is looked at again, in case it has opened a list since. Nothing is painted in between.
  for (const el of document.querySelectorAll(`[${MARK}]`)) {
    el.removeAttribute(MARK)
    if (!isList(el)) el.setAttribute(MARK, '')
  }
  for (const { input, r } of fields) {
    for (const inset of INSETS) {
      for (const height of HEIGHTS) {
        for (const hit of document.elementsFromPoint(r.right - inset, r.top + r.height * height)) {
          // What lies behind the input covers nothing.
          if (hit === input) break
          const drawn = addition(hit)
          if (drawn && !isList(drawn)) drawn.setAttribute(MARK, '')
        }
      }
    }
  }
}

function watch(): () => void {
  let frame = 0
  const soon = () => {
    frame ||= requestAnimationFrame(() => {
      frame = 0
      hideFieldOverlays()
    })
  }
  const observer = new MutationObserver(soon)
  observer.observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ['style', 'class'] })
  // A manager may draw inside a shadow tree of its own, which no observer here sees.
  const timer = setInterval(hideFieldOverlays, 400)
  soon()
  return () => {
    observer.disconnect()
    clearInterval(timer)
    cancelAnimationFrame(frame)
  }
}

let watchers = 0
let stop: (() => void) | undefined

/** Keeps the fields clear while any is on screen; one watch serves them all. */
export function watchFieldOverlays(): () => void {
  if (!watchers++) stop = watch()
  return () => {
    if (!--watchers) stop?.()
  }
}
