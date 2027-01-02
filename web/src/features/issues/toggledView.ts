import type { FilterKey, ListView } from '../../data/issueView'

/** The view with a filter's value turned on, or off where it is on. */
export function toggledView(view: ListView, key: FilterKey, value: string): ListView {
  const on = view[key].includes(value)
  return { ...view, [key]: on ? view[key].filter((x) => x !== value) : [...view[key], value] }
}
