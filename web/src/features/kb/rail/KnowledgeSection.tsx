import { useRouterState } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import { useCan } from '../../../data/access'
import { useKbContext } from '../../../data/kbContext'
import type { TreeModel } from '../../../data/kbHooks'
import { PlusIcon } from '../../../ui/icons'
import { useKbActions } from '../actions'
import { KbTree } from '../KbTree'
import { PurposeDialog } from '../PurposeDialog'
import { TemplatePicker } from '../TemplatePicker'
import { updateTreeUi, useTreeUi } from '../treeUi'
import { HomePurpose } from './HomePurpose'
import { KnowledgeHead } from './KnowledgeHead'
import { useHomePurpose } from './useHomePurpose'
import section from '../../../ui/railSection.module.css'
import button from '../../../ui/button.module.css'
import styles from './KnowledgeSection.module.css'

/** The rail's Knowledge section: its header, Home's purpose, and the tree or why there is none. Nothing without `canRead`. */
export function KnowledgeSection({ model, canRead }: { model: TreeModel | undefined; canRead: boolean }) {
  const { orgId, ws } = useKbContext()
  const canEdit = useCan(orgId, { workspaceId: ws.id, kbId: ws.kbId })
  const { collapsed } = useTreeUi(orgId)
  const actions = useKbActions(model)
  const pageId = useRouterState({ select: (s) => (s.location.pathname.match(/\/page\/([^/]+)/) ?? [])[1] })
  const home = useHomePurpose(orgId, model)
  const [editingPurpose, setEditingPurpose] = useState(false)
  const [picking, setPicking] = useState(false)
  const moreRef = useRef<HTMLButtonElement>(null)
  const addRef = useRef<HTMLButtonElement>(null)
  if (!canRead) return null
  // "New page" in Home: the picker when the workspace has templates (FR-36).
  const newHomePage = () => {
    if (!model) return
    if (actions.templates().length) setPicking(true)
    else actions.newPage(model.homeId)
  }

  return (
    <section className={styles.knowledge} aria-label="Knowledge">
      <KnowledgeHead
        collapsed={collapsed}
        onToggle={() => updateTreeUi(orgId, (s) => ({ collapsed: !s.collapsed }))}
        editable={!!model && canEdit}
        moreRef={moreRef}
        addRef={addRef}
        onEditPurpose={() => setEditingPurpose(true)}
        onNewPage={newHomePage}
        onNewFolder={() => model && actions.newFolder(model.homeId)}
      />
      <HomePurpose home={home} collapsed={collapsed} />
      {editingPurpose && model && (
        <PurposeDialog
          name="Home"
          purpose={home.purpose}
          onClose={() => {
            setEditingPurpose(false)
            requestAnimationFrame(() => moreRef.current?.focus())
          }}
          onSave={(next) => home.save(model.homeId, next)}
        />
      )}
      {picking && model && (
        <TemplatePicker
          folder="Home"
          templates={actions.templates()}
          onPick={(t) => {
            setPicking(false)
            if (t) actions.newPageFrom(model.homeId, t)
            else actions.newPage(model.homeId)
          }}
          onClose={() => {
            setPicking(false)
            requestAnimationFrame(() => addRef.current?.focus())
          }}
        />
      )}
      {!collapsed && (
        <div className={styles.treeArea}>
          {!ws.kbEnabled ? (
            <p className={section.emptyNote}>Knowledge is off</p>
          ) : !model ? (
            <p className={section.emptyNote}>Loading…</p>
          ) : model.children(model.homeId).length ? (
            <KbTree model={model} activePageId={pageId} />
          ) : (
            <EmptyHome canEdit={canEdit} onNewPage={newHomePage} />
          )}
        </div>
      )}
    </section>
  )
}

/** Home with nothing in it: what it is, and New page for editors. */
function EmptyHome({ canEdit, onNewPage }: { canEdit: boolean; onNewPage: () => void }) {
  return (
    <div className={section.emptyNote} data-testid="rail-home-empty">
      <p className={styles.emptyTitle}>Home is empty</p>
      <p className={styles.emptyText}>{canEdit ? 'Add a page or folder with + above.' : 'Pages and folders added to Home show up here.'}</p>
      {canEdit && (
        <button type="button" className={`${button.quietButton} ${styles.emptyAction}`} onClick={onNewPage}>
          <PlusIcon size={13} /> New page
        </button>
      )}
    </div>
  )
}
