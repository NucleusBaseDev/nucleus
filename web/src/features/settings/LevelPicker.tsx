import type { ReactNode } from 'react'
import type { OrgDetail, OrgSummary } from '../../data/api.gen'
import { BuildingIcon, ChevronDownIcon } from '../../ui/icons'
import { PickerMenu, type PickerOption } from '../../ui/PickerMenu'
import { ProjectTile } from '../../ui/ProjectTile'
import { WorkspaceTile } from '../kb'
import { choiceKey, type LevelChoice } from './useSettingLevels'
import styles from './LevelPicker.module.css'

type StepLevel = 'org' | 'workspace' | 'project'
const stepName: Record<StepLevel, string> = { org: 'Organization', workspace: 'Workspace', project: 'Project' }
const stepChoice: Record<StepLevel, string> = { org: 'Choose an organization', workspace: 'Choose a workspace', project: 'Choose a project' }

/** One step of the path: its menu when there is something to choose, else only its name. */
function Step({ level, name, icon, detail, current, options, onChoose }: {
  level: StepLevel
  /** What the path goes through at this step; without it the step offers to go deeper. */
  name?: string
  icon?: ReactNode
  detail?: string
  current: string
  options: PickerOption[]
  onChoose: (id: string) => void
}) {
  const label = stepName[level]
  const words = (
    <>
      {name && icon}
      <span className={styles.stepName} title={name}>{name ?? label}</span>
      {current && detail && <span className={styles.key}>{detail}</span>}
    </>
  )
  if (!options.length) return name ? <span className={styles.step}>{words}</span> : null
  return (
    <PickerMenu
      label={label}
      testId={`settings-level-${level}-menu`}
      options={options}
      current={current}
      onChoose={onChoose}
      triggerProps={{
        className: styles.step,
        'aria-label': name ? `${label}: ${name}${current && detail ? ` ${detail}` : ''}` : stepChoice[level],
        'aria-current': current ? 'location' : undefined,
        'data-empty': name ? undefined : '',
        'data-testid': `settings-level-${level}`,
      }}
    >
      {words}
      <ChevronDownIcon size={12} />
    </PickerMenu>
  )
}

/**
 * The settings level picker (DESIGN Settings): the path Instance ›
 * Organization › Workspace › Project to the open level. Each step's menu
 * switches to another level there; the steps below the open level go deeper.
 * It offers only levels the user can open.
 */
export function LevelPicker({ choices, chosen, org, orgs, onChoose, onChooseOrg }: {
  choices: LevelChoice[]
  chosen: LevelChoice
  org?: OrgDetail
  orgs: OrgSummary[]
  onChoose: (choice: LevelChoice) => void
  /** Another organization, whose levels are not known yet. */
  onChooseOrg: (orgId: string) => void
}) {
  const at = (level: LevelChoice['level']) => choices.filter((c) => c.level === level)
  const current = (level: StepLevel) => (chosen.level === level ? chosen.id : '')
  const choose = (level: StepLevel) => (id: string) => {
    const c = choices.find((x) => x.level === level && x.id === id)
    if (c) onChoose(c)
    else if (level === 'org') onChooseOrg(id)
  }
  const instance = at('instance')[0]
  const ownOrg = at('org')[0]
  const workspace = org?.workspaces.find((w) => w.id === chosen.at.workspaceId)
  const projects = at('project')

  // This organization is there only when its own level can be opened.
  const orgOptions = orgs.filter((o) => o.id !== org?.id || ownOrg).map((o) => ({ value: o.id, name: o.name }))
  if (ownOrg && !orgOptions.some((o) => o.value === ownOrg.id)) orgOptions.unshift({ value: ownOrg.id, name: ownOrg.name })
  // The projects of the path's workspace come first, but a project elsewhere may be the only way there.
  const workspaces = [...(org?.workspaces ?? [])].sort((a, b) => Number(b.id === workspace?.id) - Number(a.id === workspace?.id))
  const projectOptions = workspaces.flatMap((w) =>
    projects.filter((p) => p.at.workspaceId === w.id).map((p) => ({ value: p.id, name: p.name, detail: p.detail, group: w.name, groupId: w.id, icon: <ProjectTile projectId={p.id} size={18} /> })))

  const steps = [
    instance && (
      <button type="button" className={styles.step} aria-current={chosen.level === 'instance' ? 'location' : undefined} data-testid="settings-level-instance"
        onClick={() => chosen.level !== 'instance' && onChoose(instance)}>
        <span className={styles.stepName}>Instance</span>
      </button>
    ),
    (org || orgOptions.length > 0) && (
      <Step level="org" name={org?.name} icon={<BuildingIcon size={14} />} current={current('org')} options={orgOptions} onChoose={choose('org')} />
    ),
    (workspace || at('workspace').length > 0) && (
      <Step level="workspace" name={workspace?.name} icon={workspace && <WorkspaceTile id={workspace.id} name={workspace.name} size={18} />}
        current={current('workspace')} onChoose={choose('workspace')}
        options={at('workspace').map((c) => ({ value: c.id, name: c.name, icon: <WorkspaceTile id={c.id} name={c.name} size={18} /> }))} />
    ),
    projects.length > 0 && (
      <Step level="project" name={chosen.level === 'project' ? chosen.name : undefined} detail={chosen.detail} icon={<ProjectTile projectId={chosen.id} size={18} />}
        current={current('project')} options={projectOptions} onChoose={choose('project')} />
    ),
  ].filter(Boolean)

  return (
    <nav className={styles.picker} aria-label="Settings level" data-testid="settings-level" data-level={choiceKey(chosen)}>
      <span className={styles.label}>Settings for</span>
      <ol className={styles.steps}>
        {steps.map((step, i) => (
          <li key={i} className={styles.item}>
            {step}
            {i < steps.length - 1 && <span className={styles.separator} aria-hidden="true">›</span>}
          </li>
        ))}
      </ol>
    </nav>
  )
}
