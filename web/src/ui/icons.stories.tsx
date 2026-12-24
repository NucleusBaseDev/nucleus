import type { Meta, StoryObj } from '@storybook/react-vite'
import * as icons from './icons'

const meta = { args: { size: 16 }, argTypes: { size: { control: { type: 'range', min: 12, max: 48 } } } } satisfies Meta<{ size: number }>
export default meta

/** Every icon by its name. Icons are decorative: the control that holds one carries the name. */
export const All: StoryObj<{ size: number }> = {
  render: ({ size }) => (
    <ul style={{ display: 'grid', gap: 16, gridTemplateColumns: 'repeat(auto-fill, minmax(180px, 1fr))', listStyle: 'none', padding: 0 }}>
      {Object.entries(icons).map(([name, Icon]) => (
        <li key={name} style={{ alignItems: 'center', display: 'flex', gap: 8 }}>
          <Icon size={size} /> {name}
        </li>
      ))}
    </ul>
  ),
}
