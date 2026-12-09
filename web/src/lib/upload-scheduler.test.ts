import { describe, expect, it } from 'vitest'
import { selectNextToStart, computeSpeed, computeEtaSeconds, planChunks, type UploadItem } from './upload-scheduler'

describe('selectNextToStart', () => {
  it('starts queued items up to the concurrency limit', () => {
    const items: UploadItem[] = [
      { id: '1', status: 'queued' },
      { id: '2', status: 'queued' },
      { id: '3', status: 'queued' },
    ]
    expect(selectNextToStart(items, 2)).toEqual(['1', '2'])
  })
  it('accounts for already-active uploads', () => {
    const items: UploadItem[] = [
      { id: '1', status: 'uploading' },
      { id: '2', status: 'queued' },
      { id: '3', status: 'queued' },
    ]
    expect(selectNextToStart(items, 2)).toEqual(['2'])
  })
  it('returns nothing when at capacity', () => {
    const items: UploadItem[] = [
      { id: '1', status: 'uploading' },
      { id: '2', status: 'uploading' },
      { id: '3', status: 'queued' },
    ]
    expect(selectNextToStart(items, 2)).toEqual([])
  })
})

describe('computeSpeed / computeEtaSeconds', () => {
  it('computes bytes per second', () => {
    expect(computeSpeed(1000, 1000)).toBe(1000)
    expect(computeSpeed(1000, 0)).toBe(0)
  })
  it('computes a finite eta', () => {
    expect(computeEtaSeconds(1000, 100)).toBe(10)
  })
  it('returns Infinity when speed is zero', () => {
    expect(computeEtaSeconds(1000, 0)).toBe(Infinity)
  })
})

describe('planChunks', () => {
  it('splits a file into contiguous chunks', () => {
    expect(planChunks(25, 10)).toEqual([[0, 10], [10, 20], [20, 25]])
  })
  it('resumes from a given offset', () => {
    expect(planChunks(25, 10, 10)).toEqual([[10, 20], [20, 25]])
  })
  it('returns nothing for a fully-uploaded file', () => {
    expect(planChunks(10, 10, 10)).toEqual([])
  })
})
