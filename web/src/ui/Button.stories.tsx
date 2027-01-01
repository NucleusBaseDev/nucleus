import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { Button, IconButton } from './Button'
import { buttonLook, iconButtonLook, type ButtonKind, type ButtonSize } from './buttonLook'
import { ChevronDownIcon, CloseIcon, GearIcon, PlusIcon } from './icons'
import { Kbd } from './Kbd'

const KINDS: [ButtonKind, string][] = [['main', 'New issue'], ['normal', 'Filter'], ['quiet', 'Edit'], ['delete', 'Move to trash']]
const SIZES: ButtonSize[] = ['normal', 'small']

const row = { alignItems: 'center', display: 'flex', flexWrap: 'wrap', gap: 20, padding: 12 } as const

const meta = {
  component: Button,
  subcomponents: { IconButton },
  args: { children: 'Save', onClick: fn() },
} satisfies Meta<typeof Button>
export default meta
type Story = StoryObj<typeof meta>

/** main, normal, quiet and delete, in both sizes. */
export const Kinds: Story = {
  render: () => (
    <>
      {SIZES.map((size) => (
        <div key={size} style={row}>
          {KINDS.map(([kind, words]) => <Button key={kind} kind={kind} size={size}>{words}</Button>)}
        </div>
      ))}
    </>
  ),
}

export const WithGlyphAndKey: Story = {
  render: () => (
    <>
      {SIZES.map((size) => (
        <div key={size} style={row}>
          <Button kind="main" size={size}><PlusIcon size={14} /> New issue</Button>
          <Button size={size}>Sort <ChevronDownIcon size={12} /></Button>
          <Button kind="quiet" size={size}>Edit <Kbd aria-hidden="true">E</Kbd></Button>
        </div>
      ))}
    </>
  ),
}

/** A filter that filters, and a button with two states. */
export const On: Story = {
  render: () => (
    <div style={row}>
      {SIZES.map((size) => <Button key={size} size={size} on>Any project</Button>)}
      {SIZES.map((size) => <Button key={size} size={size} aria-pressed="true">Unlock</Button>)}
    </div>
  ),
}

/** The same look for every kind, and the reason for a screen reader. */
export const Unavailable: Story = {
  args: { onClick: fn() },
  render: ({ onClick }) => (
    <div style={row}>
      {KINDS.map(([kind, words]) => <Button key={kind} kind={kind} unavailable="Choose a project first." onClick={onClick}>{words}</Button>)}
      <Button disabled>Older</Button>
    </div>
  ),
  play: async ({ args, canvasElement }) => {
    const first = within(canvasElement).getByRole('button', { name: 'New issue' })
    await userEvent.click(first)
    await expect(args.onClick).not.toHaveBeenCalled()
    await expect(first).toHaveFocus()
    await expect(first).toHaveAccessibleDescription('Choose a project first.')
  },
}

/** Each keeps its kind, and its width when it changes its words. */
export const Busy: Story = {
  render: () => (
    <>
      {[false, true].map((busy) => (
        <div key={String(busy)} style={row}>
          {KINDS.map(([kind, words]) => <Button key={kind} kind={kind} busy={busy} busyLabel="Saving…">{words}</Button>)}
        </div>
      ))}
    </>
  ),
  play: async ({ canvasElement }) => {
    const [before, after] = [...canvasElement.querySelectorAll('div > button')].reduce<Element[][]>((rows, b, i) => (rows[i < KINDS.length ? 0 : 1].push(b), rows), [[], []])
    for (const [i, b] of before.entries()) await expect(after[i].getBoundingClientRect().width).toBeCloseTo(b.getBoundingClientRect().width, 0)
  },
}

/** Only a glyph: always with a name. */
export const Icons: Story = {
  render: () => (
    <>
      {SIZES.map((size) => (
        <div key={size} style={row}>
          <IconButton size={size} aria-label="Close"><CloseIcon size={14} /></IconButton>
          <IconButton size={size} aria-label="Settings, open" on><GearIcon size={16} /></IconButton>
          <IconButton size={size} aria-label="Next issue"><Kbd aria-hidden="true">J</Kbd><ChevronDownIcon size={15} /></IconButton>
          <IconButton size={size} aria-label="Move down" unavailable="Last here."><ChevronDownIcon size={15} /></IconButton>
          <IconButton size={size} aria-label="Delete" busy><CloseIcon size={14} /></IconButton>
        </div>
      ))}
    </>
  ),
}

/** What isn't a button element takes the look from buttonLook() and iconButtonLook(). */
export const Links: Story = {
  render: () => (
    <div style={row}>
      <a className={buttonLook('main')} href="#today">Go to Today</a>
      <a className={buttonLook()} href="#search">Search</a>
      <a className={buttonLook('quiet', 'small')} href="#all">Show all</a>
      <a className={iconButtonLook()} href="#settings" aria-label="Settings"><GearIcon size={16} /></a>
    </div>
  ),
}
