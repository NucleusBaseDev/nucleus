import { describe, expect, it } from 'vitest'
import { clampView, filling, fitScale, fitted, follow, onImage, pan, zoomAbout, type Frame } from './imageZoom'

const stage = { width: 1000, height: 600 }
const large: Frame = { image: { width: 2000, height: 1800 }, stage }
const small: Frame = { image: { width: 200, height: 100 }, stage }

describe('fit', () => {
  it('shows the whole of an image larger than the stage, by its tighter side', () => {
    expect(fitScale(large)).toBeCloseTo(1 / 3)
    expect(fitScale({ image: { width: 4000, height: 300 }, stage })).toBe(0.25)
  })

  it('never enlarges a small image', () => {
    expect(fitted(small)).toEqual({ scale: 1, x: 0, y: 0 })
  })
})

it('draws a drawing without a size of its own as large as the stage allows', () => {
  expect(filling({ image: { width: 300, height: 150 }, stage })).toEqual({ width: 1000, height: 500 })
  expect(filling({ image: { width: 3000, height: 3000 }, stage })).toEqual({ width: 600, height: 600 })
})

describe('zoom about a point', () => {
  it('keeps what is under the pointer there', () => {
    // At a third of its size the image's own point (300, 150) is at (100, 50).
    expect(zoomAbout(fitted(large), 1, { x: 100, y: 50 }, large)).toEqual({ scale: 1, x: -200, y: -100 })
  })

  it('stops at the edge of the image rather than leave a gap', () => {
    const wide: Frame = { image: { width: 2000, height: 700 }, stage }
    const view = zoomAbout(fitted(wide), 1, { x: 500, y: 175 }, wide)
    expect(view).toEqual({ scale: 1, x: -500, y: -50 })
  })

  it('stays between the fitted size and four times the real size', () => {
    expect(zoomAbout(fitted(large), 0.01, { x: 0, y: 0 }, large).scale).toBeCloseTo(1 / 3)
    expect(zoomAbout(fitted(large), 50, { x: 0, y: 0 }, large).scale).toBe(4)
  })
})

describe('pan', () => {
  it('moves up to the edges of the image', () => {
    const real = { scale: 1, x: 0, y: 0 }
    expect(pan(real, { x: 120, y: -80 }, large)).toEqual({ scale: 1, x: 120, y: -80 })
    expect(pan(real, { x: 9000, y: -9000 }, large)).toEqual({ scale: 1, x: 500, y: -600 })
  })

  it('leaves an image that fits in the middle', () => {
    expect(pan(fitted(small), { x: 50, y: 50 }, small)).toEqual({ scale: 1, x: 0, y: 0 })
  })

  it('comes back inside the edges when the stage grows', () => {
    expect(clampView({ scale: 1, x: 500, y: 600 }, { ...large, stage: { width: 1800, height: 1000 } })).toEqual({ scale: 1, x: 100, y: 400 })
  })
})

describe('pinch', () => {
  const from = [{ x: -50, y: 0 }, { x: 50, y: 0 }]

  it('zooms by how far the fingers move apart, around the point between them', () => {
    expect(follow({ scale: 1, x: 0, y: 0 }, from, [{ x: -100, y: 0 }, { x: 100, y: 0 }], large)).toEqual({ scale: 2, x: 0, y: 0 })
  })

  it('moves the image with the fingers', () => {
    expect(follow({ scale: 1, x: 0, y: 0 }, from, [{ x: -20, y: 40 }, { x: 80, y: 40 }], large)).toEqual({ scale: 1, x: 30, y: 40 })
  })

  it('may enlarge a small image', () => {
    expect(follow(fitted(small), from, [{ x: -150, y: 0 }, { x: 150, y: 0 }], small).scale).toBe(3)
  })

  it('survives two fingers on one point', () => {
    expect(follow(fitted(small), [from[0], from[0]], from, small).scale).toBe(4)
  })
})

it('tells the image from the space around it', () => {
  expect(onImage({ x: 99, y: -49 }, fitted(small), small)).toBe(true)
  expect(onImage({ x: 101, y: 0 }, fitted(small), small)).toBe(false)
  expect(onImage({ x: 0, y: 51 }, fitted(small), small)).toBe(false)
})
