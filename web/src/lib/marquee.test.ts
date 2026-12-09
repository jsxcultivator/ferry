import { describe, expect, it } from 'vitest'
import { rectFromPoints, rectsIntersect, isMarqueeDrag, hitTestRects, gridIndexFromDelta } from './marquee'

describe('rectFromPoints', () => {
  it('normalizes drags in any direction', () => {
    expect(rectFromPoints(10, 10, 0, 0)).toEqual({ x: 0, y: 0, w: 10, h: 10 })
    expect(rectFromPoints(0, 0, 10, 20)).toEqual({ x: 0, y: 0, w: 10, h: 20 })
  })
})

describe('rectsIntersect', () => {
  it('detects overlap', () => {
    expect(rectsIntersect({ x: 0, y: 0, w: 10, h: 10 }, { x: 5, y: 5, w: 10, h: 10 })).toBe(true)
  })
  it('detects disjoint rects', () => {
    expect(rectsIntersect({ x: 0, y: 0, w: 10, h: 10 }, { x: 20, y: 20, w: 10, h: 10 })).toBe(false)
  })
  it('touching edges do not count as overlap', () => {
    expect(rectsIntersect({ x: 0, y: 0, w: 10, h: 10 }, { x: 10, y: 0, w: 10, h: 10 })).toBe(false)
  })
})

describe('isMarqueeDrag', () => {
  it('ignores sub-threshold movement (treated as a click)', () => {
    expect(isMarqueeDrag(0, 0, 1, 1)).toBe(false)
  })
  it('flags real drags', () => {
    expect(isMarqueeDrag(0, 0, 10, 0)).toBe(true)
  })
})

describe('hitTestRects', () => {
  it('returns only intersecting keys', () => {
    const rows = [
      { key: 'a', rect: { x: 0, y: 0, w: 10, h: 10 } },
      { key: 'b', rect: { x: 100, y: 100, w: 10, h: 10 } },
    ]
    expect(hitTestRects({ x: 0, y: 0, w: 5, h: 5 }, rows)).toEqual(['a'])
  })
})

describe('gridIndexFromDelta', () => {
  it('moves within bounds in all four directions', () => {
    expect(gridIndexFromDelta(5, 'right', 4, 20)).toBe(6)
    expect(gridIndexFromDelta(5, 'left', 4, 20)).toBe(4)
    expect(gridIndexFromDelta(5, 'down', 4, 20)).toBe(9)
    expect(gridIndexFromDelta(5, 'up', 4, 20)).toBe(1)
  })
  it('clamps at the edges', () => {
    expect(gridIndexFromDelta(0, 'left', 4, 20)).toBe(0)
    expect(gridIndexFromDelta(19, 'right', 4, 20)).toBe(19)
  })
})
