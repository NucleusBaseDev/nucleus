import type { ReactNode } from 'react'
import { useOrgs } from '../../data/queries'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { ThemeBinding } from '../../ui/ThemeBinding'
import { Shell } from '../../ui/Shell'
import { KbLayout } from '../kb'
import { Palette } from '../palette'

/**
 * A personal settings screen: inside the app frame with the rail of the
 * organization the avatar menu was opened in (else the first), or in the
 * plain shell when there is none.
 */
export function SettingsFrame({ orgId, children, levelSettings }: { orgId?: string; children: ReactNode; levelSettings?: boolean }) {
  const orgs = useOrgs()
  if (orgs.isPending) return <BrandedLoader />
  const org = orgs.data?.find((o) => o.id === orgId) ?? orgs.data?.[0]
  const theme = !levelSettings && <ThemeBinding at={orgId && org?.id === orgId ? { orgId } : undefined} />
  if (!org) return <Shell palette={<Palette />}>{theme}{children}</Shell>
  return (
    <KbLayout orgId={org.id} standalone>
      {theme}
      {children}
    </KbLayout>
  )
}
