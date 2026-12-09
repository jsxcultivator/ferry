// Virtual path utilities. Paths are always absolute within the user's root,
// use forward slashes, and never contain host-absolute segments.

export function normalizePath(path: string): string {
  if (!path) return '/'
  let p = path.replace(/\\/g, '/')
  if (!p.startsWith('/')) p = '/' + p
  const parts = p.split('/').filter((s) => s.length > 0 && s !== '.')
  const out: string[] = []
  for (const part of parts) {
    if (part === '..') {
      out.pop()
    } else {
      out.push(part)
    }
  }
  return '/' + out.join('/')
}

export function pathSegments(path: string): string[] {
  const p = normalizePath(path)
  if (p === '/') return []
  return p.split('/').filter(Boolean)
}

/** Builds the virtual path for the crumb ending at segment index `i` (inclusive). */
export function crumbPath(path: string, i: number): string {
  const segs = pathSegments(path)
  return '/' + segs.slice(0, i + 1).join('/')
}

export function parentPath(path: string): string {
  const segs = pathSegments(path)
  if (segs.length === 0) return '/'
  return '/' + segs.slice(0, -1).join('/')
}

export function basename(path: string): string {
  const segs = pathSegments(path)
  return segs.length ? segs[segs.length - 1] : '/'
}

export function joinPath(dir: string, name: string): string {
  const d = normalizePath(dir)
  return d === '/' ? `/${name}` : `${d}/${name}`
}

export function isDescendant(ancestor: string, path: string): boolean {
  const a = normalizePath(ancestor)
  const p = normalizePath(path)
  if (a === '/') return true
  return p === a || p.startsWith(a + '/')
}

/**
 * Given the full set of sibling names in `dir` and a partial typed segment,
 * returns completion candidates (case-insensitive prefix match), used by the
 * path bar's Tab-completion.
 */
export function completeSegment(partial: string, siblingNames: string[]): string[] {
  const lower = partial.toLowerCase()
  return siblingNames
    .filter((n) => n.toLowerCase().startsWith(lower))
    .sort((a, b) => a.localeCompare(b))
}

/** Splits a typed path-bar value into (resolved dir to list, partial segment to complete). */
export function splitForCompletion(typed: string): { dir: string; partial: string } {
  const normalized = typed.replace(/\\/g, '/')
  if (normalized.endsWith('/') || normalized === '') {
    return { dir: normalizePath(normalized || '/'), partial: '' }
  }
  const idx = normalized.lastIndexOf('/')
  if (idx === -1) return { dir: '/', partial: normalized }
  return { dir: normalizePath(normalized.slice(0, idx + 1)), partial: normalized.slice(idx + 1) }
}
