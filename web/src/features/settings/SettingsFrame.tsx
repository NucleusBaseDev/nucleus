import type { ReactNode } from 'react'
import { useOrgs } from '../../data/queries'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { Shell } from '../../ui/Shell'
import { KbLayout } from '../kb/KbLayout'

/**
 * A personal settings screen: inside the app frame with the rail of the
 * organization the avatar menu was opened in (else the first), or in the
 * plain shell when there is none.
 */
export function SettingsFrame({ orgId, children }: { orgId?: string; children: ReactNode }) {
  const orgs = useOrgs()
  if (orgs.isPending) return <BrandedLoader />
  const org = orgs.data?.find((o) => o.id === orgId) ?? orgs.data?.[0]
  if (!org) return <Shell>{children}</Shell>
  return (
    <KbLayout orgId={org.id} standalone>
      {children}
    </KbLayout>
  )
}
