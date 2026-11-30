import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { Lockup, Logo } from './Logo'

afterEach(cleanup)

describe('Logo', () => {
  it('draws the Core N geometry on the 48u grid', () => {
    const { container } = render(<Logo size={32} />)
    const svg = container.querySelector('svg')!
    expect(svg.getAttribute('viewBox')).toBe('0 0 48 48')
    expect(svg.getAttribute('width')).toBe('32')
    expect(svg.getAttribute('aria-hidden')).toBe('true')
    const path = svg.querySelector('path.logo-n')!
    expect(path.getAttribute('d')).toBe('M13 37V11l22 26V11')
    expect(path.getAttribute('stroke-width')).toBe('7.5')
    expect(svg.querySelector('mask circle')!.getAttribute('r')).toBe('8.4')
    expect(svg.querySelector('circle.logo-core')!.getAttribute('r')).toBe('4.8')
    expect(svg.querySelector('circle.logo-halo')!.getAttribute('r')).toBe('7.6')
    const grad = svg.querySelector('linearGradient')!
    expect([grad.getAttribute('x1'), grad.getAttribute('y1'), grad.getAttribute('x2'), grad.getAttribute('y2')]).toEqual([
      '6',
      '4',
      '42',
      '44',
    ])
  })

  it('gives every instance its own gradient and mask ids', () => {
    const { container } = render(
      <>
        <Logo />
        <Lockup />
        <Lockup size={32} variant="login" />
      </>,
    )
    const ids = [...container.querySelectorAll('linearGradient, mask')].map((el) => el.id)
    expect(new Set(ids).size).toBe(6)
    for (const svg of container.querySelectorAll('svg')) {
      const mask = svg.querySelector('mask')!.id
      const grad = svg.querySelector('linearGradient')!.id
      expect(svg.querySelector('g[mask]')!.getAttribute('mask')).toBe(`url(#${mask})`)
      expect(svg.querySelector('path')!.getAttribute('stroke')).toBe(`url(#${grad})`)
    }
  })

  it('is an image with a name only when labelled', () => {
    render(<Logo label="NUCLEUS" />)
    expect(screen.getByRole('img', { name: 'NUCLEUS' })).toBeTruthy()
  })

  it('combines the mark and accessible wordmark in one SVG with the established spacing', () => {
    const { container } = render(<Lockup size={32} />)
    const lockup = screen.getByRole('img', { name: 'Nucleus' })
    expect(lockup.tagName.toLowerCase()).toBe('svg')
    expect(container.querySelectorAll('svg')).toHaveLength(1)
    expect(lockup.querySelector('.logo-n')).toBeTruthy()
    const wordmark = lockup.querySelector('text')!
    expect(wordmark.textContent).toBe('NUCLEUS')
    expect(Number(wordmark.getAttribute('x'))).toBeCloseTo(32 * 1.4)
  })

  it('keeps login and loader sizes distinct and can hide a decorative lockup', () => {
    const { container } = render(<><Lockup size={32} variant="login" /><Lockup size={36} variant="loader" decorative /></>)
    const lockups = container.querySelectorAll('svg')
    expect(lockups).toHaveLength(2)
    expect(lockups[0].querySelector('text')!.getAttribute('x')).toBe('45')
    expect(lockups[1].querySelector('text')!.getAttribute('x')).toBe('48')
    expect(lockups[1].getAttribute('aria-hidden')).toBe('true')
    expect(screen.getAllByRole('img', { name: 'Nucleus' })).toHaveLength(1)
  })
})
