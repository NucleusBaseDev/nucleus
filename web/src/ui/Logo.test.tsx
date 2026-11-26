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
        <Logo />
      </>,
    )
    const ids = [...container.querySelectorAll('linearGradient, mask')].map((el) => el.id)
    expect(new Set(ids).size).toBe(4)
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

  it('lockup keeps the clear space in mark units', () => {
    const { container } = render(<Lockup size={32} />)
    const lockup = container.querySelector<HTMLElement>('.lockup')!
    expect(lockup.style.gap).toBe('12.8px')
    expect(lockup.style.padding).toBe('')
    expect(lockup.textContent).toBe('Nucleus')
  })
})
