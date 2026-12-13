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

it('makes an image of an https <img> from web HTML only', () => {
  const holder = document.createElement('div')
  holder.innerHTML = '<p>a<img src="https://e.com/a.png" alt="A"></p><img src="http://e.com/b.png"><img src="data:image/png;base64,AA"><img src="nucleus://file/019a0000-0000-7000-8000-0000000000f1">'
  const srcs: string[] = []
  DOMParser.fromSchema(schema).parse(holder).descendants((n) => {
    if (n.type.name === 'image') srcs.push(n.attrs.src as string)
  })
  expect(srcs).toEqual(['https://e.com/a.png'])
})

it('leaves out tracking pixels and spacers (width or height of 2 or less)', () => {
  const holder = document.createElement('div')
  holder.innerHTML =
    '<p><img src="https://e.com/px.gif" width="1" height="1"><img src="https://e.com/s.gif" height="2px"><img src="https://e.com/w.gif" width="0"><img src="https://e.com/big.png" width="300" height="200"><img src="https://e.com/pct.png" width="100%"></p>'
  const srcs: string[] = []
  DOMParser.fromSchema(schema).parse(holder).descendants((n) => {
    if (n.type.name === 'image') srcs.push(n.attrs.src as string)
  })
  expect(srcs).toEqual(['https://e.com/big.png', 'https://e.com/pct.png'])
})
