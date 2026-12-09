import { describe, expect, it } from 'vitest'
import { detectEol, normalizeEol } from './eol'

describe('detectEol', () => {
  it('detects lf', () => {
    expect(detectEol('a\nb\nc')).toBe('lf')
  })
  it('detects crlf', () => {
    expect(detectEol('a\r\nb\r\nc')).toBe('crlf')
  })
  it('detects mixed', () => {
    expect(detectEol('a\r\nb\nc')).toBe('mixed')
  })
  it('detects none for a single line', () => {
    expect(detectEol('a')).toBe('none')
  })
})

describe('normalizeEol', () => {
  it('converts crlf to lf', () => {
    expect(normalizeEol('a\r\nb\r\n', 'lf')).toBe('a\nb\n')
  })
  it('converts lf to crlf', () => {
    expect(normalizeEol('a\nb\n', 'crlf')).toBe('a\r\nb\r\n')
  })
  it('normalizes mixed to a single style', () => {
    expect(normalizeEol('a\r\nb\nc', 'lf')).toBe('a\nb\nc')
  })
})
