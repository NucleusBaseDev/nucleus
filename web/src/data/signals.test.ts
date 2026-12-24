import { expect, it, vi } from 'vitest'
import { Signals } from './signals'

it('moves the version on before it tells the listeners, until they leave', () => {
  const signals = new Signals<string>()
  const versions: number[] = []
  const off = signals.subscribe(() => versions.push(signals.snapshot()))
  signals.notify()
  signals.notify()
  off()
  signals.notify()
  expect(versions).toEqual([1, 2])
  expect(signals.snapshot()).toBe(3)
})

it('sends events to event listeners only, without a new version', () => {
  const signals = new Signals<string>()
  const changed = vi.fn(), heard = vi.fn()
  signals.subscribe(changed)
  const off = signals.onEvent(heard)
  signals.emit('refused')
  off()
  signals.emit('later')
  expect(heard).toHaveBeenCalledExactlyOnceWith('refused')
  expect(changed).not.toHaveBeenCalled()
  expect(signals.snapshot()).toBe(0)
})
