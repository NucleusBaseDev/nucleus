import { createContext, useContext } from 'react'

// What the editor needs to resolve and insert inline references (story 8):
// the screens that host an editor supply it from the data layer, so the
// editor never fetches. Without it chips show their stored label and the
// link pickers are not offered.

export type LinkCategory = 'backlog' | 'unstarted' | 'started' | 'done'

/** A page as a chip or the page picker shows it. */
export type LinkPage = { id: string; name: string; path: string }
/** An issue as a chip or the issue picker shows it. */
export type LinkIssue = { id: string; key: string; title: string; category: LinkCategory; statusName: string; projectName: string }
export type LinkHeading = { id: string; level: number; text: string }

export type LinkTarget = { kind: 'page'; id: string; blockId?: string } | { kind: 'issue'; id: string }

/** What a picker or the suggestions insert. */
export type LinkPick =
  | { kind: 'page'; page: LinkPage }
  | { kind: 'section'; page: LinkPage; heading: LinkHeading }
  | { kind: 'issue'; issue: LinkIssue }

/** What typing [[ (pages) or @ (issues) suggests. */
export type LinkSuggestion = Exclude<LinkPick, { kind: 'section' }>
export type SuggestionKind = LinkSuggestion['kind']
/** Answers at once: the items matching what was typed, recently opened first; undefined while the titles load. */
export type FindSuggestions = (kind: SuggestionKind, query: string) => LinkSuggestion[] | undefined

export interface EditorLinks {
  /** Hook: one page for a chip; undefined while loading, null when missing or not accessible. */
  usePage(id: string): LinkPage | null | undefined
  /** Hook: one issue for a chip; undefined while loading, null when missing or not accessible. */
  useIssue(id: string): LinkIssue | null | undefined
  /** Hook: a heading of a page for a section chip; undefined while loading (or with no blockId), null when the heading is gone. */
  useHeading(pageId: string, blockId: string | undefined): LinkHeading | null | undefined
  /** Hook: pages matching a query (picker order); undefined while loading. */
  usePages(query: string): LinkPage[] | undefined
  /** Hook: issues matching a query, open first and done last; undefined while loading. */
  useIssues(query: string): LinkIssue[] | undefined
  /** Hook: finds the items to suggest while typing; a new function when the titles change. */
  useSuggestions(): FindSuggestions
  /** The headings of a page, for section links. */
  headings(pageId: string): Promise<LinkHeading[]>
  /** Opens a link target (a section link scrolls to its heading). */
  open(target: LinkTarget): void
}

export const EditorLinksContext = createContext<EditorLinks | null>(null)

export const useEditorLinks = () => useContext(EditorLinksContext)

/** Asks the editor to open the link picker at the selection (slash menu, toolbar). */
export const OPEN_LINK_PICKER = 'nucleus-open-link-picker'
export type OpenLinkPicker = { mode: 'page' | 'issue'; query?: string }

export function openLinkPicker(dom: HTMLElement, detail: OpenLinkPicker) {
  dom.dispatchEvent(new CustomEvent<OpenLinkPicker>(OPEN_LINK_PICKER, { detail }))
}
