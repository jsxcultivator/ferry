// Pure scheduling logic for the upload tray: decides which queued files to
// start given a concurrency limit, independent of XHR/fetch so it is unit
// testable.

export type UploadStatus = 'queued' | 'uploading' | 'paused' | 'done' | 'error' | 'canceled'

export interface UploadItem {
  id: string
  status: UploadStatus
}

/** Returns the ids of queued items that should be started now, respecting `concurrency`. */
export function selectNextToStart(items: UploadItem[], concurrency: number): string[] {
  const active = items.filter((i) => i.status === 'uploading').length
  const slots = Math.max(0, concurrency - active)
  if (slots === 0) return []
  return items
    .filter((i) => i.status === 'queued')
    .slice(0, slots)
    .map((i) => i.id)
}

export function computeSpeed(bytesSinceLastTick: number, msSinceLastTick: number): number {
  if (msSinceLastTick <= 0) return 0
  return (bytesSinceLastTick / msSinceLastTick) * 1000
}

export function computeEtaSeconds(bytesRemaining: number, bytesPerSecond: number): number {
  if (bytesPerSecond <= 0) return Infinity
  return bytesRemaining / bytesPerSecond
}

/** Splits a File into contiguous [offset, end) chunk ranges of at most chunkSize, starting at `fromOffset`. */
export function planChunks(fileSize: number, chunkSize: number, fromOffset = 0): Array<[number, number]> {
  const chunks: Array<[number, number]> = []
  let offset = fromOffset
  while (offset < fileSize) {
    const end = Math.min(offset + chunkSize, fileSize)
    chunks.push([offset, end])
    offset = end
  }
  return chunks
}
