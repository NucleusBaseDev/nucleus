/**
 * Every action with a shortcut or a place in the command palette (FR-54,
 * FR-55; EXPERIENCE Keyboard). Screens bind handlers to these ids while
 * mounted (useCommands); the palette offers the bound ones, the shortcut list
 * shows them all, grouped by screen, and key handling reads their keys.
 */

/** The screens the shortcut list groups by, in its order. */
export const GROUPS = ['Anywhere', 'Navigation', 'Issue list', 'Issue', 'Page and issue'] as const
export type CommandGroup = (typeof GROUPS)[number]

export type CommandDef = {
  title: string
  group: CommandGroup
  /** Single keys that run it ('c', '[', 'ArrowDown'), matched case-insensitively; they never fire while typing. */
  keys?: string[]
  /** A modified-key shortcut handled where it lives (⌘K, ⌘S), shown in the list only. `mod` is ⌘ on Apple platforms, Ctrl elsewhere. */
  chord?: string
  /** Offered in the palette while bound. */
  palette?: boolean
  /** Only once something is typed: one of many, which would crowd the list of commands. */
  whenTyped?: boolean
  /** Rests in edit mode, where the panels toggle by clicking only (FEN-25). */
  restsInEdit?: boolean
}

export const CATALOG = {
  'palette.open': { title: 'Open the command palette', group: 'Anywhere', chord: 'mod+k' },
  'shortcuts.show': { title: 'Show shortcuts', group: 'Anywhere', keys: ['?'], palette: true },
  'page.new': { title: 'New page', group: 'Anywhere', palette: true },
  'issue.new': { title: 'New issue', group: 'Anywhere', palette: true },
  'undo.keys': { title: 'Undo the last status change, move or trash', group: 'Anywhere', chord: 'mod+z' },
  'undo.last': { title: 'Undo last action', group: 'Anywhere', palette: true },
  'message.focus': { title: 'Go to the message, and back', group: 'Anywhere', chord: 'F6' },
  'theme.safe': { title: 'Toggle safe mode', group: 'Anywhere', chord: 'mod+shift+l', palette: true },
  'settings.open': { title: 'Open settings', group: 'Anywhere', palette: true },
  'nav.toggle': { title: 'Show or hide navigation', group: 'Navigation', keys: ['['], palette: true, restsInEdit: true },
  'side.toggle': { title: 'Show or hide side panel', group: 'Navigation', keys: [']'], palette: true, restsInEdit: true },
  'list.add': { title: 'Add an issue to this project', group: 'Issue list', keys: ['c'], palette: true },
  'list.next': { title: 'Next issue in the list', group: 'Issue list', keys: ['j', 'ArrowDown'] },
  'list.prev': { title: 'Previous issue in the list', group: 'Issue list', keys: ['k', 'ArrowUp'] },
  'list.expand': { title: 'Show the focused issue’s sub-issues', group: 'Issue list', keys: ['ArrowRight'] },
  'list.collapse': { title: 'Hide the focused issue’s sub-issues', group: 'Issue list', keys: ['ArrowLeft'] },
  'list.assignee': { title: 'Assign the focused issue', group: 'Issue list', keys: ['a'] },
  'list.labels': { title: 'Label the focused issue', group: 'Issue list', keys: ['l'] },
  'list.priority': { title: 'Set the focused issue’s priority', group: 'Issue list', keys: ['p'] },
  'issue.next': { title: 'Next issue', group: 'Issue', keys: ['j'], palette: true },
  'issue.prev': { title: 'Previous issue', group: 'Issue', keys: ['k'], palette: true },
  'issue.status': { title: 'Change status', group: 'Issue', keys: ['s'], palette: true },
  'issue.type': { title: 'Change type', group: 'Issue', keys: ['t'], palette: true },
  'issue.priority': { title: 'Change priority', group: 'Issue', keys: ['p'], palette: true },
  'issue.assignee': { title: 'Change assignee', group: 'Issue', keys: ['a'], palette: true },
  'issue.labels': { title: 'Change labels', group: 'Issue', keys: ['l'], palette: true },
  'issue.due': { title: 'Change due date', group: 'Issue', keys: ['d'], palette: true },
  'issue.comment': { title: 'Send a comment', group: 'Issue', chord: 'mod+enter' },
  'edit.enter': { title: 'Edit', group: 'Page and issue', keys: ['e'], palette: true },
  'item.copy': { title: 'Copy for agent', group: 'Page and issue', palette: true },
  'edit.leave': { title: 'Leave edit mode, or go back', group: 'Page and issue', chord: 'esc' },
  'version.save': { title: 'Save a version', group: 'Page and issue', chord: 'mod+s' },
} as const satisfies Record<string, CommandDef>

export type CommandId = keyof typeof CATALOG

export const IS_MAC = typeof navigator !== 'undefined' && /mac|iphone|ipad/i.test(navigator.platform || navigator.userAgent)

const KEY_NAMES: Record<string, string> = {
  mod: IS_MAC ? '⌘' : 'Ctrl',
  shift: IS_MAC ? '⇧' : 'Shift',
  enter: IS_MAC ? '↵' : 'Enter',
  esc: 'Esc',
  ArrowDown: '↓',
  ArrowUp: '↑',
  ArrowRight: '→',
  ArrowLeft: '←',
}

/** The key caps for a key or chord: 'mod+k' → ['⌘', 'K'] (Ctrl off Apple platforms). */
export function keyCaps(key: string): string[] {
  return key.split('+').map((k) => KEY_NAMES[k] ?? (k.length === 1 ? k.toUpperCase() : k))
}
