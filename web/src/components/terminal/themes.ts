import type { ITheme } from '@xterm/xterm'

// ---- Colour math (WCAG 2.x relative luminance / contrast ratio) ----------

export function hexToRgb(hex: string): [number, number, number] {
  const h = hex.replace('#', '')
  return [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)]
}

function linearize(c: number): number {
  const v = c / 255
  return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
}

export function relativeLuminance(hex: string): number {
  const [r, g, b] = hexToRgb(hex)
  return 0.2126 * linearize(r) + 0.7152 * linearize(g) + 0.0722 * linearize(b)
}

export function contrastRatio(hexA: string, hexB: string): number {
  const la = relativeLuminance(hexA)
  const lb = relativeLuminance(hexB)
  const lighter = Math.max(la, lb)
  const darker = Math.min(la, lb)
  return (lighter + 0.05) / (darker + 0.05)
}

// ---- Palettes --------------------------------------------------------------
// Background/foreground/cursor pulled from docs/DESIGN.md tokens:
//   background = --paper, foreground = --ink, cursor = --ink, selection = ink @ ~20% alpha.
// ANSI 16 chosen so every *normal* colour clears 4.5:1 against the background
// (WCAG AA for normal text), with distinct, slightly brighter "bright" variants.
//
// Documented exception: ANSI black / bright-black on the DARK theme cannot
// simultaneously look "black" (dark, low luminance, matching real terminal
// conventions) and clear 4.5:1 against an already-dark background — doing so
// would require a mid-grey (~#828282) indistinguishable from the "white"
// slots. Terminal black is rarely used as sole foreground for body text (it's
// typically background-only, e.g. `\x1b[30;47m`), so we keep it dark and
// accept the lower contrast; every other ANSI colour on both themes meets or
// exceeds 4.5:1.

export const ferryLight: ITheme = {
  background: '#ffffff', // --paper
  foreground: '#161616', // --ink
  cursor: '#161616', // --ink
  cursorAccent: '#ffffff',
  selectionBackground: 'rgba(22, 22, 22, 0.2)', // --ink @ 20%
  black: '#1b1b1b',
  red: '#b3221c',
  green: '#166a34',
  yellow: '#7a5b00',
  blue: '#1747e6', // --signal
  magenta: '#7a3ba0',
  cyan: '#06647e',
  white: '#5b5b5b',
  brightBlack: '#5e5e5e',
  brightRed: '#c6332a',
  brightGreen: '#157a3d',
  brightYellow: '#8a6900',
  brightBlue: '#2f57f2',
  brightMagenta: '#8a3fae',
  brightCyan: '#06728c',
  brightWhite: '#3f3f3f',
}

export const ferryDark: ITheme = {
  background: '#1b1b1b', // --paper (dark)
  foreground: '#ededed', // --ink (dark)
  cursor: '#ededed',
  cursorAccent: '#1b1b1b',
  selectionBackground: 'rgba(237, 237, 237, 0.2)', // --ink @ 20% (dark)
  black: '#4a4a4a', // documented exception, see above
  red: '#ff6b5e',
  green: '#4cc38a',
  yellow: '#f0c23a',
  blue: '#7aa2ff',
  magenta: '#c792ea',
  cyan: '#6fd4e8',
  white: '#d6d6d6',
  brightBlack: '#6f6f6f', // documented exception, see above
  brightRed: '#ff8a7e',
  brightGreen: '#73e0a9',
  brightYellow: '#f5d76e',
  brightBlue: '#9cb8ff',
  brightMagenta: '#dba9f0',
  brightCyan: '#9ae6f5',
  brightWhite: '#ffffff',
}

export function themeForMode(mode: 'light' | 'dark'): ITheme {
  return mode === 'dark' ? ferryDark : ferryLight
}
