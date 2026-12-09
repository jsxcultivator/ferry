// Pure geometry for rubber-band (marquee) selection. Kept side-effect free so
// it is unit-testable without a DOM; components feed it real DOMRects.

export interface Rect {
  x: number
  y: number
  w: number
  h: number
}

/** Builds a normalized rect (positive w/h) from two drag points. */
export function rectFromPoints(x0: number, y0: number, x1: number, y1: number): Rect {
  const x = Math.min(x0, x1)
  const y = Math.min(y0, y1)
  return { x, y, w: Math.abs(x1 - x0), h: Math.abs(y1 - y0) }
}

export function rectsIntersect(a: Rect, b: Rect): boolean {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y
}

/** Below this drag distance (px) we treat it as a click, not a marquee. */
export const MARQUEE_THRESHOLD_PX = 4

export function isMarqueeDrag(x0: number, y0: number, x1: number, y1: number): boolean {
  return Math.abs(x1 - x0) > MARQUEE_THRESHOLD_PX || Math.abs(y1 - y0) > MARQUEE_THRESHOLD_PX
}

/** Returns the keys of every row whose rect intersects the marquee rect. */
export function hitTestRects<K>(marquee: Rect, rows: { key: K; rect: Rect }[]): K[] {
  return rows.filter((r) => rectsIntersect(marquee, r.rect)).map((r) => r.key)
}

/**
 * Maps a pointer position inside a 2D grid (tiles laid out left-to-right,
 * wrapping at `cols`) to the nearest item index, clamped to [0, count-1].
 * Used for grid-view ArrowLeft/Right/Up/Down keyboard navigation.
 */
export function gridIndexFromDelta(current: number, delta: 'up' | 'down' | 'left' | 'right', cols: number, count: number): number {
  if (count === 0) return current
  let next = current
  if (delta === 'left') next = current - 1
  else if (delta === 'right') next = current + 1
  else if (delta === 'up') next = current - cols
  else next = current + cols
  return Math.max(0, Math.min(count - 1, next))
}
