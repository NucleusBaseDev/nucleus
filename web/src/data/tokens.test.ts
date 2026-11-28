import { describe, expect, it } from 'vitest'
import { tokenNameProblem } from './tokens'

describe('tokenNameProblem', () => {
  it('counts the name as the server does, in NFC characters', () => {
    const decomposed = 'é'
    expect(tokenNameProblem(decomposed.repeat(80))).toBeNull()
    expect(tokenNameProblem(decomposed.repeat(81))).toBe('Names can be up to 80 characters.')
  })
})
