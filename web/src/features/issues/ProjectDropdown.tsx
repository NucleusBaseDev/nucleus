import { Link } from '@tanstack/react-router'
import { DropdownMenu } from 'radix-ui'
import { useRef, useState } from 'react'
import { useCan } from '../../data/access'
import { newId } from '../../data/client'
import { useIssues, useIssuesVersion, useOrgProjects } from '../../data/issuesHooks'
import { CheckIcon, ChevronDownIcon, PlusIcon } from '../../ui/icons'
import { useKbContext } from '../kb/context'
import { NewProjectDialog } from './NewProjectDialog'
import { ProjectTile } from './ProjectTile'
import { useCurrentPrefix } from './route'
import './issues.css'

/**
 * The rail's project dropdown (DESIGN Frame & navigation; EXPERIENCE
 * Project dropdown): the current project, opening this workspace's
 * projects with the current one checked, ending with "New project", which
 * previews the palette color the project will get.
 */
export function ProjectDropdown() {
  const { orgId, org, ws } = useKbContext()
  const { projects: all } = useOrgProjects(orgId, org.workspaces)
  const projects = all.filter((p) => p.workspaceId === ws.id)
  const prefix = useCurrentPrefix()
  const current = projects.find((p) => p.keyPrefix === prefix)
  const issues = useIssues()
  useIssuesVersion()
  const [creating, setCreating] = useState(false)
  // The next project's id, so "New project" previews the color it will get.
  const [nextId, setNextId] = useState(newId)
  const openDialog = useRef(false)
  // Creating a project takes Admin on the workspace (FR-10).
  const canCreate = useCan(orgId, { workspaceId: ws.id }, 'admin')

  return (
    <>
      <DropdownMenu.Root>
        <DropdownMenu.Trigger
          className="project-dropdown"
          data-current={current ? '' : undefined}
          aria-label={current ? `Project: ${current.name} (${current.keyPrefix}), switch project` : 'Projects'}
          data-testid="project-dropdown"
        >
          {current ? <ProjectTile projectId={current.id} /> : <ProjectTile projectId={nextId} dashed />}
          <span className="project-dropdown-text">
            <span className="project-dropdown-name">{current?.name ?? 'Projects'}</span>
            <span className="project-dropdown-meta">
              {current ? `${current.keyPrefix} · ${issues.openCount(orgId, current.id)} ${issues.listIncomplete(orgId, current.id) ? 'loaded open' : 'open'}` : projects.length ? `${projects.length} in ${ws.name}` : 'None yet'}
            </span>
          </span>
          <ChevronDownIcon size={12} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className="menu project-menu"
            align="start"
            sideOffset={4}
            collisionPadding={8}
            onCloseAutoFocus={(e) => {
              if (openDialog.current) {
                openDialog.current = false
                e.preventDefault()
                setCreating(true)
              }
            }}
          >
            <DropdownMenu.Label className="menu-label">Projects in {ws.name}</DropdownMenu.Label>
            {/* The list scrolls when the menu meets the viewport edge; "New project" stays pinned below it. */}
            <div className="project-menu-list" data-testid="project-menu-list">
            {projects.map((p) => (
              <DropdownMenu.Item key={p.id} className="menu-item project-item" asChild>
                <Link to="/o/$orgId/p/$projectKey" params={{ orgId, projectKey: p.keyPrefix }} aria-current={p.id === current?.id ? 'page' : undefined}>
                  <ProjectTile projectId={p.id} size={18} />
                  <span className="project-item-name">{p.name}</span>
                  <span className="project-item-key">{p.keyPrefix}</span>
                  {p.id === current?.id && (
                    <span className="project-item-check">
                      <CheckIcon size={14} />
                    </span>
                  )}
                </Link>
              </DropdownMenu.Item>
            ))}
            </div>
            {canCreate && projects.length > 0 && <DropdownMenu.Separator className="menu-sep" />}
            {canCreate && (
              <DropdownMenu.Item className="menu-item project-item" onSelect={() => (openDialog.current = true)} data-testid="new-project">
                <ProjectTile projectId={nextId} size={18} dashed />
                <span className="project-item-name">New project</span>
                <PlusIcon size={14} />
              </DropdownMenu.Item>
            )}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      {creating && (
        <NewProjectDialog
          projectId={nextId}
          onClose={(created) => {
            setCreating(false)
            if (created) setNextId(newId())
          }}
        />
      )}
    </>
  )
}
