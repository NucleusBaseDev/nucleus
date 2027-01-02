import { Link, useRouter, useRouterState } from '@tanstack/react-router'
import { useContext, useEffect, useLayoutEffect, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useOrgs, useSession } from '../../data/queries'
import type { SettingsSearch } from '../../data/settings'
import { rememberSettingsEntry } from '../../data/settingsEntries'
import { AreaHeading } from '../../ui/AreaHeading'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { buttonLook, iconButtonLook } from '../../ui/buttonLook'
import { contentBox } from '../../ui/contentBox'
import { requestHeadingFocus } from '../../ui/focus'
import { ChevronLeftIcon } from '../../ui/icons'
import { PhoneHeaderContext } from '../../ui/phoneHeader'
import { ScreenHeader } from '../../ui/ScreenHeader'
import { useScreenTitle } from '../../ui/screenTitle'
import { Shell } from '../../ui/Shell'
import { ThemeBinding } from '../../ui/ThemeBinding'
import { TopBarContext } from '../../ui/topBar'
import { useIsPhone } from '../../ui/useIsPhone'
import { KbLayout } from '../kb'
import { Palette } from '../palette'
import { SettingsMenu } from './SettingsMenu'
import { insideSettings, keepForMenu, SettingsPlaceContext, useSettingsPlace } from './settingsPlace'
import { UnsavedGuard } from './UnsavedGuard'
import { useSettingLevels } from './useSettingLevels'
import styles from './SettingsArea.module.css'

/** The screens that are about one level, and so show that level's theme. */
const OF_A_LEVEL = /^\/settings\/(general|theme|projects|statuses|trash)\/?$/

/**
 * Every settings screen (EXPERIENCE Settings area): in the app frame, with the
 * rail of the workspace the address names, or in the plain shell when there is
 * no organization; beside the menu, which stays while the screens change.
 */
export function SettingsArea({ search, children }: { search: SettingsSearch; children: ReactNode }) {
  const orgs = useOrgs()
  const org = orgs.data?.find((o) => o.id === search.org) ?? orgs.data?.[0]
  const orgId = search.org ?? org?.id
  const levels = useSettingLevels(orgId, search.level, search.id)
  const ofLevel = useRouterState({ select: (s) => OF_A_LEVEL.test(s.location.pathname) })
  // The project's workspace is not known yet: never another one's rail meanwhile.
  if (orgs.isPending || (search.level === 'project' && levels.loading)) return <BrandedLoader />
  const { chosen } = levels
  const workspaceId = chosen?.at.workspaceId ?? (search.level === 'workspace' ? search.id : undefined)
  const inside = (
    <>
      {ofLevel
        ? chosen && <ThemeBinding at={chosen.at} />
        : <ThemeBinding at={search.org && org?.id === search.org ? { orgId: search.org } : undefined} />}
      <UnsavedGuard />
      <AreaLayout>{children}</AreaLayout>
    </>
  )
  return (
    <SettingsPlaceContext.Provider value={{ orgId, orgs: orgs.data ?? [], search, levels }}>
      {org ? <KbLayout orgId={org.id} workspaceId={workspaceId} standalone>{inside}</KbLayout> : <Shell palette={<Palette />} wide>{inside}</Shell>}
    </SettingsPlaceContext.Provider>
  )
}

function AreaLayout({ children }: { children: ReactNode }) {
  const phone = useIsPhone()
  const userId = useSession().data?.user?.id
  const path = useRouterState({ select: (s) => s.location.pathname.replace(/\/$/, '') })
  const menuKey = useRouterState({ select: (s) => s.location.state.settingsMenu })
  const { search } = useSettingsPlace()
  useEffect(() => {
    if (menuKey) keepForMenu(menuKey, search)
  }, [menuKey, search])
  // Another screen starts at its top.
  useLayoutEffect(() => {
    const box = contentBox()
    if (box) box.scrollTop = 0
  }, [path])
  useEffect(() => {
    // On the way out the address already names the next screen.
    if (userId && path.startsWith('/settings/')) rememberSettingsEntry(userId, path)
  }, [userId, path])
  // The screen is the same element at every width, so what is typed in it stays when the window changes. The phone has nothing beside it.
  return (
    <div className={phone ? undefined : styles.area} data-fill-box={phone ? undefined : ''}>
      {phone ? path !== '/settings' && <BackToMenu /> : <ScreenHeader title="Settings" tile={false} area />}
      <div className={phone ? undefined : styles.columns}>
        {!phone && (
          <div className={styles.side}>
            <SettingsMenu />
          </div>
        )}
        <div className={phone ? undefined : styles.screen}>
          {/* The strip names the area; each screen has its own title in the content. */}
          <TopBarContext.Provider value={null}>{children}</TopBarContext.Provider>
        </div>
      </div>
    </div>
  )
}

/** The phone's way from a screen back to the menu, whether or not it was opened from there. */
function BackToMenu() {
  const { orgId, search } = useSettingsPlace()
  const router = useRouter()
  const fromMenu = useRouterState({ select: (s) => s.location.state.settingsMenu })
  const header = useContext(PhoneHeaderContext)
  const link = (
    <Link className={header ? iconButtonLook() : `${buttonLook('quiet')} ${styles.back}`} aria-label={header ? 'Back to Settings' : undefined} to="/settings" search={{ ...search, org: orgId }} {...insideSettings} data-testid="settings-back"
      onClick={(e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
        requestHeadingFocus()
        if (!fromMenu) return
        e.preventDefault()
        router.history.back()
      }}>
      <ChevronLeftIcon size={header ? 20 : 16} />{!header && ' Settings'}
    </Link>
  )
  if (!header) return link
  return header.back && createPortal(link, header.back)
}

/** The phone's first screen of the area: the menu. */
export function SettingsMenuScreen() {
  useScreenTitle('Settings')
  return (
    <section aria-labelledby="settings-title" data-testid="settings-menu-screen">
      <AreaHeading id="settings-title" title="Settings" first />
      <SettingsMenu alone />
    </section>
  )
}
