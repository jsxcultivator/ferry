import { useEffect, useState } from 'react'
import { Command } from 'cmdk'
import { bookmarksApi, recentApi, type Bookmark, type RecentItem } from '@/lib/api'
import { useUiStore } from '@/store/ui'
import { useFsStore } from '@/store/fs'
import { usePrefsStore } from '@/store/prefs'
import { useTabsStore } from '@/store/tabs'
import { modKeyLabel } from '@/lib/utils'

export function CommandPalette() {
  const open = useUiStore((s) => s.paletteOpen)
  const setOpen = useUiStore((s) => s.setPaletteOpen)
  const navigate = useFsStore((s) => s.navigate)
  const theme = usePrefsStore((s) => s.theme)
  const setTheme = usePrefsStore((s) => s.setTheme)
  const update = usePrefsStore((s) => s.update)
  const showHidden = usePrefsStore((s) => s.showHidden)
  const openTab = useTabsStore((s) => s.open)
  const terminalOpen = useUiStore((s) => s.terminalOpen)
  const setTerminalOpen = useUiStore((s) => s.setTerminalOpen)

  const [bookmarks, setBookmarks] = useState<Bookmark[]>([])
  const [recent, setRecent] = useState<RecentItem[]>([])
  const [search, setSearch] = useState('')

  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setOpen(!open)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open, setOpen])

  useEffect(() => {
    if (open) {
      void bookmarksApi.list().then((r) => setBookmarks(r.bookmarks)).catch(() => {})
      void recentApi.list(10).then((r) => setRecent(r.recent)).catch(() => {})
    }
  }, [open])

  function run(fn: () => void) {
    fn()
    setOpen(false)
    setSearch('')
  }

  if (!open) return null

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center bg-black/30 pt-[15vh]" onClick={() => setOpen(false)}>
      <Command
        className="ferry-pop w-full max-w-md overflow-hidden rounded-lg border border-rule bg-paper shadow-[var(--shadow-float)]"
        data-state="open"
        onClick={(e) => e.stopPropagation()}
      >
        <Command.Input
          autoFocus
          value={search}
          onValueChange={setSearch}
          placeholder="Go to path, action, bookmark…"
          className="w-full border-b border-rule bg-paper px-3 py-2.5 text-[13px] text-ink outline-none"
        />
        <Command.List className="max-h-80 overflow-y-auto p-1">
          <Command.Empty className="px-3 py-3 text-[12.5px] text-ink-3">No results.</Command.Empty>
          {search.startsWith('/') && (
            <Command.Group heading="Go to" className="px-2 py-1 text-[11.5px] text-ink-3">
              <Command.Item
                value={`go-${search}`}
                onSelect={() => run(() => void navigate(search))}
                className="cursor-pointer rounded px-2 py-1.5 text-[13px] text-ink font-mono-ferry data-[selected=true]:bg-well"
              >
                Go to {search}
              </Command.Item>
            </Command.Group>
          )}
          <Command.Group heading="Actions" className="px-2 py-1 text-[11.5px] text-ink-3">
            <Command.Item onSelect={() => run(() => update({ showHidden: !showHidden }))} className="cursor-pointer rounded px-2 py-1.5 text-[13px] text-ink data-[selected=true]:bg-well">
              Toggle hidden files
            </Command.Item>
            <Command.Item onSelect={() => run(() => setTheme(theme === 'dark' ? 'light' : 'dark'))} className="cursor-pointer rounded px-2 py-1.5 text-[13px] text-ink data-[selected=true]:bg-well">
              Toggle theme
            </Command.Item>
            <Command.Item onSelect={() => run(() => setTerminalOpen(!terminalOpen))} className="flex cursor-pointer items-center justify-between rounded px-2 py-1.5 text-[13px] text-ink data-[selected=true]:bg-well">
              <span>{terminalOpen ? 'Close terminal' : 'Open terminal'}</span>
              <kbd className="font-mono-ferry text-[11px] text-ink-3">{modKeyLabel()} `</kbd>
            </Command.Item>
            <Command.Item onSelect={() => run(() => openTab({ kind: 'files', path: '/', title: 'Files', id: 'files' }))} className="flex cursor-pointer items-center justify-between rounded px-2 py-1.5 text-[13px] text-ink data-[selected=true]:bg-well">
              <span>Go to files</span>
              <kbd className="font-mono-ferry text-[11px] text-ink-3">{modKeyLabel()}B</kbd>
            </Command.Item>
          </Command.Group>
          {bookmarks.length > 0 && (
            <Command.Group heading="Bookmarks" className="px-2 py-1 text-[11.5px] text-ink-3">
              {bookmarks.map((b) => (
                <Command.Item key={b.id} onSelect={() => run(() => void navigate(b.path))} className="cursor-pointer rounded px-2 py-1.5 text-[13px] text-ink data-[selected=true]:bg-well">
                  {b.label || b.path}
                </Command.Item>
              ))}
            </Command.Group>
          )}
          {recent.length > 0 && (
            <Command.Group heading="Recent" className="px-2 py-1 text-[11.5px] text-ink-3">
              {recent.map((r) => (
                <Command.Item key={r.path} onSelect={() => run(() => void navigate(r.kind === 'dir' ? r.path : r.path))} className="cursor-pointer rounded px-2 py-1.5 text-[13px] text-ink font-mono-ferry data-[selected=true]:bg-well">
                  {r.path}
                </Command.Item>
              ))}
            </Command.Group>
          )}
        </Command.List>
      </Command>
    </div>
  )
}
