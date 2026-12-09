import { describe, expect, it } from 'vitest'
import { convertIndentation, detectIndentation } from './indentation'

describe('detectIndentation', () => {
  it('detects 2-space indentation', () => {
    expect(detectIndentation('a {\n  color: red;\n}')).toEqual({ type: 'spaces', size: 2 })
  })
  it('detects 4-space indentation', () => {
    expect(detectIndentation('def f():\n    return 1\n')).toEqual({ type: 'spaces', size: 4 })
  })
  it('detects tabs', () => {
    expect(detectIndentation('a {\n\tcolor: red;\n}')).toEqual({ type: 'tabs', size: 2 })
  })
  it('falls back when there is no indentation', () => {
    expect(detectIndentation('flat\ntext')).toEqual({ type: 'spaces', size: 2 })
  })
})

describe('convertIndentation', () => {
  it('converts 4-space indentation to tabs', () => {
    const input = 'function f() {\n    return 1;\n}'
    expect(convertIndentation(input, { type: 'tabs', size: 4 })).toBe('function f() {\n\treturn 1;\n}')
  })
  it('converts tabs to 2-space indentation', () => {
    const input = 'a {\n\tcolor: red;\n}'
    expect(convertIndentation(input, { type: 'spaces', size: 2 })).toBe('a {\n  color: red;\n}')
  })
  it('leaves unindented lines untouched', () => {
    expect(convertIndentation('flat\ntext', { type: 'spaces', size: 4 })).toBe('flat\ntext')
  })
  it('preserves CRLF line endings', () => {
    const input = 'a {\r\n\tcolor: red;\r\n}'
    expect(convertIndentation(input, { type: 'spaces', size: 2 })).toBe('a {\r\n  color: red;\r\n}')
  })
})
