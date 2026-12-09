import { create } from 'zustand'
import { uploadApi, ApiError, type ConflictMode } from '@/lib/api'
import { joinPath } from '@/lib/path'
import { planChunks, selectNextToStart, computeSpeed, computeEtaSeconds } from '@/lib/upload-scheduler'

export interface UploadEntry {
  id: string
  file: File
  dir: string
  relPath: string // subpath including filename, for folder uploads
  size: number
  status: 'queued' | 'uploading' | 'done' | 'error' | 'canceled' | 'conflict'
  uploadId?: string
  offset: number
  chunkSize: number
  speed: number
  etaSeconds: number
  error?: string
  lastTickBytes: number
  lastTickAt: number
}

interface UploadState {
  items: UploadEntry[]
  concurrency: number
  trayOpen: boolean
  conflictMode: ConflictMode
  applyToAll: boolean
  setConcurrency: (n: number) => void
  setTrayOpen: (v: boolean) => void
  enqueue: (files: { file: File; dir: string; relPath: string }[]) => void
  retry: (id: string) => void
  cancel: (id: string) => void
  clearFinished: () => void
  resolveConflict: (mode: ConflictMode, applyToAll: boolean) => void
  onAllSettled?: () => void
  setOnAllSettled: (fn: (() => void) | undefined) => void
}

function makeId() {
  return Math.random().toString(36).slice(2) + Date.now().toString(36)
}

export const useUploadStore = create<UploadState>((set, get) => ({
  items: [],
  concurrency: 3,
  trayOpen: false,
  conflictMode: 'rename',
  applyToAll: false,
  setConcurrency: (n) => set({ concurrency: n }),
  setTrayOpen: (v) => set({ trayOpen: v }),
  setOnAllSettled: (fn) => set({ onAllSettled: fn }),

  enqueue: (files) => {
    const entries: UploadEntry[] = files.map(({ file, dir, relPath }) => ({
      id: makeId(),
      file,
      dir,
      relPath,
      size: file.size,
      status: 'queued',
      offset: 0,
      chunkSize: 8 * 1024 * 1024,
      speed: 0,
      etaSeconds: Infinity,
      lastTickBytes: 0,
      lastTickAt: Date.now(),
    }))
    set((s) => ({ items: [...s.items, ...entries], trayOpen: true }))
    pump()
  },

  retry: (id) => {
    set((s) => ({ items: s.items.map((i) => (i.id === id ? { ...i, status: 'queued', error: undefined } : i)) }))
    pump()
  },

  cancel: (id) => {
    const item = get().items.find((i) => i.id === id)
    if (item?.uploadId) void uploadApi.cancel(item.uploadId).catch(() => {})
    set((s) => ({ items: s.items.map((i) => (i.id === id ? { ...i, status: 'canceled' } : i)) }))
  },

  clearFinished: () => set((s) => ({ items: s.items.filter((i) => i.status !== 'done') })),

  resolveConflict: (mode) => {
    set({ conflictMode: mode })
    set((s) => ({ items: s.items.map((i) => (i.status === 'conflict' ? { ...i, status: 'queued' } : i)) }))
    pump()
  },
}))

function updateItem(id: string, patch: Partial<UploadEntry>) {
  useUploadStore.setState((s) => ({ items: s.items.map((i) => (i.id === id ? { ...i, ...patch } : i)) }))
}

let pumping = false
async function pump() {
  if (pumping) return
  pumping = true
  try {
    for (;;) {
      const { items, concurrency } = useUploadStore.getState()
      const toStart = selectNextToStart(items as unknown as Parameters<typeof selectNextToStart>[0], concurrency)
      if (toStart.length === 0) break
      for (const id of toStart) {
        updateItem(id, { status: 'uploading' })
        void runUpload(id)
      }
      await new Promise((r) => setTimeout(r, 50))
      const active = useUploadStore.getState().items.some((i) => i.status === 'queued')
      if (!active) break
    }
  } finally {
    pumping = false
  }
}

async function runUpload(id: string) {
  const entry = useUploadStore.getState().items.find((i) => i.id === id)
  if (!entry) return
  try {
    const dest = joinPath(entry.dir, entry.relPath)
    const parentDir = dest.slice(0, dest.length - (entry.relPath.split('/').pop()?.length ?? 0) - 1) || '/'
    const { conflictMode } = useUploadStore.getState()

    const created = await uploadApi.create({
      dir: parentDir,
      name: entry.relPath.split('/').pop() ?? entry.file.name,
      size: entry.size,
      conflict: conflictMode,
    })
    updateItem(id, { uploadId: created.id, chunkSize: created.chunk_size, offset: created.offset })

    const chunks = planChunks(entry.size, created.chunk_size, created.offset)
    let lastTickAt = Date.now()
    let lastTickBytes = created.offset
    for (const [start, end] of chunks) {
      if (useUploadStore.getState().items.find((i) => i.id === id)?.status === 'canceled') return
      const blob = entry.file.slice(start, end)
      const res = await uploadApi.putChunk(created.id, start, blob)
      const now = Date.now()
      const speed = computeSpeed(res.offset - lastTickBytes, now - lastTickAt)
      const eta = computeEtaSeconds(entry.size - res.offset, speed)
      lastTickAt = now
      lastTickBytes = res.offset
      updateItem(id, { offset: res.offset, speed, etaSeconds: eta })
    }
    await uploadApi.complete(created.id)
    updateItem(id, { status: 'done', offset: entry.size })
    setTimeout(() => {
      const cur = useUploadStore.getState().items.find((i) => i.id === id)
      if (cur?.status === 'done') {
        useUploadStore.setState((s) => ({ items: s.items.filter((i) => i.id !== id) }))
      }
    }, 4000)
  } catch (e) {
    if (e instanceof ApiError && e.code === 'exists') {
      updateItem(id, { status: 'conflict', error: e.message })
      return
    }
    updateItem(id, { status: 'error', error: e instanceof Error ? e.message : 'Upload failed.' })
  } finally {
    void pump()
  }
}

/** Traverses a DataTransferItemList (drag & drop) preserving folder subpaths. */
export async function collectDroppedFiles(items: DataTransferItemList): Promise<{ file: File; relPath: string }[]> {
  const out: { file: File; relPath: string }[] = []
  const entries: FileSystemEntry[] = []
  for (let i = 0; i < items.length; i++) {
    const entry = (items[i] as DataTransferItem & { webkitGetAsEntry?: () => FileSystemEntry | null }).webkitGetAsEntry?.()
    if (entry) entries.push(entry)
  }

  async function walk(entry: FileSystemEntry, prefix: string): Promise<void> {
    if (entry.isFile) {
      const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject))
      out.push({ file, relPath: prefix + entry.name })
    } else if (entry.isDirectory) {
      const reader = (entry as FileSystemDirectoryEntry).createReader()
      const children: FileSystemEntry[] = await new Promise((resolve, reject) => reader.readEntries(resolve, reject))
      for (const child of children) {
        await walk(child, prefix + entry.name + '/')
      }
    }
  }

  for (const entry of entries) {
    await walk(entry, '')
  }
  return out
}
