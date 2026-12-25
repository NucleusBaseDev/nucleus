import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useCan } from '../../data/access'
import { newId } from '../../data/client'
import { useIssues, useIssuesVersion, useOrgProjects } from '../../data/issuesHooks'
import { requestHeadingFocus } from '../../ui/focus'
import { ChevronDownIcon, ChevronRightIcon, PlusIcon } from '../../ui/icons'
import { useCurrentPrefix } from '../../ui/currentProject'
import { useKbContext } from '../../data/kbContext'
import { NewProjectDialog } from './NewProjectDialog'
import { ProjectTile } from '../../ui/ProjectTile'
import section from '../../ui/railSection.module.css'
import styles from './ProjectList.module.css'

/**
 * The rail's Projects section (DESIGN Frame & navigation, EXPERIENCE
 * Projects section): headed like Knowledge, with "+" for New project
 * (workspace admins, FR-15), then one row per project of this workspace with
 * its open count. The current project takes the nav active wash.
 */
export function ProjectList({ collapsed, onCollapse }: { collapsed: boolean; onCollapse: (collapsed: boolean) => void }) {
  const { orgId, org, ws } = useKbContext()
  const { projects: all } = useOrgProjects(orgId, org.workspaces)
  const projects = all.filter((p) => p.workspaceId === ws.id)
  const prefix = useCurrentPrefix()
  const issues = useIssues()
  useIssuesVersion()
  const [creating, setCreating] = useState(false)
  // The next project's id, so the dialog previews the color it will get.
  const [nextId, setNextId] = useState(newId)
  // Creating a project takes Admin on the workspace (FR-10).
  const canCreate = useCan(orgId, { workspaceId: ws.id }, 'admin')
  return (
    <section className={styles.projects} aria-label="Projects" data-testid="rail-projects">
      <div className={section.railHead}>
        <button
          type="button"
          className={section.railToggle}
          aria-expanded={!collapsed}
          aria-label={`Projects — ${collapsed ? 'expand' : 'collapse'}`}
          onClick={() => onCollapse(!collapsed)}
        >
          {collapsed ? <ChevronRightIcon size={12} /> : <ChevronDownIcon size={12} />}
          <span>Projects</span>
        </button>
        {canCreate && (
          <span className={section.railActions}>
            <button type="button" className={section.railAdd} aria-label="New project" title="New project" onClick={() => {
              // A new project must show up: open a collapsed section first.
              if (collapsed) onCollapse(false)
              setCreating(true)
            }} data-testid="new-project">
              <PlusIcon size={13} />
            </button>
          </span>
        )}
      </div>
      {!collapsed && (
        <ul className={styles.projectRows} data-testid="project-list">
          {projects.map((p) => {
            const current = p.keyPrefix === prefix
            const open = issues.openCount(orgId, p.id)
            const partial = issues.listIncomplete(orgId, p.id)
            return (
              <li key={p.id}>
                <Link
                  className={styles.projectRow}
                  data-focus-ring="inset"
                  to="/o/$orgId/p/$projectKey"
                  params={{ orgId, projectKey: p.keyPrefix }}
                  aria-current={current ? 'page' : undefined}
                  aria-label={`${p.name}, ${open}${partial ? ' loaded' : ''} open`}
                  onClick={requestHeadingFocus}
                >
                  <ProjectTile projectId={p.id} size={18} />
                  <span className={styles.projectName}>{p.name}</span>
                  <span className={styles.openCount} aria-hidden="true">{open}</span>
                </Link>
              </li>
            )
          })}
          {!projects.length && <li className={section.emptyNote}>No projects yet</li>}
        </ul>
      )}
      {creating && (
        <NewProjectDialog
          projectId={nextId}
          onClose={(created) => {
            setCreating(false)
            if (created) setNextId(newId())
          }}
        />
      )}
    </section>
  )
}
