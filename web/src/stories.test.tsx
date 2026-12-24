import { composeStories, composeStory, setProjectAnnotations, type Meta, type StoryFn } from '@storybook/react-vite'
import { act } from '@testing-library/react'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import preview from '../.storybook/preview'

// Opens every story in light and dark, and plays the ones that act.
// `storybook build` only compiles stories: one that throws, logs a React
// error or asks a real server for something fails here, by its name.

type StoryFile = { default: Meta } & Record<string, StoryFn | Meta>

const files = import.meta.glob<StoryFile>('./**/*.stories.tsx', { eager: true })
const annotations = setProjectAnnotations(preview)
const network = vi.fn(async (input: RequestInfo | URL): Promise<Response> => {
  throw new Error(`no network in stories: ${input instanceof Request ? input.url : input}`)
})

beforeAll(async () => {
  vi.stubGlobal('fetch', network)
  // Installs the pretend server in front of the network.
  await annotations.beforeAll?.()
})

let phone = false
let errors: unknown[][]
beforeEach(() => {
  network.mockClear()
  errors = []
  vi.spyOn(console, 'error').mockImplementation((...args) => void errors.push(args))
  // jsdom has no layout: a story in a phone viewport gets the phone's answer.
  vi.stubGlobal('matchMedia', (query: string) => Object.assign(new EventTarget(), { media: query, matches: phone && query === '(width < 600px)' }))
})
afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
})

it('finds the stories', () => {
  expect(Object.keys(files)).toContain('./ui/Confirm.stories.tsx')
})

describe.each(['light', 'dark'])('%s', (theme) => {
  for (const [file, stories] of Object.entries(files)) {
    describe(file.slice(2), () => {
      const composed: Record<string, ReturnType<typeof composeStory>> = composeStories(stories, { initialGlobals: { ...preview.initialGlobals, theme } })
      it.each(Object.entries(composed))('%s', async (_, story) => {
        phone = /^mobile/.test((story.globals.viewport as { value?: string } | undefined)?.value ?? '')
        await story.run()
        // Lets the answers of the pretend server arrive and render.
        await act(() => new Promise<void>((done) => setTimeout(done)))
        expect(document.documentElement.dataset.theme).toBe(theme)
        // More than the empty element the story is drawn in.
        expect(document.body.querySelectorAll('*').length).toBeGreaterThan(1)
        expect(errors.map((e) => e.map(String).join(' '))).toEqual([])
        expect(network).not.toHaveBeenCalled()
      })
    })
  }
})
