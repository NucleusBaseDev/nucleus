// Decorative editor glyphs (aria-hidden); controls carry their own names.

const base = {
  width: 15,
  height: 15,
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 1.8,
  strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const,
  'aria-hidden': true,
  focusable: false,
}

export function GripIcon() {
  return (
    <svg {...base} width={14} height={14} strokeWidth={2.2}>
      <circle cx="9" cy="6" r="1" />
      <circle cx="15" cy="6" r="1" />
      <circle cx="9" cy="12" r="1" />
      <circle cx="15" cy="12" r="1" />
      <circle cx="9" cy="18" r="1" />
      <circle cx="15" cy="18" r="1" />
    </svg>
  )
}

export function LinkIcon() {
  return (
    <svg {...base}>
      <path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1" />
      <path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1" />
    </svg>
  )
}

export function CodeIcon() {
  return (
    <svg {...base}>
      <path d="M9 8l-4 4 4 4M15 8l4 4-4 4" />
    </svg>
  )
}

export function HighlightIcon() {
  return (
    <svg {...base} strokeWidth={1.7}>
      <path d="M15 5l4 4-8 8H7v-4z" />
      <path d="M4 21h8" />
    </svg>
  )
}

export function CopyIcon() {
  return (
    <svg {...base} width={13} height={13} strokeWidth={1.6}>
      <rect x="8" y="8" width="12" height="12" rx="2.5" />
      <path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" />
    </svg>
  )
}

export function ChevronIcon() {
  return (
    <svg {...base} width={14} height={14} strokeWidth={2}>
      <path d="M9 6l6 6-6 6" />
    </svg>
  )
}

export function SparkIcon() {
  return (
    <svg {...base} width={16} height={16} strokeWidth={1.7}>
      <path d="M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8z" />
      <path d="M19 3v4M17 5h4" />
    </svg>
  )
}

export function PageIcon() {
  return (
    <svg {...base} width={13} height={13} strokeWidth={1.6}>
      <path d="M7 3h7l4 4v14H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z" />
      <path d="M14 3v4h4M9 12h6M9 16h4" />
    </svg>
  )
}

export function IssueIcon() {
  return (
    <svg {...base} width={13} height={13} strokeWidth={1.6}>
      <circle cx="12" cy="12" r="8" />
      <circle cx="12" cy="12" r="2.5" />
    </svg>
  )
}

export function FileIcon() {
  return (
    <svg {...base} width={15} height={15} strokeWidth={1.6}>
      <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
      <path d="M14 3v5h5" />
    </svg>
  )
}

export function PlayIcon() {
  return (
    <svg {...base} width={22} height={22} fill="currentColor" stroke="none">
      <path d="M8 5.5v13a1 1 0 0 0 1.5.86l10.5-6.5a1 1 0 0 0 0-1.72L9.5 4.64A1 1 0 0 0 8 5.5z" />
    </svg>
  )
}

export function ImageIcon() {
  return (
    <svg {...base} width={18} height={18} strokeWidth={1.6}>
      <rect x="3" y="4" width="18" height="16" rx="3" />
      <circle cx="9" cy="10" r="1.8" />
      <path d="M21 16l-5-5-9 9" />
    </svg>
  )
}

export function MoreIcon() {
  return (
    <svg {...base} width={14} height={14} strokeWidth={2.4}>
      <circle cx="6" cy="12" r="0.8" />
      <circle cx="12" cy="12" r="0.8" />
      <circle cx="18" cy="12" r="0.8" />
    </svg>
  )
}
