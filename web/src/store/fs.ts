import { create } from 'zustand'
import { fsApi, type Entry } from '@/lib/api'
import { normalizePath } from '@/lib/path'

export interface ClipboardState {
  paths: string[]
  mode: 'copy' | 'cut'
}

export type SortKey = 'name' | 'size' | 'mtime' | 'type'
export type SortOrder = 'asc' | 'desc'

interface FsState {
  path: string
  entries: Entry[]
  total: number
  loading: boolean
  loadingMore: boolean
  error: string | null
  selection: Set<string>
  anchor: string | null
  cursor: string | null
  filter: string
  history: string[]
  future: string[]
  clipboard: ClipboardState | null
  disk: { total: number; free: number } | null
  sort: SortKey
  order: SortOrder

  navigate: (path: string, opts?: { push?: boolean }) => Promise<void>
  refresh: () => Promise<void>
  loadMore: () => Promise<void>
  back: () => void
  forward: () => void
  up: () => void
  setSelection: (paths: Set<string>) => void
  setCursor: (path: string | null) => void
  setAnchor: (path: string | null) => void
  setFilter: (q: string) => void
  setClipboard: (c: ClipboardState | null) => void
  loadDisk: () => Promise<void>
  setSort: (key: SortKey) => void
}

const PAGE_SIZE = 2000

export const useFsStore = create<FsState>((set, get) => ({
  path: '/',
  entries: [],
  total: 0,
  loading: false,
  loadingMore: false,
  error: null,
  selection: new Set(),
  anchor: null,
  cursor: null,
  filter: '',
  history: [],
  future: [],
  clipboard: null,
  disk: null,
  sort: 'name',
  order: 'asc',

  navigate: async (rawPath, opts) => {
    const path = normalizePath(rawPath)
    const prev = get().path
    const { sort, order } = get()
    set({ loading: true, error: null, filter: '' })
    try {
      const res = await fsApi.list({ path, hidden: true, sort, order, offset: 0, limit: PAGE_SIZE })
      set((s) => ({
        path: res.path,
        entries: res.entries,
        total: res.total,
        loading: false,
        selection: new Set(),
        cursor: null,
        anchor: null,
        history: opts?.push === false ? s.history : prev && prev !== path ? [...s.history, prev] : s.history,
        future: [],
      }))
      void get().loadDisk()
    } catch (e) {
      set({ loading: false, error: e instanceof Error ? e.message : 'Could not load this folder.' })
    }
  },

  refresh: async () => {
    const { path, sort, order, entries } = get()
    try {
      // Preserve however many pages were already loaded, instead of
      // silently truncating a 20k-entry directory back to one page.
      const limit = Math.max(PAGE_SIZE, entries.length)
      const res = await fsApi.list({ path, hidden: true, sort, order, offset: 0, limit })
      set({ entries: res.entries, total: res.total })
    } catch (e) {
      set({ error: e instanceof Error ? e.message : 'Could not refresh this folder.' })
    }
  },

  // Fetches the next page and appends it, for directories bigger than one
  // page (e.g. 20k files) so every row is reachable by scrolling.
  loadMore: async () => {
    const { path, sort, order, entries, total, loading, loadingMore } = get()
    if (loading || loadingMore) return
    if (entries.length >= total) return
    set({ loadingMore: true })
    try {
      const res = await fsApi.list({ path, hidden: true, sort, order, offset: entries.length, limit: PAGE_SIZE })
      set((s) => (s.path === path ? { entries: [...s.entries, ...res.entries], total: res.total, loadingMore: false } : { loadingMore: false }))
    } catch {
      set({ loadingMore: false })
    }
  },

  back: () => {
    const { history, path } = get()
    if (history.length === 0) return
    const prev = history[history.length - 1]
    set((s) => ({ future: [path, ...s.future], history: history.slice(0, -1) }))
    void get().navigate(prev, { push: false })
  },
  forward: () => {
    const { future, path } = get()
    if (future.length === 0) return
    const next = future[0]
    set((s) => ({ history: [...s.history, path], future: s.future.slice(1) }))
    void get().navigate(next, { push: false })
  },
  up: () => {
    const segs = get().path.split('/').filter(Boolean)
    segs.pop()
    void get().navigate('/' + segs.join('/'))
  },

  setSelection: (paths) => set({ selection: paths }),
  setCursor: (path) => set({ cursor: path }),
  setAnchor: (path) => set({ anchor: path }),
  setFilter: (q) => set({ filter: q }),
  setClipboard: (c) => set({ clipboard: c }),
  setSort: (key) => {
    set((s) => ({ sort: key, order: s.sort === key && s.order === 'asc' ? 'desc' : 'asc' }))
    void get().refresh()
  },
  loadDisk: async () => {
    try {
      const d = await fsApi.disk(get().path)
      set({ disk: { total: d.total, free: d.free } })
    } catch {
      /* non-critical */
    }
  },
}))
