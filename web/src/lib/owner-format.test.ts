import { describe, expect, it } from 'vitest'
import { formatOwner } from './owner-format'

describe('formatOwner', () => {
  it('uses resolved names when present', () => {
    const r = formatOwner({ owner: 'ferry', group: 'ferry', uid: 1001, gid: 1001 })
    expect(r.text).toBe('ferry:ferry')
    expect(r.title).toContain('uid 1001 (ferry)')
    expect(r.title).toContain('gid 1001 (ferry)')
  })

  it('falls back to numeric uid:gid when names are unresolvable', () => {
    const r = formatOwner({ owner: '', group: '', uid: 10001, gid: 10001 })
    expect(r.text).toBe('10001:10001')
    expect(r.title).toBe('uid 10001, gid 10001')
  })

  it('falls back per-field when only one side is unresolvable', () => {
    const r = formatOwner({ owner: '', group: 'ferry', uid: 10001, gid: 1001 })
    expect(r.text).toBe('10001:ferry')
  })

  it('treats whitespace-only names as unresolvable', () => {
    const r = formatOwner({ owner: '  ', group: '  ', uid: 5, gid: 6 })
    expect(r.text).toBe('5:6')
  })
})
