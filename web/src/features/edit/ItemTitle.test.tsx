import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import type { RefObject } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ItemTitle } from './ItemTitle'

afterEach(cleanup)

const noRefusals = () => () => {}

/** An issue title in edit mode, its field, and a way to rename the item elsewhere. */
function editing(value = 'Old title') {
  const onSave = vi.fn()
  const commitRef: RefObject<() => void> = { current: () => {} }
  const title = (v: string, on = true) => (
    <ItemTitle kind="issue" value={v} editing={on} onSave={onSave} onRefused={noRefusals} commitRef={commitRef} onEnter={() => {}} />
  )
  const view = render(title(value))
  const field = screen.getByRole('textbox', { name: 'Issue title' }) as HTMLTextAreaElement
  return {
    ...view,
    field,
    onSave,
    commitRef,
    type: (v: string) => fireEvent.change(field, { target: { value: v, selectionStart: v.length, selectionEnd: v.length } }),
    renamedElsewhere: (v: string) => view.rerender(title(v)),
    endEditing: () => view.rerender(title('Newer title', false)),
  }
}

describe('a draft with no real change', () => {
  it.each([
    ['leaving the field', (t: ReturnType<typeof editing>) => fireEvent.blur(t.field)],
    ['⌘S', (t: ReturnType<typeof editing>) => act(() => t.commitRef.current())],
    ['closing the tab', () => act(() => void window.dispatchEvent(new Event('pagehide')))],
    ['leaving the screen', (t: ReturnType<typeof editing>) => t.unmount()],
  ])('never overwrites a newer name on %s', (_, leave) => {
    const t = editing()
    t.type('Old title ')
    t.renamedElsewhere('Newer title')
    leave(t)
    expect(t.onSave).not.toHaveBeenCalled()
  })

  it('stays one after it has matched a newer name, through the next rename', () => {
    const t = editing()
    t.type('Old title ')
    t.renamedElsewhere('Newer')
    t.type('Newer ')
    act(() => t.commitRef.current())
    t.renamedElsewhere('Newest')
    fireEvent.blur(t.field)
    expect(t.onSave).not.toHaveBeenCalled()
  })

  it('is not sent when edit mode ends', () => {
    const t = editing()
    t.type('Old title ')
    t.renamedElsewhere('Newer title')
    t.endEditing()
    expect(t.onSave).not.toHaveBeenCalled()
  })

  it('shows the newer name once the field is left', () => {
    const t = editing()
    t.type('  Old title')
    t.renamedElsewhere('Newer title')
    fireEvent.blur(t.field)
    expect(t.field.value).toBe('Newer title')
  })

  it('keeps the space being typed after ⌘S, so typing carries on', () => {
    const t = editing()
    t.type('Old title ')
    act(() => t.commitRef.current())
    expect(t.field.value).toBe('Old title ')
    t.type('Old title two')
    fireEvent.blur(t.field)
    expect(t.onSave).toHaveBeenCalledExactlyOnceWith('Old title two', { keepalive: false })
  })
})

describe('a real edit', () => {
  it('is saved over a rename made elsewhere', () => {
    const t = editing()
    t.type('Mine')
    t.renamedElsewhere('Newer title')
    fireEvent.blur(t.field)
    expect(t.onSave).toHaveBeenCalledExactlyOnceWith('Mine', { keepalive: false })
  })

  it('is sent with keepalive when the tab closes', () => {
    const t = editing()
    t.type('Mine')
    act(() => void window.dispatchEvent(new Event('pagehide')))
    expect(t.onSave).toHaveBeenCalledExactlyOnceWith('Mine', { keepalive: true })
  })

  it('can put back an earlier name after a save', () => {
    const t = editing()
    t.type('Mine')
    act(() => t.commitRef.current())
    t.renamedElsewhere('Mine')
    t.type('Old title')
    fireEvent.blur(t.field)
    expect(t.onSave.mock.calls.map((c) => c[0])).toEqual(['Mine', 'Old title'])
  })
})
