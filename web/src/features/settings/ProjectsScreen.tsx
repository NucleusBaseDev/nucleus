import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useCan } from '../../data/access'
import { newId } from '../../data/client'
import { Button } from '../../ui/Button'
import { requestHeadingFocus } from '../../ui/focus'
import { ChevronRightIcon, PlusIcon } from '../../ui/icons'
import { NotFound } from '../../ui/NotFound'
import { ProjectTile } from '../../ui/ProjectTile'
import { NewProjectDialog } from '../issues'
import { ContainerPicker } from './ContainerPicker'
import { NotLoaded } from './NotLoaded'
import { SettingsScreen } from './SettingsScreen'
import { insideSettings, levelSearch, useSettingsPlace } from './settingsPlace'
import hint from '../../ui/hint.module.css'
import styles from './containerList.module.css'

/** Settings › Projects: the projects of a workspace, or of the whole organization, each leading to its settings; New project for the workspace's admins. */
export function ProjectsScreen() {
  const { orgId, levels } = useSettingsPlace()
  const { org, choices, chosen, loading, missing, retry, projectsPending, projectsUnread } = levels
  const workspaceId = chosen?.at.workspaceId
  const canCreate = useCan(orgId, { workspaceId }, 'admin') && !!workspaceId
  const [creating, setCreating] = useState<string | null>(null)
  if (missing) return <NotFound />
  const projects = choices.filter((c) => c.level === 'project' && (!workspaceId || c.at.workspaceId === workspaceId))
  const unread = projectsUnread.filter((u) => !workspaceId || u.workspaceId === workspaceId)
  let body
  if (loading || (projectsPending && !projects.length)) body = <p className={hint.quietNote}>Loading…</p>
  else if (retry) body = <NotLoaded what="Projects" onRetry={retry} />
  else if (!orgId) body = <p className={hint.quietNote}>Open Settings from an organization.</p>
  else if (!chosen) body = <p className={hint.quietNote}>There are no settings for you to view in this organization.</p>
  else if (unread.length) body = <NotLoaded what="Projects" onRetry={() => unread.forEach((u) => u.refetch())} />
  else
    body = (
      <>
        {projects.length === 0 && <p className={hint.quietNote}>No projects yet.</p>}
        <ul className={styles.list} data-testid="settings-projects">
          {projects.map((p) => (
            <li key={p.id}>
              <Link className={styles.row} data-focus-ring="inset" to="/settings/general" search={levelSearch(orgId, p)} {...insideSettings} onClick={requestHeadingFocus}>
                <ProjectTile projectId={p.id} size={22} />
                <span className={styles.name}>{p.name}</span>
                <span className={hint.metaHint}>{[!workspaceId && org?.workspaces.find((w) => w.id === p.at.workspaceId)?.name, p.detail].filter(Boolean).join(' · ')}</span>
                <ChevronRightIcon size={16} />
              </Link>
            </li>
          ))}
        </ul>
        {canCreate && <Button onClick={() => setCreating(newId())} data-testid="settings-new-project"><PlusIcon size={14} /> New project</Button>}
        {creating && <NewProjectDialog projectId={creating} onClose={() => setCreating(null)} />}
      </>
    )
  return (
    <SettingsScreen title="Projects" path={<ContainerPicker />} lead="Choose a project to open its settings." testId="projects-screen">
      {body}
    </SettingsScreen>
  )
}
