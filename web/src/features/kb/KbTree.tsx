import { useNavigate } from '@tanstack/react-router'
import { useId, useMemo } from 'react'
import { useCan } from '../../data/access'
import { useKbContext } from '../../data/kbContext'
import { useKbVersion, type TreeModel, type TreeNode } from '../../data/kbHooks'
import { useKbActions } from './actions'
import { NameTip } from './tree/NameTip'
import { RenameInput } from './tree/RenameInput'
import { RowLabel } from './tree/RowLabel'
import { RowMenu } from './tree/RowMenu'
import { RowNotes } from './tree/RowNotes'
import { TreeDialogs } from './tree/TreeDialogs'
import { TreeRow } from './tree/TreeRow'
import { useIgnoredClicks } from './tree/useIgnoredClicks'
import { useNameTip } from './tree/useNameTip'
import { useRevealPage } from './tree/useRevealPage'
import { useRowErrors } from './tree/useRowErrors'
import { useRowFocus } from './tree/useRowFocus'
import { useRowItems } from './tree/useRowItems'
import { useRowMenu } from './tree/useRowMenu'
import { useRowRename } from './tree/useRowRename'
import { useTreeDialogs } from './tree/useTreeDialogs'
import { useTreeDrag } from './tree/useTreeDrag'
import { useTreeKeys } from './tree/useTreeKeys'
import { storedOf, visibleRows } from './tree/visibleRows'
import { toggle, updateTreeUi, useTreeUi } from './treeUi'
import styles from './KbTree.module.css'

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
  useKbVersion()
  const ui = useTreeUi(orgId)
  const actions = useKbActions(model)
  // Read-only: no menu, rename, drag or create in the tree (FR-10).
  const canEdit = useCan(orgId, { workspaceId: ws.id, kbId: ws.kbId })
  const navigate = useNavigate()
  const rows = useMemo(() => visibleRows(model, ui.expanded), [model, ui.expanded])
  const { tree, focusId, focusRow } = useRowFocus({ orgId, ui, rows, activePageId })
  const tip = useNameTip(tree, rows)
  const activePage = activePageId ? model.pages.get(activePageId) : undefined
  const currentFolder = activePage && activePage.folderId !== model.homeId ? activePage.folderId : undefined
  useRevealPage(orgId, model, activePage)
  const { errors, showError, clearError } = useRowErrors(orgId, model.homeId)
  const { startRename, commitRename } = useRowRename({ orgId, canEdit, focusRow, showError, clearError })
  const { ignoreClicks, clicksIgnored } = useIgnoredClicks()
  const { menuFor, setMenuFor, onChoose, onClosed } = useRowMenu({ ignoreClicks, focusRow })
  const dialogs = useTreeDialogs()
  const itemsOf = useRowItems({ orgId, actions, dialogs, startRename, focusRow, clearError })
  const open = (r: TreeNode) => {
    if (r.kind === 'page') void navigate({ to: '/o/$orgId/page/$pageId', params: { orgId, pageId: r.id } })
    else toggle(orgId, r.id)
  }
  const onKeyDown = useTreeKeys({ orgId, homeId: model.homeId, rows, focusId, canEdit, focusRow, open, startRename, openMenu: setMenuFor })
  const { dragging, drop, press } = useTreeDrag({ enabled: canEdit && !ui.renaming, tree, rows, model, actions, ignoreClicks })
  const id = useId()
  const takeFocus = (rowId: string) => updateTreeUi(orgId, () => ({ focus: rowId }))

  return (
    <>
      <div className={styles.tree} role="tree" aria-label="Knowledge" ref={tree} onKeyDown={onKeyDown} data-dragging={dragging ? 'true' : undefined}>
        {rows.map((r) => {
          const error = errors[r.id]
          const errorId = `${id}-error-${r.id}`
          const tagId = r.tag ? `${id}-${r.id}` : undefined
          const templateId = r.kind === 'page' && storedOf(r).isTemplate ? `${id}-tpl-${r.id}` : undefined
          return (
            <TreeRow
              key={r.id}
              row={r}
              active={r.kind === 'page' && r.id === activePageId}
              current={r.kind === 'folder' && r.id === currentFolder}
              tabStop={r.id === focusId}
              dragged={dragging === r.id}
              describedBy={[tagId, templateId].filter(Boolean).join(' ') || undefined}
              canEdit={canEdit}
              tip={tip}
              clicksIgnored={clicksIgnored}
              onFocus={() => ui.focus !== r.id && takeFocus(r.id)}
              onPress={(e) => press(e, r)}
              onMenu={() => {
                takeFocus(r.id)
                setMenuFor(r.id)
              }}
              onOpen={() => {
                takeFocus(r.id)
                open(r)
              }}
            >
              <div className={styles.treeLine}>
                <RowLabel
                  row={r}
                  tagId={tagId}
                  templateId={templateId}
                  rename={ui.renaming === r.id && (
                    <RenameInput
                      node={r}
                      errorId={error ? errorId : undefined}
                      onLimit={(problem) => (problem ? showError(r.id, problem) : clearError(r.id))}
                      onDone={commitRename}
                    />
                  )}
                />
                {canEdit && (
                  <RowMenu
                    node={r}
                    open={menuFor === r.id}
                    onOpenChange={(o) => setMenuFor(o ? r.id : null)}
                    onChoose={onChoose}
                    onClosed={() => onClosed(r.id)}
                    items={itemsOf(r)}
                  />
                )}
              </div>
              <RowNotes row={r} error={error} errorId={errorId} clearError={() => clearError(r.id)} />
            </TreeRow>
          )
        })}
        {drop && <div className={styles.dropLine} data-testid="drop-line" style={{ top: drop.top, left: drop.left }} aria-hidden="true" />}
        <TreeDialogs orgId={orgId} model={model} actions={actions} dialogs={dialogs} focusRow={focusRow} clearError={clearError} />
      </div>
      {tip.tip && <NameTip tip={tip.tip} page={rows.find((r) => r.id === tip.tip?.id)?.kind === 'page'} onEnter={tip.onTipEnter} onLeave={tip.onTipLeave} />}
    </>
  )
}
