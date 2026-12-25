// @vitest-environment jsdom
import { act, cleanup, render, screen } from '@testing-library/react'
import { DropdownMenu } from 'radix-ui'
import { afterEach, expect, it, vi } from 'vitest'
import { FilterPicker } from './FilterPicker'
import { PickerMenu } from './PickerMenu'
import { SteadyMenuContent } from './SteadyMenu'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

const options = [{ value: 'one', name: 'One' }]

function Menu({ kind, open }: { kind: string; open: boolean }) {
  const props = { label: 'Choice', testId: 'picker', options, open, onChoose: vi.fn(), onOpenChange: vi.fn() }
  if (kind === 'PickerMenu') return (
    <PickerMenu {...props} current="one" triggerProps={{}} onCloseAutoFocus={vi.fn()}>Open</PickerMenu>
  )
  if (kind === 'SteadyMenu') return (
    <DropdownMenu.Root open={open}>
      <DropdownMenu.Trigger>Open</DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <SteadyMenuContent onCloseAutoFocus={vi.fn()}>
          <DropdownMenu.Item>One</DropdownMenu.Item>
        </SteadyMenuContent>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
  const trigger = <button>Open</button>
  return kind === 'FilterPicker' ? (
    <FilterPicker {...props} selected={[]} placeholder="Find">{trigger}</FilterPicker>
  ) : (
    <FilterPicker {...props} selected={[]} placeholder="Find" anchor={trigger} returnFocus={() => screen.getByText('Open')} />
  )
}

for (const kind of ['PickerMenu', 'SteadyMenu', 'FilterPicker', 'anchored FilterPicker']) {
  it.each([false, true])(kind + ' restores focus only when it has not moved on (moved = %s)', async (moved) => {
    vi.useFakeTimers()
    const view = (open: boolean) => <><Menu kind={kind} open={open} /><button>Next</button></>
    const { rerender } = render(view(true))
    const inside = screen.queryByRole('combobox') ?? screen.getByRole('menu')
    act(() => inside.focus())
    rerender(view(false))
    // Radix returns focus on a timer. Another control can take focus first.
    const next = screen.getByText('Next')
    if (moved) next.focus()
    await act(async () => { await vi.runOnlyPendingTimersAsync() })
    expect(document.activeElement).toBe(moved ? next : screen.getByText('Open'))
  })
}
