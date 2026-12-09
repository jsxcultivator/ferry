// Bidirectional octal <-> rwx checkbox grid <-> symbolic preview conversions
// for the permissions dialog.

export interface RwxGrid {
  owner: { r: boolean; w: boolean; x: boolean }
  group: { r: boolean; w: boolean; x: boolean }
  other: { r: boolean; w: boolean; x: boolean }
  setuid: boolean
  setgid: boolean
  sticky: boolean
}

export function octalToGrid(octal: string): RwxGrid {
  const clean = octal.replace(/^0/, '').padStart(4, '0')
  const digits = clean.split('').map((d) => parseInt(d, 8))
  const [special, owner, group, other] = digits.length === 4 ? digits : [0, ...digits]
  const bits = (n: number) => ({ r: (n & 4) !== 0, w: (n & 2) !== 0, x: (n & 1) !== 0 })
  return {
    owner: bits(owner),
    group: bits(group),
    other: bits(other),
    setuid: (special & 4) !== 0,
    setgid: (special & 2) !== 0,
    sticky: (special & 1) !== 0,
  }
}

export function gridToOctal(grid: RwxGrid): string {
  const toDigit = (t: { r: boolean; w: boolean; x: boolean }) =>
    (t.r ? 4 : 0) | (t.w ? 2 : 0) | (t.x ? 1 : 0)
  const special = (grid.setuid ? 4 : 0) | (grid.setgid ? 2 : 0) | (grid.sticky ? 1 : 0)
  const owner = toDigit(grid.owner)
  const group = toDigit(grid.group)
  const other = toDigit(grid.other)
  return `${special}${owner}${group}${other}`
}

export function octalToSymbolic(octal: string, isDir = false): string {
  const grid = octalToGrid(octal)
  const triplet = (t: { r: boolean; w: boolean; x: boolean }, special: 's' | 't' | null, specialOn: boolean) => {
    let x = t.x ? 'x' : '-'
    if (special && specialOn) x = t.x ? special : special.toUpperCase()
    return `${t.r ? 'r' : '-'}${t.w ? 'w' : '-'}${x}`
  }
  const type = isDir ? 'd' : '-'
  return (
    type +
    triplet(grid.owner, 's', grid.setuid) +
    triplet(grid.group, 's', grid.setgid) +
    triplet(grid.other, 't', grid.sticky)
  )
}

export function isValidOctal(input: string): boolean {
  return /^[0-7]{3,4}$/.test(input.trim())
}

/** Validates a symbolic chmod expression like "u+x,go-w" or "a=rX". */
export function isValidSymbolic(input: string): boolean {
  return /^([ugoa]*[+\-=][rwxXst]+)(,[ugoa]*[+\-=][rwxXst]+)*$/.test(input.trim())
}
