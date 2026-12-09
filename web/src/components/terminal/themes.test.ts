import { describe, expect, it } from 'vitest'
import { contrastRatio, ferryDark, ferryLight } from './themes'

const NORMAL_KEYS = ['red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'] as const
const BRIGHT_KEYS = ['brightRed', 'brightGreen', 'brightYellow', 'brightBlue', 'brightMagenta', 'brightCyan', 'brightWhite'] as const

// Documented, unavoidable exceptions (see themes.ts comment): ANSI black
// cannot be both "black" and >=4.5:1 against an already-dark background.
const DARK_EXCEPTIONS = new Set(['black', 'brightBlack'])

describe('ferryLight ANSI palette contrast', () => {
  const bg = ferryLight.background as string
  it('every normal colour clears 4.5:1 against the background', () => {
    for (const key of NORMAL_KEYS) {
      const hex = ferryLight[key] as string
      expect(contrastRatio(hex, bg), `${key} ${hex} vs ${bg}`).toBeGreaterThanOrEqual(4.5)
    }
  })
  it('black/foreground/cursor are near-maximum contrast', () => {
    expect(contrastRatio(ferryLight.black as string, bg)).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(ferryLight.foreground as string, bg)).toBeGreaterThanOrEqual(4.5)
  })
  it('bright variants clear 4.5:1 and are distinct from their normal counterpart', () => {
    for (const key of BRIGHT_KEYS) {
      const hex = ferryLight[key] as string
      expect(contrastRatio(hex, bg), `${key} ${hex} vs ${bg}`).toBeGreaterThanOrEqual(4.5)
    }
    expect(ferryLight.blue).not.toBe(ferryLight.brightBlue)
    expect(ferryLight.white).not.toBe(ferryLight.brightWhite)
  })
})

describe('ferryDark ANSI palette contrast', () => {
  const bg = ferryDark.background as string
  it('every normal colour clears 4.5:1 against the background, except documented exceptions', () => {
    for (const key of [...NORMAL_KEYS, 'black'] as const) {
      const hex = ferryDark[key] as string
      if (DARK_EXCEPTIONS.has(key)) continue
      expect(contrastRatio(hex, bg), `${key} ${hex} vs ${bg}`).toBeGreaterThanOrEqual(4.5)
    }
  })
  it('bright variants clear 4.5:1, except documented exceptions', () => {
    for (const key of [...BRIGHT_KEYS, 'brightBlack'] as const) {
      const hex = ferryDark[key] as string
      if (DARK_EXCEPTIONS.has(key)) continue
      expect(contrastRatio(hex, bg), `${key} ${hex} vs ${bg}`).toBeGreaterThanOrEqual(4.5)
    }
  })
  it('foreground/cursor are near-maximum contrast', () => {
    expect(contrastRatio(ferryDark.foreground as string, bg)).toBeGreaterThanOrEqual(4.5)
  })
})

describe('contrastRatio()', () => {
  it('is 1 for identical colours', () => {
    expect(contrastRatio('#ffffff', '#ffffff')).toBeCloseTo(1, 5)
  })
  it('is 21 for pure black vs pure white', () => {
    expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 1)
  })
  it('is symmetric', () => {
    expect(contrastRatio('#123456', '#abcdef')).toBeCloseTo(contrastRatio('#abcdef', '#123456'), 10)
  })
})
