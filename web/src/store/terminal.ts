import { create } from 'zustand'
import { ApiError, terminalApi, type TerminalSession } from '@/lib/api'

export type ConnStatus = 'connecting' | 'connected' | 'reconnecting' | 'failed' | 'exited' | 'replaced' | 'disabled' | 'gone'

export interface TerminalTab {
  id: string
  shell: string
  cwdLabel: string
  title: string
  customTitle: boolean
}

interface PersistedTab {
  id: string
  title: string
  customTitle: boolean
}

const STORAGE_KEY = 'ferry-terminal-tabs'

function loadPersisted(): PersistedTab[] {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY)
    if (!raw) return []
    return JSON.parse(raw) as PersistedTab[]
  } catch {
    return []
  }
}

function savePersisted(tabs: TerminalTab[]) {
  try {
    sessionStorage.setItem(
      STORAGE_KEY,
      JSON.stringify(tabs.map((t) => ({ id: t.id, title: t.title, customTitle: t.customTitle }))),
    )
  } catch {
    /* ignore */
  }
}

/** "/bin/bash" -> "bash"; appends a numeric suffix for duplicates within `existing`. */
export function shellBaseName(shellPath: string): string {
  const parts = shellPath.split('/')
  return parts[parts.length - 1] || shellPath
}

export function dedupeTitle(base: string, existingTitles: string[]): string {
  if (!existingTitles.includes(base)) return base
  let n = 2
  while (existingTitles.includes(`${base} ${n}`)) n++
  return `${base} ${n}`
}

interface TerminalState {
  tabs: TerminalTab[]
  activeId: string | null
  shells: string[]
  defaultShell: string
  disabled: boolean
  loaded: boolean
  connStatus: Record<string, ConnStatus>
  init: () => Promise<void>
  newTerminal: (opts?: { shell?: string; cwd?: string }) => Promise<void>
  closeTerminal: (id: string) => Promise<void>
  closeAll: () => Promise<void>
  restartTerminal: (id: string) => Promise<void>
  renameTab: (id: string, title: string) => void
  setActive: (id: string) => void
  setConnStatus: (id: string, status: ConnStatus) => void
}

export const useTerminalStore = create<TerminalState>((set, get) => ({
  tabs: [],
  activeId: null,
  shells: [],
  defaultShell: '',
  disabled: false,
  loaded: false,
  connStatus: {},

  init: async () => {
    try {
      const [list, shellRes] = await Promise.all([terminalApi.list(), terminalApi.shells()])
      const persisted = loadPersisted()
      const order = new Map(persisted.map((p, i) => [p.id, i]))
      const sessions = [...list.sessions].sort((a, b) => (order.get(a.id) ?? 1e9) - (order.get(b.id) ?? 1e9))

      const titles: string[] = []
      const tabs: TerminalTab[] = sessions.map((s) => {
        const p = persisted.find((x) => x.id === s.id)
        let title: string
        let customTitle = false
        if (p) {
          title = p.title
          customTitle = p.customTitle
        } else {
          title = dedupeTitle(shellBaseName(s.shell), titles)
        }
        titles.push(title)
        return { id: s.id, shell: s.shell, cwdLabel: s.cwd_label ?? '', title, customTitle }
      })

      set({
        tabs,
        shells: shellRes.shells,
        defaultShell: shellRes.default,
        activeId: tabs[0]?.id ?? null,
        loaded: true,
        disabled: false,
      })
      savePersisted(tabs)
    } catch (err) {
      const disabled = err instanceof ApiError && (err.status === 403 || err.code === 'disabled')
      set({ loaded: true, disabled })
    }
  },

  newTerminal: async (opts) => {
    const { shells, defaultShell, tabs } = get()
    const shell = opts?.shell ?? defaultShell ?? shells[0]
    const session = await terminalApi.create({ shell, cwd: opts?.cwd, cols: 80, rows: 24 })
    const title = dedupeTitle(shellBaseName(session.shell), tabs.map((t) => t.title))
    const tab: TerminalTab = { id: session.id, shell: session.shell, cwdLabel: session.cwd_label ?? '', title, customTitle: false }
    set((s) => {
      const nextTabs = [...s.tabs, tab]
      savePersisted(nextTabs)
      return { tabs: nextTabs, activeId: tab.id }
    })
  },

  closeTerminal: async (id) => {
    await terminalApi.close(id).catch(() => {})
    set((s) => {
      const tabs = s.tabs.filter((t) => t.id !== id)
      const activeId = s.activeId === id ? (tabs[tabs.length - 1]?.id ?? null) : s.activeId
      savePersisted(tabs)
      const connStatus = { ...s.connStatus }
      delete connStatus[id]
      return { tabs, activeId, connStatus }
    })
  },

  closeAll: async () => {
    const ids = get().tabs.map((t) => t.id)
    await Promise.all(ids.map((id) => terminalApi.close(id).catch(() => {})))
    savePersisted([])
    set({ tabs: [], activeId: null, connStatus: {} })
  },

  restartTerminal: async (id) => {
    const tab = get().tabs.find((t) => t.id === id)
    if (!tab) return
    await terminalApi.close(id).catch(() => {})
    const session = await terminalApi.create({ shell: tab.shell, cols: 80, rows: 24 })
    set((s) => {
      const tabs = s.tabs.map((t) => (t.id === id ? { ...t, id: session.id, cwdLabel: session.cwd_label ?? '' } : t))
      savePersisted(tabs)
      const connStatus = { ...s.connStatus }
      delete connStatus[id]
      return { tabs, activeId: s.activeId === id ? session.id : s.activeId, connStatus }
    })
  },

  renameTab: (id, title) => {
    set((s) => {
      const tabs = s.tabs.map((t) => (t.id === id ? { ...t, title: title || t.title, customTitle: true } : t))
      savePersisted(tabs)
      return { tabs }
    })
  },

  setActive: (id) => set({ activeId: id }),

  setConnStatus: (id, status) => set((s) => ({ connStatus: { ...s.connStatus, [id]: status } })),
}))

export type { TerminalSession }
