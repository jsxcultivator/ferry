// Pure helpers for the editor status strip's line-ending menu.

export type EolKind = 'lf' | 'crlf' | 'mixed' | 'none'

/** Detects the line ending style already reported by the server, or re-derives it from text. */
export function detectEol(text: string): EolKind {
  const hasCrlf = /\r\n/.test(text)
  const bareLf = /(?<!\r)\n/.test(text)
  if (!hasCrlf && !bareLf) return 'none'
  if (hasCrlf && bareLf) return 'mixed'
  return hasCrlf ? 'crlf' : 'lf'
}

/** Rewrites every line ending in `text` to the given style. */
export function normalizeEol(text: string, to: 'lf' | 'crlf'): string {
  const unified = text.replace(/\r\n/g, '\n')
  return to === 'crlf' ? unified.replace(/\n/g, '\r\n') : unified
}
