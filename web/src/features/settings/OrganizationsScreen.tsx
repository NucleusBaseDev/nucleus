import { Link } from '@tanstack/react-router'
import { useSession } from '../../data/queries'
import { buttonLook } from '../../ui/buttonLook'
import { requestHeadingFocus } from '../../ui/focus'
import { BuildingIcon, ChevronRightIcon, PlusIcon } from '../../ui/icons'
import { SettingsScreen } from './SettingsScreen'
import { useOpenLevel, useSettingsPlace } from './settingsPlace'
import { OrgTrash } from './TrashSettings'
import hint from '../../ui/hint.module.css'
import styles from './containerList.module.css'

/** Settings › Organizations: for root, and whoever may create one. Each row leads to the organization's settings. Root also finds the deleted ones. */
export function OrganizationsScreen() {
  const { orgs } = useSettingsPlace()
  const { openOrg } = useOpenLevel()
  const user = useSession().data?.user
  if (!user) return null
  if (!user.root && !user.createsOrgs) {
    return <SettingsScreen title="Organizations" testId="organizations-screen"><p className={hint.quietNote}>Only root and people who may create organizations see this list.</p></SettingsScreen>
  }
  return (
    <SettingsScreen title="Organizations" lead="Choose an organization to open its settings." testId="organizations-screen">
      {orgs.length === 0 && <p className={hint.quietNote}>No organizations yet.</p>}
      <ul className={styles.list} data-testid="settings-organizations">
        {orgs.map((o) => (
          <li key={o.id}>
            <Link className={styles.row} data-focus-ring="inset" to="/settings/general" search={{ org: o.id, level: 'org' }}
              onClick={(e) => {
                if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
                // The nearest level there that they can see: it may not be the organization's own.
                e.preventDefault()
                void openOrg(o.id, '/settings/general')
              }}>
              <BuildingIcon size={16} />
              <span className={styles.name}>{o.name}</span>
              <ChevronRightIcon size={16} />
            </Link>
          </li>
        ))}
      </ul>
      <Link to="/new-org" className={buttonLook()} onClick={requestHeadingFocus}><PlusIcon size={14} /> New organization</Link>
      {user.root && <OrgTrash />}
    </SettingsScreen>
  )
}
