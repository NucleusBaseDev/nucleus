import { useNavigate } from '@tanstack/react-router'
import { createPortal } from 'react-dom'
import { DropdownMenu } from 'radix-ui'
import { useEffect, useId, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent, type PointerEvent as ReactPointerEvent } from 'react'
import type { Tag } from '../../data/client'
import { nameProblem, type FolderRow, type PageMetaRow } from '../../data/kb'
import { useCan } from '../../data/access'
import { useKb, useKbVersion, type TreeModel, type TreeNode } from '../../data/kbHooks'
import { announce } from '../../ui/announce'
import { useCappedField } from '../../ui/useCappedField'
import { popoverOpen } from '../../ui/shortcuts'
import { CheckIcon, ChevronDownIcon, ChevronRightIcon, FolderIcon, FolderOpenIcon, MoreIcon, PageIcon } from '../../ui/icons'
import { useKbActions, useKbContext } from './context'
import { MoveDialog } from './MoveDialog'
import { PurposeDialog } from './PurposeDialog'
import { TagBadge } from './TagBadge'
import { TemplatePicker } from './TemplatePicker'
import { expand, toggle, updateTreeUi, useTreeUi } from './treeUi'

type Row = TreeNode & { expanded: boolean; pos: number; size: number }

/** Visible rows, depth-first: folders open in `expanded` show their children. */
function visibleRows(model: TreeModel, expanded: ReadonlySet<string>): Row[] {
  const out: Row[] = []
  const seen = new Set<string>()
  const walk = (folderId: string) => {
    const kids = model.children(folderId)
    kids.forEach((n, i) => {
      if (seen.has(n.id)) return
      seen.add(n.id)
      const open = n.kind === 'folder' && expanded.has(n.id)
      out.push({ ...n, expanded: open, pos: i + 1, size: kids.length })
      if (open) walk(n.id)
    })
  }
  walk(model.homeId)
  return out
}

type Drop = { folderId: string; top: number; left: number }
// kb.css: root rows sit one step in from the Knowledge header's chevron
// (TREE_BASE from the tree's edge), and each level indents by the same step.
const INDENT = 16
const TREE_BASE = 10
/** Where a row of this depth starts. */
const indentOf = (depth: number) => TREE_BASE + (depth + 1) * INDENT

/**
 * The KB tree (EXPERIENCE KB tree, DESIGN components.kb-tree): folders
 * first then pages, alphabetical; several folders open at once; the open
 * page in accent text and icon, its folder by an accent open-folder icon,
 * and no row ever filled. One tab stop with roving focus: arrows, Enter,
 * Home/End, type-ahead, F2 to rename, Shift+F10 for the "⋯" menu. Drag
 * (mouse) shows a drop line; "Move to…" is the keyboard and touch route.
 * Tagged items carry a badge (a lock for Non-AI), quieter when the tag comes
 * from a folder above; the menu tags untagged items, removes a tag and sets
 * a folder's purpose. A template page carries a "Template" badge and its
 * menu toggles "Use as template"; a folder's "New page" offers the
 * workspace's templates when there are any (FR-36).
 */
export function KbTree({ model, activePageId }: { model: TreeModel; activePageId?: string }) {
  const { orgId, ws } = useKbContext()
  const kb = useKb()
  useKbVersion()
  const ui = useTreeUi(orgId)
  const actions = useKbActions(model)
  // Read-only: no menu, rename, drag or create in the tree (FR-10).
  const canEdit = useCan(orgId, { workspaceId: ws.id, kbId: ws.kbId })
  const navigate = useNavigate()
  const rows = useMemo(() => visibleRows(model, ui.expanded), [model, ui.expanded])
  const host = useRef<HTMLDivElement>(null)
  const [pageTip, setPageTip] = useState<{ id: string; name: string; left: number; top: number } | null>(null)
  const pageTipTriggers = useRef<{ focus: HTMLElement | null; pointer: HTMLElement | null; preferred: 'focus' | 'pointer'; tip: boolean; dismissed: string | null }>({ focus: null, pointer: null, preferred: 'focus', tip: false, dismissed: null })
  const pageTipTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const refreshPageTip = () => {
    clearTimeout(pageTipTimer.current)
    const triggers = pageTipTriggers.current
    const focused = host.current?.contains(document.activeElement) ? document.activeElement as HTMLElement : null
    const eligible = (item: HTMLElement | null) => {
      if (!item?.isConnected) return false
      if (item.dataset.kind === 'folder') return true
      const name = item.dataset.kind === 'page' ? item.querySelector<HTMLElement>('.tree-name') : null
      return !!name && name.scrollWidth > name.clientWidth
    }
    const tipId = document.querySelector<HTMLElement>('.tree-tooltip')?.dataset.pageId
    if (triggers.tip && !(triggers.preferred === 'focus' && eligible(focused) && focused?.dataset.id !== tipId)) return
    if (triggers.dismissed && triggers.pointer?.dataset.id !== triggers.dismissed && focused?.dataset.id !== triggers.dismissed) triggers.dismissed = null
    const candidates = triggers.preferred === 'focus' ? [focused, triggers.pointer] : [triggers.pointer, focused]
    const el = candidates.find(eligible)
    if (!el) {
      triggers.dismissed = null
      pageTipTimer.current = setTimeout(() => setPageTip(null), 150)
      return
    }
    const id = el.dataset.id!
    if (triggers.dismissed === id) { setPageTip(null); return }
    const name = el.getAttribute('aria-label')!
    const rect = el.getBoundingClientRect()
    pageTipTimer.current = setTimeout(() => setPageTip({ id, name, left: Math.max(8, Math.min(rect.right + 8, window.innerWidth - 248)), top: Math.max(8, Math.min(rect.top, window.innerHeight - 100)) }), 300)
  }
  useEffect(() => {
    const dismiss = (e: globalThis.KeyboardEvent) => {
      const tip = document.querySelector<HTMLElement>('.tree-tooltip')
      if (e.key !== 'Escape' || e.isComposing || e.metaKey || e.ctrlKey || e.altKey || !tip || (e.target instanceof HTMLInputElement && e.target.closest('[data-tree-row]')) || popoverOpen(e.target) || document.querySelector('[role="listbox"]')) return
      e.preventDefault()
      e.stopPropagation()
      const triggers = pageTipTriggers.current
      triggers.dismissed = tip.dataset.pageId ?? null
      triggers.tip = false
      clearTimeout(pageTipTimer.current)
      setPageTip(null)
    }
    const hide = () => { clearTimeout(pageTipTimer.current); pageTipTriggers.current.tip = false; setPageTip(null); refreshPageTip() }
    window.addEventListener('keydown', dismiss, true)
    window.addEventListener('scroll', hide, true)
    window.addEventListener('resize', hide)
    return () => { clearTimeout(pageTipTimer.current); window.removeEventListener('keydown', dismiss, true); window.removeEventListener('scroll', hide, true); window.removeEventListener('resize', hide) }
  }, [])
  useEffect(() => {
    if (pageTipTriggers.current.pointer && !pageTipTriggers.current.pointer.isConnected) pageTipTriggers.current.pointer = null
    const tipId = document.querySelector<HTMLElement>('.tree-tooltip')?.dataset.pageId
    if (tipId && !rows.some((row) => row.id === tipId)) {
      pageTipTriggers.current.tip = false
      pageTipTimer.current = setTimeout(() => { setPageTip(null); refreshPageTip() }, 0)
      return
    }
    refreshPageTip()
  }, [rows])
  const [menuFor, setMenuFor] = useState<string | null>(null)
  const [moving, setMoving] = useState<TreeNode | null>(null)
  const [describing, setDescribing] = useState<TreeNode | null>(null)
  const [picking, setPicking] = useState<TreeNode | null>(null)
  const badgeId = useId()
  const [errors, setErrors] = useState<Record<string, string>>({})
  const afterMenu = useRef<(() => void) | null>(null)
  const typed = useRef({ text: '', at: 0 })

  const activePage = activePageId ? model.pages.get(activePageId) : undefined
  const currentFolder = activePage && activePage.folderId !== model.homeId ? activePage.folderId : undefined

  // Opening a page (or moving it) opens the folders above it, once.
  const revealed = useRef('')
  useEffect(() => {
    if (!activePage) return
    const chain: string[] = []
    const seen = new Set<string>()
    for (let f = model.folders.get(activePage.folderId); f && f.parentId && !seen.has(f.id); f = model.folders.get(f.parentId)) {
      seen.add(f.id)
      chain.push(f.id)
    }
    // Re-revealed when the page or any folder above it moves.
    const key = `${activePage.id}:${chain.join('/')}`
    if (revealed.current === key) return
    revealed.current = key
    if (chain.length) expand(orgId, ...chain)
  }, [activePage, model, orgId])

  // Refused changes show under their row and are announced.
  useEffect(
    () =>
      kb.onEvent((e) => {
        // Home is no row: the rail shows its refusals, under its purpose.
        if (e.kind !== 'rejected' || e.orgId !== orgId || e.id === model.homeId) return
        const msg = e.create ? `Couldn’t save ${e.name}. ${e.message}` : e.message
        setErrors((x) => ({ ...x, [e.id]: msg }))
        announce(msg, 'assertive')
      }),
    [kb, orgId, model.homeId],
  )

  const focusId = ui.focus && rows.some((r) => r.id === ui.focus) ? ui.focus : (rows.find((r) => r.id === activePageId)?.id ?? rows[0]?.id)
  const rowEl = (id: string) => host.current?.querySelector<HTMLElement>(`[data-tree-row][data-id="${CSS.escape(id)}"]`)
  const focusRow = (id: string | undefined) => {
    if (!id) return
    updateTreeUi(orgId, () => ({ focus: id }))
    requestAnimationFrame(() => rowEl(id)?.focus())
  }

  const open = (r: TreeNode) => {
    if (r.kind === 'page') void navigate({ to: '/o/$orgId/page/$pageId', params: { orgId, pageId: r.id } })
    else toggle(orgId, r.id)
  }

  const clearError = (id: string) => setErrors((x) => (x[id] ? Object.fromEntries(Object.entries(x).filter(([k]) => k !== id)) : x))

  const startRename = (id: string) => {
    if (!canEdit) return
    clearError(id)
    updateTreeUi(orgId, () => ({ renaming: id, focus: id }))
  }

  const commitRename = (r: TreeNode, value: string, refocus: boolean) => {
    updateTreeUi(orgId, () => ({ renaming: null }))
    clearError(r.id)
    const name = value.trim()
    if (name !== r.name) {
      const problem = nameProblem(name)
      if (problem) {
        setErrors((x) => ({ ...x, [r.id]: problem }))
        announce(problem, 'assertive')
      } else if (r.kind === 'folder') kb.renameFolder(orgId, r.id, name)
      else kb.renamePage(orgId, r.id, name)
    }
    if (refocus) focusRow(r.id)
  }

  // The menu's tag items: an item with its own tag can only lose it; an
  // untagged one (an inherited tag included) can be given one.
  const tagItems = (r: TreeNode, own: Tag | undefined): Item[] => {
    const set = (tag: 'ai' | 'non_ai') => () => {
      clearError(r.id)
      kb.setTag(orgId, r.kind, r.id, tag)
      announce(`Marked ${r.name} as ${tag === 'ai' ? 'AI' : 'Non-AI'}`)
    }
    if (!own) {
      return [
        { label: 'Mark AI', run: act(r, set('ai')) },
        { label: 'Mark Non-AI', run: act(r, set('non_ai')) },
      ]
    }
    return [
      {
        label: 'Remove tag',
        run: act(r, () => {
          clearError(r.id)
          kb.removeTag(orgId, r.kind, r.id)
          announce(`Removed the tag from ${r.name}`)
        }),
      },
    ]
  }
  const templateItem = (r: TreeNode, on: boolean): Item => ({
    label: 'Use as template',
    checked: on,
    run: act(r, () => {
      clearError(r.id)
      kb.setPageTemplate(orgId, r.id, !on)
      announce(on ? `${r.name} is no longer a template` : `${r.name} is now a template`)
    }),
  })
  // "New page" in a folder: the picker when the workspace has templates.
  const newPageIn = (r: TreeNode) => () => {
    if (actions.templates().length) setPicking(r)
    else actions.newPage(r.id)
  }
  // A menu action that stays on the row gives it focus back.
  const act = (r: TreeNode, fn: () => void) => () => {
    fn()
    focusRow(r.id)
  }

  // ---- keyboard ---------------------------------------------------------------

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if ((e.target as HTMLElement).closest('input, button')) return
    const i = rows.findIndex((r) => r.id === focusId)
    const r = rows[i]
    if (!r) return
    const go = (j: number) => {
      e.preventDefault()
      focusRow(rows[Math.max(0, Math.min(rows.length - 1, j))]?.id)
    }
    switch (e.key) {
      case 'ArrowDown':
        return go(i + 1)
      case 'ArrowUp':
        return go(i - 1)
      case 'Home':
        return go(0)
      case 'End':
        return go(rows.length - 1)
      case 'ArrowRight':
        e.preventDefault()
        if (r.kind !== 'folder') return
        if (!r.expanded) toggle(orgId, r.id)
        else if (rows[i + 1]?.parentId === r.id) focusRow(rows[i + 1].id)
        return
      case 'ArrowLeft':
        e.preventDefault()
        if (r.kind === 'folder' && r.expanded) toggle(orgId, r.id)
        else if (r.parentId !== model.homeId) focusRow(r.parentId)
        return
      case 'Enter':
        e.preventDefault()
        return open(r)
      case 'F2':
        e.preventDefault()
        return startRename(r.id)
      case 'F10':
        if (e.shiftKey && canEdit) {
          e.preventDefault()
          setMenuFor(r.id)
        }
        return
    }
    // Type-ahead: the next row whose name starts with what was typed. The tree takes every
    // such key, matched or not: none reaches the screen's single-key shortcuts.
    if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey && e.key !== ' ') {
      e.preventDefault()
      const t = typed.current
      const now = Date.now()
      t.text = now - t.at > 700 ? e.key : t.text + e.key
      t.at = now
      const q = t.text.toLowerCase()
      const from = t.text.length === 1 ? i + 1 : i
      for (let k = 0; k < rows.length; k++) {
        const cand = rows[(from + k) % rows.length]
        if (cand.name.toLowerCase().startsWith(q)) {
          focusRow(cand.id)
          return
        }
      }
    }
  }

  // ---- drag (mouse) -----------------------------------------------------------

  const drag = useRef<{ node: TreeNode; x: number; y: number; active: boolean } | null>(null)
  const [dragging, setDragging] = useState<string | null>(null)
  const [drop, setDrop] = useState<Drop | null>(null)
  const suppressClick = useRef(false)

  const onPointerDown = (e: ReactPointerEvent, node: TreeNode) => {
    if (!canEdit || e.pointerType !== 'mouse' || e.button !== 0 || ui.renaming) return
    if ((e.target as HTMLElement).closest('button, input')) return
    drag.current = { node, x: e.clientX, y: e.clientY, active: false }
  }

  useEffect(() => {
    const target = (x: number, y: number, d: TreeNode): Drop | null => {
      const box = host.current?.getBoundingClientRect()
      if (!box || x < box.left || x > box.right || y < box.top - 8 || y > box.bottom + 24) return null
      const el = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-tree-row]')
      if (!el) {
        // Below the last row: Home.
        return y > box.top ? { folderId: model.homeId, top: host.current!.scrollHeight, left: indentOf(0) + 4 } : null
      }
      const id = el.dataset.id!
      const row = rows.find((r) => r.id === id)
      if (!row) return null
      const rect = el.getBoundingClientRect()
      const folderId = row.kind === 'folder' ? row.id : row.parentId
      // A folder never drops into itself or a folder inside it: no line, no move.
      if (d.kind === 'folder' && inside(folderId, d.id)) return null
      const depth = row.kind === 'folder' ? row.depth + 1 : row.depth
      return { folderId, top: rect.bottom - box.top + host.current!.scrollTop, left: indentOf(depth) + 4 }
    }
    const inside = (folderId: string, ancestor: string) => {
      const seen = new Set<string>()
      for (let cur: string | null | undefined = folderId; cur && !seen.has(cur); cur = model.folders.get(cur)?.parentId) {
        if (cur === ancestor) return true
        seen.add(cur)
      }
      return false
    }
    const move = (e: PointerEvent) => {
      const d = drag.current
      if (!d) return
      if (!d.active) {
        if (Math.hypot(e.clientX - d.x, e.clientY - d.y) < 5) return
        d.active = true
        setDragging(d.node.id)
      }
      e.preventDefault()
      setDrop(target(e.clientX, e.clientY, d.node))
    }
    const up = (e: PointerEvent) => {
      const d = drag.current
      drag.current = null
      if (!d?.active) return
      suppressClick.current = true
      setTimeout(() => (suppressClick.current = false), 0)
      const t = target(e.clientX, e.clientY, d.node)
      setDragging(null)
      setDrop(null)
      if (!t || t.folderId === d.node.id || t.folderId === d.node.parentId) return
      actions.move(d.node.kind, d.node.id, d.node.name, t.folderId)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    return () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
    }
  }, [rows, model, actions])

  // ---- render -----------------------------------------------------------------

  return (
    <>
    <div className="tree" role="tree" aria-label="Knowledge" ref={host} onKeyDown={onKeyDown} data-dragging={dragging ? 'true' : undefined}>
      {rows.map((r) => {
        const row = r.row as FolderRow & PageMetaRow
        const isActive = r.kind === 'page' && r.id === activePageId
        const isCurrent = r.kind === 'folder' && r.id === currentFolder
        const err = errors[r.id]
        const tagId = r.tag ? `${badgeId}-${r.id}` : undefined
        const templateId = r.kind === 'page' && row.isTemplate ? `${badgeId}-tpl-${r.id}` : undefined
        const describedBy = [tagId, templateId].filter(Boolean).join(' ') || undefined
        const style = { '--depth': r.depth } as CSSProperties
        return (
          <div
            key={r.id}
            role="treeitem"
            data-tree-row
            data-id={r.id}
            data-kind={r.kind}
            className="tree-row"
            aria-level={r.depth + 1}
            aria-setsize={r.size}
            aria-posinset={r.pos}
            aria-expanded={r.kind === 'folder' ? r.expanded : undefined}
            aria-current={isActive ? 'page' : isCurrent ? 'location' : undefined}
            aria-selected={isActive || undefined}
            aria-label={r.name}
            aria-describedby={describedBy}
            aria-busy={row.pending || undefined}
            tabIndex={r.id === focusId ? 0 : -1}
            data-active={isActive || undefined}
            data-current={isCurrent || undefined}
            data-pending={row.pending || undefined}
            data-failed={row.failed ? 'true' : undefined}
            data-drag-source={dragging === r.id || undefined}
            style={style}
            onFocus={(e) => { if (e.target === e.currentTarget) { if (ui.focus !== r.id) updateTreeUi(orgId, () => ({ focus: r.id })); pageTipTriggers.current.focus = e.currentTarget; pageTipTriggers.current.preferred = 'focus'; refreshPageTip() } }}
            onBlur={() => { pageTipTriggers.current.focus = null; refreshPageTip() }}
            onPointerEnter={(e) => { if (e.pointerType === 'mouse') { pageTipTriggers.current.pointer = e.currentTarget; pageTipTriggers.current.preferred = 'pointer'; refreshPageTip() } }}
            onPointerLeave={() => { pageTipTriggers.current.pointer = null; refreshPageTip() }}
            onPointerDown={(e) => onPointerDown(e, r)}
            // Right-click, the context-menu key and a long-press on touch open the "⋯" menu.
            onContextMenu={(e) => {
              if (!canEdit || (e.target as HTMLElement).closest('input')) return
              e.preventDefault()
              updateTreeUi(orgId, () => ({ focus: r.id }))
              setMenuFor(r.id)
            }}
            onClick={(e) => {
              if (suppressClick.current || (e.target as HTMLElement).closest('button, input')) return
              updateTreeUi(orgId, () => ({ focus: r.id }))
              open(r)
            }}
          >
            <div className="tree-line">
              {r.kind === 'folder' ? (
                <span className="tree-chevron" aria-hidden="true">
                  {r.expanded ? <ChevronDownIcon size={12} /> : <ChevronRightIcon size={12} />}
                </span>
              ) : (
                <span className="tree-chevron" aria-hidden="true" />
              )}
              <span className="tree-icon" aria-hidden="true">
                {r.kind === 'page' ? <PageIcon size={15} /> : r.expanded ? <FolderOpenIcon size={15} /> : <FolderIcon size={15} />}
              </span>
              {ui.renaming === r.id ? (
                <RenameInput
                  node={r}
                  errorId={err ? `${badgeId}-error-${r.id}` : undefined}
                  onLimit={(problem) => (problem ? setErrors((x) => ({ ...x, [r.id]: problem })) : clearError(r.id))}
                  onDone={commitRename}
                />
              ) : (
                <span className="tree-name">{r.name}</span>
              )}
              {templateId && (
                <span className="tree-template" id={templateId} data-testid="template-badge">
                  Template
                </span>
              )}
              {r.tag && <TagBadge id={tagId!} tag={r.tag} inherited={!row.tag} />}
              {canEdit && <RowMenu
                node={r}
                open={menuFor === r.id}
                onOpenChange={(o) => setMenuFor(o ? r.id : null)}
                onAction={(fn) => {
                  afterMenu.current = fn
                  // A touch on a menu item must not land on the row below once the menu is gone.
                  suppressClick.current = true
                  setTimeout(() => (suppressClick.current = false), 500)
                }}
                onClosed={() => {
                  const fn = afterMenu.current
                  afterMenu.current = null
                  if (fn) fn()
                  else focusRow(r.id)
                }}
                items={
                  r.kind === 'folder'
                    ? [
                        { label: 'New page', run: newPageIn(r) },
                        { label: 'New folder', run: () => actions.newFolder(r.id) },
                        { label: 'Rename', run: () => startRename(r.id) },
                        { label: 'Move to…', run: () => setMoving(r) },
                        { label: 'Set purpose…', run: () => setDescribing(r) },
                        ...tagItems(r, row.tag),
                      ]
                    : [
                        { label: 'Rename', run: () => startRename(r.id) },
                        { label: 'Move to…', run: () => setMoving(r) },
                        templateItem(r, !!row.isTemplate),
                        ...tagItems(r, row.tag),
                      ]
                }
              />}
            </div>
            {row.failed && row.commandId && (
              <div className="tree-note tree-failed">
                <span>Couldn’t save {r.name}.</span>
                <button type="button" className="tree-note-btn" onClick={() => (clearError(r.id), kb.retry(row.commandId!))}>
                  Retry
                </button>
                <button type="button" className="tree-note-btn" onClick={() => (clearError(r.id), kb.discard(row.commandId!))}>
                  Discard
                </button>
              </div>
            )}
            {!row.failed && kb.failedFor(r.id) && !kb.failedFor(r.id)!.create && (
              <div className="tree-note tree-failed">
                <span>Couldn’t save changes to {r.name}.</span>
                <button type="button" className="tree-note-btn" onClick={() => kb.retry(kb.failedFor(r.id)!.commandId)}>
                  Retry
                </button>
                <button type="button" className="tree-note-btn" onClick={() => kb.discard(kb.failedFor(r.id)!.commandId)}>
                  Discard
                </button>
              </div>
            )}
            {err && !row.failed && (
              <p className="tree-note tree-error" id={`${badgeId}-error-${r.id}`} data-testid="tree-error">
                {err}
              </p>
            )}
          </div>
        )
      })}
      {drop && <div className="tree-drop-line" data-testid="drop-line" style={{ top: drop.top, left: drop.left }} aria-hidden="true" />}
      {describing && (
        <PurposeDialog
          name={describing.name}
          purpose={model.folders.get(describing.id)?.purpose ?? ''}
          onClose={() => {
            const id = describing.id
            setDescribing(null)
            focusRow(id)
          }}
          onSave={(purpose) => {
            clearError(describing.id)
            kb.setFolderPurpose(orgId, describing.id, purpose)
            announce(purpose ? `Saved the purpose of ${describing.name}` : `Cleared the purpose of ${describing.name}`)
          }}
        />
      )}
      {picking && (
        <TemplatePicker
          folder={picking.name}
          templates={actions.templates()}
          onPick={(t) => {
            const r = picking
            // The new page takes focus; Escape and Cancel give it back to the folder.
            setPicking(null)
            if (t) actions.newPageFrom(r.id, t)
            else actions.newPage(r.id)
          }}
          onClose={() => {
            if (!picking) return
            const id = picking.id
            setPicking(null)
            focusRow(id)
          }}
        />
      )}
      {moving && (
        <MoveDialog
          model={model}
          node={moving}
          onClose={() => {
            const id = moving.id
            setMoving(null)
            focusRow(id)
          }}
          onMove={(folderId) => {
            clearError(moving.id)
            actions.move(moving.kind, moving.id, moving.name, folderId)
          }}
        />
      )}
    </div>
    {pageTip && createPortal(<div className={`tree-tooltip${rows.find((row) => row.id === pageTip.id)?.kind === 'page' ? ' tree-page-tooltip' : ''}`} data-page-id={pageTip.id} role="tooltip" style={{ left: pageTip.left, top: pageTip.top }} onPointerEnter={() => { pageTipTriggers.current.tip = true; clearTimeout(pageTipTimer.current) }} onPointerLeave={() => { pageTipTriggers.current.tip = false; refreshPageTip() }}>{pageTip.name}</div>, document.body)}
    </>
  )
}

/** The inline rename field: Enter or leaving it saves, Esc keeps the old name. It holds no more than a name may. */
function RenameInput({
  node,
  errorId,
  onLimit,
  onDone,
}: {
  node: TreeNode
  errorId: string | undefined
  /** The length limit's message while it shows, else null. */
  onLimit: (problem: string | null) => void
  onDone: (n: TreeNode, value: string, refocus: boolean) => void
}) {
  const ref = useRef<HTMLInputElement>(null)
  const done = useRef(false)
  const [value, setValue] = useState(node.name)
  const capped = useCappedField('name', value, setValue)
  const finish = (value: string, refocus: boolean) => {
    if (done.current) return
    done.current = true
    onDone(node, value, refocus)
  }
  const latest = useRef({ finish, onLimit })
  useEffect(() => {
    latest.current = { finish, onLimit }
  })
  useEffect(() => {
    latest.current.onLimit(capped.problem)
  }, [capped.problem])
  useEffect(() => {
    const input = ref.current!
    input.focus()
    input.select()
    // Removed without a blur (the tree closing): what was typed is still saved.
    return () => {
      queueMicrotask(() => {
        if (!input.isConnected) latest.current.finish(input.value, false)
      })
    }
  }, [])
  return (
    <input
      ref={ref}
      className="tree-rename"
      aria-label={`Rename ${node.name}`}
      aria-describedby={errorId}
      {...capped.props}
      onKeyDown={(e) => {
        e.stopPropagation()
        if (e.nativeEvent.isComposing) return
        if (e.key === 'Enter') {
          e.preventDefault()
          finish(e.currentTarget.value, true)
        } else if (e.key === 'Escape') {
          e.preventDefault()
          finish(node.name, true)
        }
      }}
      onBlur={(e) => finish(e.currentTarget.value, false)}
      onClick={(e) => e.stopPropagation()}
    />
  )
}

/** A menu item; with `checked`, a menuitemcheckbox. */
type Item = { label: string; run: () => void; checked?: boolean }

function RowMenu({
  node,
  open,
  onOpenChange,
  onAction,
  onClosed,
  items,
}: {
  node: TreeNode
  open: boolean
  onOpenChange: (o: boolean) => void
  onAction: (fn: () => void) => void
  onClosed: () => void
  items: Item[]
}) {
  return (
    <DropdownMenu.Root open={open} onOpenChange={onOpenChange}>
      <DropdownMenu.Trigger className="tree-more" aria-label={`More actions for ${node.name}`} tabIndex={-1}>
        <MoreIcon size={14} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          className="menu"
          align="start"
          sideOffset={4}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            onClosed()
          }}
        >
          {items.map((it) =>
            it.checked === undefined ? (
              <DropdownMenu.Item key={it.label} className="menu-item" onSelect={() => onAction(it.run)}>
                {it.label}
              </DropdownMenu.Item>
            ) : (
              <DropdownMenu.CheckboxItem key={it.label} className="menu-item menu-check" checked={it.checked} onSelect={() => onAction(it.run)}>
                {it.label}
                <DropdownMenu.ItemIndicator className="menu-check-mark">
                  <CheckIcon size={14} />
                </DropdownMenu.ItemIndicator>
              </DropdownMenu.CheckboxItem>
            ),
          )}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
