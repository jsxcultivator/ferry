import { create } from 'zustand'
import { prefsApi, type Prefs } from '@/lib/api'

type Theme = 'light' | 'dark' | 'system'

function applyTheme(theme: Theme) {
  const resolved = theme === 'system' ? (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : theme
  document.documentElement.classList.toggle('dark', resolved === 'dark')
  document.documentElement.style.colorScheme = resolved
  try {
    localStorage.setItem('ferry-theme', theme)
  } catch {
    /* ignore */
  }
}

interface PrefsState extends Required<Omit<Prefs, 'editor' | 'terminal'>> {
  editor: Required<NonNullable<Prefs['editor']>>
  terminal: Required<NonNullable<Prefs['terminal']>>
  loaded: boolean
  load: () => Promise<void>
  setTheme: (theme: Theme) => void
  update: (patch: Partial<Prefs>) => void
}

const DEFAULTS: Omit<PrefsState, 'loaded' | 'load' | 'setTheme' | 'update'> = {
  theme: 'light',
  view: 'list',
  showHidden: false,
  compact: false,
  sort: 'name',
  order: 'asc',
  uploadConcurrency: 3,
  editor: { fontSize: 13, wordWrap: true, minimap: true, autosave: false, theme: 'ferry', tabSize: 2 },
  terminal: { fontSize: 13 },
}

let saveTimer: ReturnType<typeof setTimeout> | null = null
function schedulePersist(get: () => PrefsState) {
  if (saveTimer) clearTimeout(saveTimer)
  saveTimer = setTimeout(() => {
    const { loaded, load, setTheme, update, ...prefs } = get()
    void load
    void setTheme
    void update
    void loaded
    void prefsApi.set(prefs).catch(() => {})
  }, 400)
}

export const usePrefsStore = create<PrefsState>((set, get) => ({
  ...DEFAULTS,
  loaded: false,
  load: async () => {
    // Apply persisted local theme immediately (theme-init.js already did this
    // before paint); then reconcile with server prefs once they arrive.
    try {
      const stored = (localStorage.getItem('ferry-theme') as Theme | null) ?? 'light'
      set({ theme: stored })
    } catch {
      /* ignore */
    }
    try {
      const { prefs } = await prefsApi.get()
      set((s) => ({
        ...s,
        ...(prefs as Partial<PrefsState>),
        editor: { ...s.editor, ...prefs.editor } as PrefsState['editor'],
        terminal: { ...s.terminal, ...prefs.terminal } as PrefsState['terminal'],
        loaded: true,
      }))
      applyTheme((prefs.theme as Theme) ?? get().theme)
    } catch {
      set({ loaded: true })
    }
  },
  setTheme: (theme) => {
    applyTheme(theme)
    set({ theme })
    schedulePersist(get)
  },
  update: (patch) => {
    set((s) => ({
      ...s,
      ...patch,
      editor: { ...s.editor, ...patch.editor },
      terminal: { ...s.terminal, ...patch.terminal },
    }))
    schedulePersist(get)
  },
}))
