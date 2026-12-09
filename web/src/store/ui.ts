import { create } from 'zustand'

export type ViewMode = 'list' | 'grid'

export interface SortState {
  key: 'name' | 'size' | 'mtime' | 'type'
  order: 'asc' | 'desc'
}

export type FileActionType = 'newFile' | 'newFolder' | 'upload' | 'uploadFolder'
export interface FileActionRequest {
  type: FileActionType
  nonce: number
}

interface UiState {
  sidebarCollapsed: boolean
  terminalOpen: boolean
  terminalHeight: number
  paletteOpen: boolean
  mobilePanel: 'files' | 'search' | 'terminal' | 'more'
  mobileSheetOpen: boolean
  settingsOpen: boolean
  fileAction: FileActionRequest | null
  setSidebarCollapsed: (v: boolean) => void
  setTerminalOpen: (v: boolean) => void
  setTerminalHeight: (v: number) => void
  setPaletteOpen: (v: boolean) => void
  setMobilePanel: (v: UiState['mobilePanel']) => void
  setMobileSheetOpen: (v: boolean) => void
  setSettingsOpen: (v: boolean) => void
  requestFileAction: (type: FileActionType) => void
  clearFileAction: () => void
}

export const useUiStore = create<UiState>((set) => ({
  sidebarCollapsed: false,
  terminalOpen: false,
  terminalHeight: 240,
  paletteOpen: false,
  mobilePanel: 'files',
  mobileSheetOpen: false,
  settingsOpen: false,
  fileAction: null,
  setSidebarCollapsed: (v) => set({ sidebarCollapsed: v }),
  setTerminalOpen: (v) => set({ terminalOpen: v }),
  setTerminalHeight: (v) => set({ terminalHeight: v }),
  setPaletteOpen: (v) => set({ paletteOpen: v }),
  setMobilePanel: (v) => set({ mobilePanel: v }),
  setMobileSheetOpen: (v) => set({ mobileSheetOpen: v }),
  setSettingsOpen: (v) => set({ settingsOpen: v }),
  requestFileAction: (type) => set({ fileAction: { type, nonce: Date.now() + Math.random() } }),
  clearFileAction: () => set({ fileAction: null }),
}))
