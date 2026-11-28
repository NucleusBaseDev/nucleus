import { getSchema } from '@tiptap/core'
import { DOMParser, DOMSerializer } from '@tiptap/pm/model'
import { expect, it } from 'vitest'
import { schemaExtensions } from './schema'

const schema = getSchema(schemaExtensions())

function roundTrip(src: string) {
  const node = schema.nodes.image.create({ src, alt: 'Diagram', title: '' })
  const holder = document.createElement('div')
  holder.appendChild(DOMSerializer.fromSchema(schema).serializeNode(node))
  const img = holder.querySelector('img')!
  const parsed = DOMParser.fromSchema(schema).parse(holder)
  let back: string | undefined
  parsed.descendants((n) => {
    if (n.type.name === 'image') back = n.attrs.src as string
  })
  return { img, back }
}

it('renders an uploaded image src as data-src only, and parses it back', () => {
  const src = 'nucleus://file/019a0000-0000-7000-8000-0000000000f1'
  const { img, back } = roundTrip(src)
  expect(img.hasAttribute('src')).toBe(false)
  expect(img.getAttribute('data-src')).toBe(src)
  expect(back).toBe(src)
})

it('keeps an https image src as src', () => {
  const src = 'https://example.com/a.png'
  const { img, back } = roundTrip(src)
  expect(img.getAttribute('src')).toBe(src)
  expect(img.hasAttribute('data-src')).toBe(false)
  expect(back).toBe(src)
})
