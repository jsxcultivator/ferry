import { Suspense, lazy, useEffect, useState } from 'react'
import { ChevronRight, Folder, Pencil, Plus, Star, X } from 'lucide-react'
import { bookmarksApi, fsApi, recentApi, type Bookmark, type Entry, type RecentItem } from '@/lib/api'
import { cn, formatBytes } from '@/lib/utils'
import { joinPath } from '@/lib/path'
import type { RailSection } from './ActivityRail'

const SearchPanel = lazy(() => import('@/components/search/SearchPanel'))

/**
 * The sidebar tree root should read like a path crumb, not a raw server
 * filesystem path. `root_label` is meant to be a short display name
 * ("srv", "home"); if the backend instead hands back an absolute path
 * (common for ad-hoc/demo setups bind-mounting an arbitrary host dir),
 * showing it verbatim leaks the host's directory layout. Fall back to "/".
 */
export function displayRootLabel(rootLabel: string): string {
  if (!rootLabel || rootLabel === '/') return '/'
  if (rootLabel.startsWith('/')) return '/'
  return rootLabel
}

interface TreeNodeState {
  loaded: boolean
  open: boolean
  children: Entry[]
}

function TreeNode({
  path,
  name,
  depth,
  currentPath,
  onNavigate,
}: {
  path: string
  name: string
  depth: number
  currentPath: string
  onNavigate: (p: string) => void
}) {
  const [state, setState] = useState<TreeNodeState>({ loaded: false, open: false, children: [] })

  async function toggle() {
    if (!state.open && !state.loaded) {
      try {
        const res = await fsApi.list({ path, hidden: false, sort: 'name', order: 'asc', limit: 2000 })
        setState({ loaded: true, open: true, children: res.entries.filter((e) => e.type === 'dir') })
        return
      } catch {
        setState((s) => ({ ...s, loaded: true }))
      }
    }
    setState((s) => ({ ...s, open: !s.open }))
  }

  const active = currentPath === path

  return (
    <div>
      <button
        onClick={() => {
          onNavigate(path)
          void toggle()
        }}
        className={cn(
          'flex w-full items-center gap-1 rounded px-1 py-1 text-left text-[13px]',
          active ? 'bg-ink text-on-ink' : 'text-ink hover:bg-well',
        )}
        style={{ paddingLeft: depth * 14 + 4 }}
      >
        <ChevronRight size={12} className={cn('shrink-0 transition-transform', state.open && 'rotate-90')} />
        <Folder size={13} className={cn('shrink-0', active ? 'text-on-ink' : 'text-ink')} />
        <span className="truncate">{name}</span>
      </button>
      {state.open &&
        state.children.map((c) => (
          <TreeNode key={c.path} path={c.path} name={c.name} depth={depth + 1} currentPath={currentPath} onNavigate={onNavigate} />
        ))}
    </div>
  )
}

export function Sidebar({
  section,
  currentPath,
  rootLabel,
  onNavigate,
  disk,
}: {
  section: RailSection
  currentPath: string
  rootLabel: string
  onNavigate: (p: string) => void
  disk: { total: number; free: number } | null
}) {
  const [bookmarks, setBookmarks] = useState<Bookmark[]>([])
  const [recent, setRecent] = useState<RecentItem[]>([])
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')

  async function loadBookmarks() {
    try {
      setBookmarks((await bookmarksApi.list()).bookmarks)
    } catch {
      /* ignore */
    }
  }
  async function loadRecent() {
    try {
      setRecent((await recentApi.list(30)).recent)
    } catch {
      /* ignore */
    }
  }

  useEffect(() => {
    void loadBookmarks()
    void loadRecent()
  }, [])

  const usedPct = disk ? Math.min(100, Math.round(((disk.total - disk.free) / disk.total) * 100)) : null

  return (
    <aside className="flex h-full w-[248px] flex-col border-r border-rule bg-shelf">
      <div className={cn('flex-1', section === 'search' ? 'overflow-hidden' : 'overflow-y-auto px-2 py-2')}>
        {section === 'explorer' && (
          <>
            <div className="mb-1 px-1 text-[12.5px] font-medium text-ink-2">Explorer</div>
            <TreeNode path="/" name={displayRootLabel(rootLabel)} depth={0} currentPath={currentPath} onNavigate={onNavigate} />

            <div className="mb-1 mt-4 flex items-center justify-between px-1 text-[12.5px] font-medium text-ink-2">
              <span>Bookmarks</span>
              <button
                aria-label="Bookmark current folder"
                title="Bookmark current folder"
                onClick={async () => {
                  await bookmarksApi.add(currentPath, currentPath.split('/').filter(Boolean).pop() || rootLabel)
                  void loadBookmarks()
                }}
                className="text-ink-3 hover:text-ink"
              >
                <Plus size={13} />
              </button>
            </div>
            {bookmarks.length === 0 && <p className="px-1 text-[12px] text-ink-3">No bookmarks yet.</p>}
            {bookmarks.map((b) => (
              <div key={b.id} className="group flex items-center">
                {renamingId === b.id ? (
                  <input
                    autoFocus
                    value={renameValue}
                    onChange={(e) => setRenameValue(e.target.value)}
                    onBlur={async () => {
                      await bookmarksApi.rename(b.id, renameValue)
                      setRenamingId(null)
                      void loadBookmarks()
                    }}
                    onKeyDown={async (e) => {
                      if (e.key === 'Enter') {
                        await bookmarksApi.rename(b.id, renameValue)
                        setRenamingId(null)
                        void loadBookmarks()
                      } else if (e.key === 'Escape') setRenamingId(null)
                    }}
                    className="flex-1 rounded border border-signal bg-paper px-1 py-0.5 text-[13px] text-ink outline-none"
                  />
                ) : (
                  <button
                    onClick={() => onNavigate(b.path)}
                    className="flex flex-1 items-center gap-1 truncate rounded px-1 py-1 text-left text-[13px] text-ink hover:bg-well"
                  >
                    <Star size={12} className="shrink-0 text-ink-2" />
                    <span className="truncate">{b.label || b.path}</span>
                  </button>
                )}
                <button
                  aria-label={`Rename bookmark ${b.label}`}
                  onClick={() => {
                    setRenamingId(b.id)
                    setRenameValue(b.label || b.path)
                  }}
                  className="hidden h-5 w-5 items-center justify-center rounded text-ink-3 hover:bg-well hover:text-ink group-hover:flex"
                >
                  <Pencil size={10} />
                </button>
                <button
                  aria-label={`Remove bookmark ${b.label}`}
                  onClick={async () => {
                    await bookmarksApi.remove(b.id)
                    void loadBookmarks()
                  }}
                  className="hidden h-5 w-5 items-center justify-center rounded text-ink-3 hover:bg-well hover:text-ink group-hover:flex"
                >
                  <X size={11} />
                </button>
              </div>
            ))}
          </>
        )}

        {section === 'recent' && (
          <>
            <div className="mb-1 flex items-center justify-between px-1 text-[12.5px] font-medium text-ink-2">
              <span>Recent</span>
              <button
                className="text-ink-3 hover:text-ink"
                onClick={async () => {
                  if (!window.confirm('Clear recent history?')) return
                  await recentApi.clear()
                  void loadRecent()
                }}
              >
                Clear history
              </button>
            </div>
            {recent.length === 0 && <p className="px-1 text-[12px] text-ink-3">Nothing opened yet.</p>}
            {recent.map((r) => (
              <button
                key={r.path}
                onClick={() => onNavigate(r.kind === 'dir' ? r.path : joinPath(r.path.split('/').slice(0, -1).join('/') || '/', ''))}
                className="flex w-full items-center gap-1 truncate rounded px-1 py-1 text-left text-[13px] text-ink hover:bg-well"
              >
                <span className="truncate">{r.path}</span>
              </button>
            ))}
          </>
        )}

        {section === 'bookmarks' && (
          <>
            <div className="mb-1 px-1 text-[12.5px] font-medium text-ink-2">Bookmarks</div>
            {bookmarks.length === 0 && <p className="px-1 text-[12px] text-ink-3">No bookmarks yet. Right-click a folder to add one.</p>}
            {bookmarks.map((b) => (
              <button
                key={b.id}
                onClick={() => onNavigate(b.path)}
                className="flex w-full items-center gap-1 truncate rounded px-1 py-1 text-left text-[13px] text-ink hover:bg-well"
              >
                <Star size={12} className="shrink-0 text-ink-2" />
                <span className="truncate">{b.label || b.path}</span>
              </button>
            ))}
          </>
        )}

        {section === 'search' && (
          <Suspense fallback={null}>
            <div className="h-full">
              <SearchPanel />
            </div>
          </Suspense>
        )}
      </div>

      {disk && usedPct !== null && (
        <div className="border-t border-rule px-3 py-2">
          <div className="mb-1 flex justify-between text-[11.5px] text-ink-3">
            <span>Disk</span>
            <span className={usedPct > 90 ? 'text-warn' : undefined}>{usedPct}% · {formatBytes(disk.free)} free</span>
          </div>
          <div className="h-1 rounded-full bg-well">
            <div className={cn('h-1 rounded-full', usedPct > 90 ? 'bg-warn' : 'bg-ink-2')} style={{ width: `${usedPct}%` }} />
          </div>
        </div>
      )}
    </aside>
  )
}
