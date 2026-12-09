// Pure helpers for the editor status strip's indentation menu: detecting
// the dominant indentation of a text buffer and converting between
// spaces/tabs. Kept dependency-free so they are trivially unit-testable.

export interface IndentInfo {
  type: 'spaces' | 'tabs'
  size: number
}

/** Best-effort guess of the file's indentation from its first indented lines. */
export function detectIndentation(text: string, fallback: IndentInfo = { type: 'spaces', size: 2 }): IndentInfo {
  const lines = text.split(/\r?\n/)
  let tabs = 0
  const spaceSizes: number[] = []
  for (const line of lines) {
    const m = /^(\t+| {2,})/.exec(line)
    if (!m) continue
    if (m[1][0] === '\t') tabs++
    else spaceSizes.push(m[1].length)
    if (tabs + spaceSizes.length > 40) break
  }
  if (tabs > spaceSizes.length) return { type: 'tabs', size: fallback.size }
  if (spaceSizes.length === 0) return fallback
  // Most common smallest indent unit (gcd-ish via smallest observed step).
  const smallest = Math.min(...spaceSizes)
  return { type: 'spaces', size: smallest >= 2 ? smallest : fallback.size }
}

function leadingWhitespace(line: string): [string, string] {
  const m = /^[ \t]*/.exec(line)
  const lead = m ? m[0] : ''
  return [lead, line.slice(lead.length)]
}

/** Converts every line's leading tabs to `size` spaces. Content past indentation is untouched. */
export function convertIndentation(text: string, to: IndentInfo): string {
  const eol = /\r\n/.test(text) ? '\r\n' : '\n'
  const lines = text.split(/\r\n|\n/)
  const out = lines.map((line) => {
    const [lead, rest] = leadingWhitespace(line)
    if (!lead) return line
    // Normalize current leading whitespace to a column count, assuming tabs
    // expand to `to.size` columns (a reasonable default for conversion).
    let columns = 0
    for (const ch of lead) columns += ch === '\t' ? to.size : 1
    const units = Math.round(columns / to.size)
    const newLead = to.type === 'tabs' ? '\t'.repeat(units) : ' '.repeat(units * to.size)
    return newLead + rest
  })
  return out.join(eol)
}
