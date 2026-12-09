import { describe, expect, it } from 'vitest'
import { altEncode, arrowEncode, ctrlEncode } from './KeyStrip'

describe('ctrlEncode', () => {
  it('encodes Ctrl+c to ETX (0x03)', () => {
    expect(ctrlEncode('c')).toBe('\x03')
  })
  it('encodes Ctrl+C (uppercase) the same as lowercase', () => {
    expect(ctrlEncode('C')).toBe('\x03')
  })
  it('encodes Ctrl+a to SOH (0x01)', () => {
    expect(ctrlEncode('a')).toBe('\x01')
  })
  it('encodes Ctrl+[ to ESC (0x1b)', () => {
    expect(ctrlEncode('[')).toBe('\x1b')
  })
  it('encodes Ctrl+\\ to 0x1c', () => {
    expect(ctrlEncode('\\')).toBe('\x1c')
  })
  it('encodes Ctrl+? to DEL (0x7f)', () => {
    expect(ctrlEncode('?')).toBe('\x7f')
  })
  it('encodes Ctrl+@ to NUL (0x00)', () => {
    expect(ctrlEncode('@')).toBe('\x00')
  })
})

describe('altEncode', () => {
  it('prefixes with ESC', () => {
    expect(altEncode('x')).toBe('\x1bx')
  })
  it('works for any single key', () => {
    expect(altEncode('.')).toBe('\x1b.')
  })
})

describe('arrowEncode', () => {
  it('encodes normal-mode arrows as CSI sequences', () => {
    expect(arrowEncode('up')).toBe('\x1b[A')
    expect(arrowEncode('down')).toBe('\x1b[B')
    expect(arrowEncode('right')).toBe('\x1b[C')
    expect(arrowEncode('left')).toBe('\x1b[D')
  })
  it('encodes app-cursor-mode arrows as SS3 sequences', () => {
    expect(arrowEncode('up', true)).toBe('\x1bOA')
    expect(arrowEncode('down', true)).toBe('\x1bOB')
    expect(arrowEncode('right', true)).toBe('\x1bOC')
    expect(arrowEncode('left', true)).toBe('\x1bOD')
  })
})
