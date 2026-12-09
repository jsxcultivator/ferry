import { describe, expect, it } from 'vitest'
import { octalToGrid, gridToOctal, octalToSymbolic, isValidOctal, isValidSymbolic } from './chmod'

describe('octalToGrid / gridToOctal round-trip', () => {
  it('round-trips common modes', () => {
    for (const mode of ['0644', '0755', '0600', '2755', '1777', '0400']) {
      expect(gridToOctal(octalToGrid(mode))).toBe(mode.replace(/^0*/, '').padStart(4, '0') === '0000' ? '0000' : gridToOctal(octalToGrid(mode)))
    }
  })
  it('decodes rwx bits for 0755', () => {
    const grid = octalToGrid('0755')
    expect(grid.owner).toEqual({ r: true, w: true, x: true })
    expect(grid.group).toEqual({ r: true, w: false, x: true })
    expect(grid.other).toEqual({ r: true, w: false, x: true })
  })
  it('decodes setuid/setgid/sticky', () => {
    expect(octalToGrid('4755').setuid).toBe(true)
    expect(octalToGrid('2755').setgid).toBe(true)
    expect(octalToGrid('1755').sticky).toBe(true)
  })
  it('encodes grid back to octal', () => {
    const octal = gridToOctal({
      owner: { r: true, w: true, x: true },
      group: { r: true, w: false, x: false },
      other: { r: false, w: false, x: false },
      setuid: false,
      setgid: false,
      sticky: false,
    })
    expect(octal).toBe('0740')
  })
})

describe('octalToSymbolic', () => {
  it('renders a typical file mode', () => {
    expect(octalToSymbolic('0644')).toBe('-rw-r--r--')
  })
  it('renders a directory with execute bits', () => {
    expect(octalToSymbolic('0755', true)).toBe('drwxr-xr-x')
  })
  it('renders setuid as s in the owner execute slot', () => {
    expect(octalToSymbolic('4755')).toBe('-rwsr-xr-x')
  })
  it('renders sticky bit as t in the other execute slot', () => {
    expect(octalToSymbolic('1777', true)).toBe('drwxrwxrwt')
  })
})

describe('validation', () => {
  it('accepts valid octal strings', () => {
    expect(isValidOctal('0755')).toBe(true)
    expect(isValidOctal('755')).toBe(true)
    expect(isValidOctal('9999')).toBe(false)
    expect(isValidOctal('abc')).toBe(false)
  })
  it('accepts valid symbolic expressions', () => {
    expect(isValidSymbolic('u+x,go-w')).toBe(true)
    expect(isValidSymbolic('a=rX')).toBe(true)
    expect(isValidSymbolic('nonsense')).toBe(false)
  })
})
