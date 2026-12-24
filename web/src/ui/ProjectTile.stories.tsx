import type { Meta, StoryObj } from '@storybook/react-vite'
import { ProjectTile } from './ProjectTile'

const meta = { component: ProjectTile, args: { projectId: 'story-project' } } satisfies Meta<typeof ProjectTile>
export default meta
type Story = StoryObj<typeof meta>

export const Plain: Story = {}

/** For a project that doesn't exist yet. */
export const Dashed: Story = { args: { dashed: true } }

/** Each project keeps the colour its id gives it. */
export const Colors: Story = {
  render: () => (
    <div style={{ display: 'flex', gap: 8 }}>
      {['a', 'b', 'c', 'd', 'e', 'f'].map((id) => <ProjectTile key={id} projectId={id} />)}
    </div>
  ),
}
