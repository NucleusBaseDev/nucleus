import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'

/** Whether a row overflows sideways, and on which sides more is hidden. It is measured again whenever `content`, what the row shows, changes. */
export function useScrollEdges(content: ReactNode) {
  const row = useRef<HTMLDivElement>(null)
  const [edges, setEdges] = useState({ overflow: false, left: false, right: false })
  useLayoutEffect(() => {
    const el = row.current!
    const measure = () => {
      const overflow = el.scrollWidth > el.clientWidth
      const next = { overflow, left: el.scrollLeft > 0.5, right: el.scrollWidth - el.clientWidth - el.scrollLeft > 0.5 }
      setEdges((old) => old.overflow === next.overflow && old.left === next.left && old.right === next.right ? old : next)
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    for (const child of el.children) observer.observe(child)
    el.addEventListener('scroll', measure, { passive: true })
    return () => { observer.disconnect(); el.removeEventListener('scroll', measure) }
  }, [content])
  return { row, ...edges }
}
