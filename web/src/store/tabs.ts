import { create } from 'zustand'

export type TabKind = 'files' | 'editor' | 'preview'

export interface Tab {
  id: string
  kind: TabKind
  path: string
  title: string
  dirty?: boolean
  pinned?: boolean
}

interface TabsState {
  tabs: Tab[]
  activeId: string
  open: (tab: Omit<Tab, 'id'> & { id?: string }) => string
  close: (id: string) => void
  setActive: (id: string) => void
  setDirty: (id: string, dirty: boolean) => void
  rename: (id: string, title: string) => void
}

const FILES_TAB: Tab = { id: 'files', kind: 'files', path: '/', title: 'Files', pinned: true }

export const useTabsStore = create<TabsState>((set, get) => ({
  tabs: [FILES_TAB],
  activeId: 'files',
  open: (tab) => {
    const id = tab.id ?? `${tab.kind}:${tab.path}`
    const existing = get().tabs.find((t) => t.id === id)
    if (existing) {
      set({ activeId: id })
      return id
    }
    set((s) => ({ tabs: [...s.tabs, { ...tab, id }], activeId: id }))
    return id
  },
  close: (id) => {
    if (id === 'files') return
    set((s) => {
      const idx = s.tabs.findIndex((t) => t.id === id)
      const tabs = s.tabs.filter((t) => t.id !== id)
      let activeId = s.activeId
      if (activeId === id) {
        const fallback = tabs[Math.max(0, idx - 1)] ?? tabs[0]
        activeId = fallback.id
      }
      return { tabs, activeId }
    })
  },
  setActive: (id) => set({ activeId: id }),
  setDirty: (id, dirty) => set((s) => ({ tabs: s.tabs.map((t) => (t.id === id ? { ...t, dirty } : t)) })),
  rename: (id, title) => set((s) => ({ tabs: s.tabs.map((t) => (t.id === id ? { ...t, title } : t)) })),
}))
