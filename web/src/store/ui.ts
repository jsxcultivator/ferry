import { create } from 'zustand'

export type ViewMode = 'list' | 'grid'

export interface SortState {
  key: 'name' | 'size' | 'mtime' | 'type'
  order: 'asc' | 'desc'
}

interface UiState {
  sidebarCollapsed: boolean
  terminalOpen: boolean
  terminalHeight: number
  paletteOpen: boolean
  mobilePanel: 'files' | 'search' | 'terminal' | 'more'
  setSidebarCollapsed: (v: boolean) => void
  setTerminalOpen: (v: boolean) => void
  setTerminalHeight: (v: number) => void
  setPaletteOpen: (v: boolean) => void
  setMobilePanel: (v: UiState['mobilePanel']) => void
}

export const useUiStore = create<UiState>((set) => ({
  sidebarCollapsed: false,
  terminalOpen: false,
  terminalHeight: 240,
  paletteOpen: false,
  mobilePanel: 'files',
  setSidebarCollapsed: (v) => set({ sidebarCollapsed: v }),
  setTerminalOpen: (v) => set({ terminalOpen: v }),
  setTerminalHeight: (v) => set({ terminalHeight: v }),
  setPaletteOpen: (v) => set({ paletteOpen: v }),
  setMobilePanel: (v) => set({ mobilePanel: v }),
}))
