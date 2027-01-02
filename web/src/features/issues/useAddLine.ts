import { useState } from 'react'

/** The places of the line of add buttons, which each section fills itself while it has nothing to show. */
export function useAddLine() {
  const [sub, setSub] = useState<HTMLElement | null>(null)
  const [issue, setIssue] = useState<HTMLElement | null>(null)
  const [page, setPage] = useState<HTMLElement | null>(null)
  return { sub, issue, page, setSub, setIssue, setPage }
}
