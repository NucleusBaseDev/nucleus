import type { Decorator, Meta, StoryObj } from '@storybook/react-vite'
import { AT, signedIn, withRouter } from '../../.storybook/decorators'
import { ApiError } from '../data/client'
import { KbContext, type KbCtx } from '../data/kbContext'
import { NotFound } from './NotFound'

const ws = { id: AT.workspaceId!, name: 'Workshop', kbEnabled: true, kbId: 'story-kb', homeFolderId: 'story-home' }
const kb: KbCtx = { orgId: AT.orgId!, ws, org: { id: AT.orgId!, name: 'Story space', mode: 'team', rootAccess: false, workspaces: [ws] } }
const inOrg: Decorator = (Story) => (
  <KbContext.Provider value={kb}>
    <Story />
  </KbContext.Provider>
)

const meta = { component: NotFound, decorators: [inOrg, signedIn(), withRouter] } satisfies Meta<typeof NotFound>
export default meta
type Story = StoryObj<typeof meta>

export const Issue: Story = { args: { item: 'issue' } }

/** For someone who may restore it; anyone else sees the same as for a missing one. */
export const InTheTrash: Story = {
  args: { item: 'page', error: new ApiError(410, 'trashed', 'page is in the trash', { workspaceId: ws.id, trashUnitId: 'story-unit' }) },
}

/** Someone without an organization has no Today and no search. */
export const OutsideAnOrganization: Story = {
  decorators: [
    (Story) => (
      <KbContext.Provider value={null}>
        <Story />
      </KbContext.Provider>
    ),
  ],
}
