import { describe, expect, it } from 'vitest'
import { formatNaturalDate } from './utils'

describe('formatNaturalDate', () => {
  const now = new Date('2026-12-08T12:00:00Z')
  const iso = (d: Date) => d.toISOString()

  it('uses relative time within the last 7 days', () => {
    const recent = new Date(Date.now() - 2 * 86400000)
    expect(formatNaturalDate(iso(recent), new Date())).toMatch(/^\d+ d ago$/)
  })
  it('drops the year for dates 7+ days ago in the current year', () => {
    const old = new Date(now.getTime() - 10 * 86400000)
    const label = formatNaturalDate(iso(old), now)
    expect(label).not.toContain(String(now.getFullYear()))
    expect(label).toMatch(/^[A-Z][a-z]{2} \d{1,2}$/)
  })
  it('includes the year for dates from a different year', () => {
    const lastYear = new Date(now.getTime())
    lastYear.setFullYear(now.getFullYear() - 1)
    const label = formatNaturalDate(iso(lastYear), now)
    expect(label).toContain(String(lastYear.getFullYear()))
  })
})
