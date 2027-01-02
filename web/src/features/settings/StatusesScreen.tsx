import { IssueAttributes } from './IssueAttributes'
import { LevelScreen } from './LevelScreen'
import { ProjectCatalog } from './ProjectCatalog'
import { SettingRow } from './SettingRow'
import { SettingsSection } from './SettingsSection'

/**
 * Settings › Statuses and types: a project's own statuses, issue types and
 * labels; at the levels above, the lists that new projects start with, and the
 * attributes of an organization's or a workspace's issues.
 */
export function StatusesScreen() {
  return (
    <LevelScreen title="Statuses and types">
      {({ level, at, ...choice }, { settings, canEdit }) => {
        if (level === 'project') return at.orgId && at.workspaceId && at.projectId && <ProjectCatalog orgId={at.orgId} workspaceId={at.workspaceId} projectId={at.projectId} />
        const templates = settings.filter((s) => s.type === 'status_template' || s.type === 'type_template')
        return (
          <>
            {templates.length > 0 && (
              <SettingsSection title="New projects">
                {templates.map((s) => (
                  <SettingRow key={s.key} s={s} choice={{ level, at, ...choice }} canEdit={canEdit} />
                ))}
              </SettingsSection>
            )}
            {level !== 'instance' && at.orgId && <IssueAttributes orgId={at.orgId} workspaceId={at.workspaceId} canEdit={canEdit} />}
          </>
        )
      }}
    </LevelScreen>
  )
}
