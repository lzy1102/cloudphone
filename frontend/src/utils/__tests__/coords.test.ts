import { describe, it, expect } from 'vitest'
import { screenToDeviceWithObjectFit, getObjectFitContentRect } from '../coords'

function makeElement(width: number, height: number): HTMLElement {
  const el = document.createElement('div')
  vi.spyOn(el, 'getBoundingClientRect').mockReturnValue({
    width, height, top: 0, left: 0, bottom: height, right: width,
    x: 0, y: 0,
    toJSON: () => {},
  })
  return el
}

describe('getObjectFitContentRect', () => {
  it('contain fills width when container is wider than content', () => {
    // Container 400x200 (2:1), content 720x1280 (9:16 portrait)
    // Portrait content in a wide container: height constrained
    const el = makeElement(400, 200)
    const rect = getObjectFitContentRect(el, 720, 1280, 'contain')
    // Content height = container height = 200, width = 200*720/1280 = 112.5
    expect(rect.width).toBeCloseTo(112.5)
    expect(rect.height).toBe(200)
    // Horizontally centered: left = (400-112.5)/2
    expect(rect.left).toBeCloseTo(143.75)
    expect(rect.top).toBe(0)
  })

  it('contain fills height when container is taller than content', () => {
    // Container 200x400 (1:2), content 1280x720 (16:9 landscape)
    // Landscape content in a portrait container: width constrained
    const el = makeElement(200, 400)
    const rect = getObjectFitContentRect(el, 1280, 720, 'contain')
    // Content width = container width = 200, height = 200*720/1280 = 112.5
    expect(rect.width).toBe(200)
    expect(rect.height).toBeCloseTo(112.5)
    // Vertically centered
    expect(rect.left).toBe(0)
    expect(rect.top).toBeCloseTo(143.75)
  })

  it('cover fills width when container is wider than content', () => {
    const el = makeElement(400, 200)
    const rect = getObjectFitContentRect(el, 720, 1280, 'cover')
    // Content fills width = 400, height = 400*1280/720 = 711.111
    expect(rect.width).toBe(400)
    expect(rect.height).toBeCloseTo(711.111, 2)
    // Top = (200-711.111)/2 = -255.556
    expect(rect.top).toBeCloseTo(-255.556, 2)
  })

  it('cover fills height when container is taller than content', () => {
    const el = makeElement(200, 400)
    const rect = getObjectFitContentRect(el, 1280, 720, 'cover')
    // Content fills height = 400, width = 400*1280/720 = 711.111
    expect(rect.width).toBeCloseTo(711.111, 2)
    expect(rect.height).toBe(400)
    expect(rect.left).toBeCloseTo(-255.556, 2)
  })
})

describe('screenToDeviceWithObjectFit (contain mode)', () => {
  it('taps center of portrait video in wide container', () => {
    // 400x200 container, 720x1280 video (9:16), contain
    // Content area: 112.5x200, centered at left=143.75
    const el = makeElement(400, 200)

    // Tap center of content area (143.75 + 56.25, 0 + 100)
    const result = screenToDeviceWithObjectFit(200, 100, el, 720, 1280, 'contain')

    // Should map to center of device screen (360, 640)
    expect(result.x).toBe(5000) // 50% of 10000
    expect(result.y).toBe(5000)
  })

  it('taps top-left of portrait video', () => {
    const el = makeElement(400, 200)

    // Tap content top-left (143.75, 0)
    const result = screenToDeviceWithObjectFit(143.75, 0, el, 720, 1280, 'contain')

    expect(result.x).toBe(0) // 0% → left edge
    expect(result.y).toBe(0) // 0% → top edge
  })

  it('taps bottom-right of portrait video', () => {
    const el = makeElement(400, 200)

    // Tap content bottom-right (143.75 + 112.5, 200)
    const result = screenToDeviceWithObjectFit(256.25, 200, el, 720, 1280, 'contain')

    expect(result.x).toBe(10000) // 100% → right edge
    expect(result.y).toBe(10000) // 100% → bottom edge
  })

  it('taps outside content area returns zero', () => {
    const el = makeElement(400, 200)

    // Tap left of content area
    const result = screenToDeviceWithObjectFit(0, 100, el, 720, 1280, 'contain')

    // Outside content area → function returns { x: 0, y: 0 }
    expect(result.x).toBe(0)
    expect(result.y).toBe(0)
  })

  it('handles zero-size element gracefully', () => {
    const el = makeElement(0, 0)
    const result = screenToDeviceWithObjectFit(100, 100, el, 720, 1280, 'contain')
    expect(result).toEqual({ x: 0, y: 0 })
  })
})

describe('screenToDeviceWithObjectFit (cover mode)', () => {
  it('taps center of portrait video in wide container', () => {
    // 400x200 container, 720x1280 video (9:16), cover
    // Content area: 400x711.1, centered top=-255.55
    const el = makeElement(400, 200)

    // Tap center of VISIBLE area (200, 100)
    const result = screenToDeviceWithObjectFit(200, 100, el, 720, 1280, 'cover')

    // Should map to center of VISIBLE portion
    // Rel Y in visible area: 100 / 200 = 0.5
    // Rel Y in content: (100 + 255.55) / 711.1 = 0.5
    // This maps to device center
    expect(result.x).toBe(5000)
    expect(result.y).toBe(5000)
  })
})
