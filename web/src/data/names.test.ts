import { describe, expect, it, vi } from 'vitest'
import { titleProblem } from './issues'
import { nameProblem } from './kb'
import { capEdit, MAX_NAME_LENGTH, nameLength, trimName } from './names'

const a = (n: number) => 'a'.repeat(n)
/** The edit that puts `text` into `prev` between two offsets, the caret after it. */
const insert = (prev: string, text: string, from = prev.length, to = from) => capEdit(prev, prev.slice(0, from) + text + prev.slice(to), from + text.length)
// One character to a reader: five code points.
const FAMILY = '👨‍👩‍👧'
// q with a combining acute has no precomposed form: two code points.
const Q = 'q́'

describe('measuring a name as the server does', () => {
  it('counts NFC code points without surrounding space or format characters', () => {
    expect(nameLength(`  ${a(50)}\u0085​ `)).toBe(50)
    expect(nameLength('é'.repeat(50))).toBe(50)
    expect(nameLength('😀'.repeat(50))).toBe(50)
    expect(nameLength(FAMILY)).toBe(5)
    expect(trimName('\u0085 name ﻿')).toBe('name')
  })

  it('names and titles share the measure', () => {
    for (const check of [nameProblem, titleProblem]) {
      expect(check(`\u0085${a(50)} `)).toBeNull()
      expect(check(a(51))).toMatch(/up to 50 characters/)
      expect(check('\u0085')).not.toBeNull()
    }
  })
})

describe('a capped edit', () => {
  it('accepts what fits, surrounding space aside', () => {
    expect(insert(a(49), 'b')).toEqual({ value: `${a(49)}b`, caret: 50, refused: false })
    expect(insert(a(50), ' ')).toEqual({ value: `${a(50)} `, caret: 51, refused: false })
    expect(insert('é'.repeat(49), 'é').refused).toBe(false)
  })

  it('refuses the 51st character, at the end and in the middle', () => {
    expect(insert(a(50), 'b')).toEqual({ value: a(50), caret: 50, refused: true })
    expect(insert(a(50), 'b', 10)).toEqual({ value: a(50), caret: 10, refused: true })
    expect(insert(`${a(50)} `, 'b')).toEqual({ value: `${a(50)} `, caret: 51, refused: true })
  })

  it('pastes what fits', () => {
    expect(insert(a(45), 'bcdefghij')).toEqual({ value: `${a(45)}bcdef`, caret: 50, refused: true })
    expect(insert(a(48), '123456', 5)).toEqual({ value: `${a(5)}12${a(43)}`, caret: 7, refused: true })
    // Over a selection: the selected text makes room.
    expect(insert(a(50), 'xyzw', 0, 2)).toEqual({ value: `xy${a(48)}`, caret: 2, refused: true })
  })

  it('never splits a character: emoji sequences and combining marks go in whole or not at all', () => {
    expect(insert(a(46), FAMILY)).toEqual({ value: a(46), caret: 46, refused: true })
    expect(insert(a(45), `${FAMILY}x`)).toEqual({ value: `${a(45)}${FAMILY}`, caret: 45 + FAMILY.length, refused: true })
    expect(insert(a(47), `😀${Q}${Q}`)).toEqual({ value: `${a(47)}😀${Q}`, caret: 47 + 2 + Q.length, refused: true })
    // A mark typed after the 50th character would change that character: refused whole.
    expect(insert(`${a(49)}q`, '́')).toEqual({ value: `${a(49)}q`, caret: 50, refused: true })
    expect(insert(`${a(49)}👍`, '🏽').value).toBe(`${a(49)}👍`)
    // One that composes into a single code point still fits.
    expect(insert(`${a(49)}e`, '́').refused).toBe(false)
  })

  it('never splits a surrogate pair shared by what it replaces', () => {
    const prev = `${a(49)}😀`
    // 😁 shares its first UTF-16 unit with 😀: replaced by "😁b", only 😁 fits.
    expect(insert(prev, '😁b', 49, prev.length)).toEqual({ value: `${a(49)}😁`, caret: 51, refused: true })
  })

  it('refuses a paste of which nothing fits without removing the selection', () => {
    expect(insert(a(50), FAMILY, 0, 1)).toEqual({ value: a(50), caret: 1, refused: true })
  })

  it('always allows removing, also from a value already over the cap', () => {
    expect(capEdit(a(60), a(59), 59)).toEqual({ value: a(59), caret: 59, refused: false })
    expect(capEdit(a(60), a(61), 61).value).toBe(a(60))
    expect(MAX_NAME_LENGTH).toBe(50)
  })
})

describe('without Intl.Segmenter', () => {
  it('still caps a name, by code point', async () => {
    vi.stubGlobal('Intl', Object.create(Intl, { Segmenter: { value: undefined } }))
    vi.resetModules()
    try {
      const fallback = await import('./names')
      expect(fallback.capEdit(a(49), `${a(49)}bc`, 51)).toEqual({ value: `${a(49)}b`, caret: 50, refused: true })
    } finally {
      vi.unstubAllGlobals()
      vi.resetModules()
    }
  })
})

