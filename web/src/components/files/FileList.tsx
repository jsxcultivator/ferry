import { useEffect, useRef, useState } from 'react'
import { useVirtualizer } from '@tanstack/react-virtual'
import { ArrowDown, ArrowUp } from 'lucide-react'
import type { Entry } from '@/lib/api'
import { fsApi } from '@/lib/api'
import { FileIcon } from '@/lib/file-icons'
import { formatOwner } from '@/lib/owner-format'
import { cn, formatBytes, formatNaturalDate } from '@/lib/utils'
import { useFsStore, type SortKey } from '@/store/fs'
import { usePrefsStore } from '@/store/prefs'
import { rectFromPoints, rectsIntersect, isMarqueeDrag, type Rect } from '@/lib/marquee'
import { ContextMenu, ContextMenuTrigger } from '@/components/ui/context-menu'
import { EntryContextMenuItems, type EntryActions } from './EntryContextMenu'

const LONG_PRESS_MS = 500

export function FileList({
  entries,
  loading,
  error,
  actions,
  isMobile,
  selectionMode,
  onEnterSelectionMode,
  renaming,
  renameValue,
  onRenameChange,
  onRenameCommit,
  onRenameCancel,
  onDropFilesToFolder,
}: {
  entries: Entry[]
  loading: boolean
  error: string | null
  actions: EntryActions
  isMobile: boolean
  selectionMode: boolean
  onEnterSelectionMode: (entry: Entry) => void
  renaming: string | null
  renameValue: string
  onRenameChange: (v: string) => void
  onRenameCommit: () => void
  onRenameCancel: () => void
  onDropFilesToFolder: (folder: Entry, items: DataTransferItemList) => void
}) {
  const selection = useFsStore((s) => s.selection)
  const setSelection = useFsStore((s) => s.setSelection)
  const cursor = useFsStore((s) => s.cursor)
  const setCursor = useFsStore((s) => s.setCursor)
  const anchor = useFsStore((s) => s.anchor)
  const setAnchor = useFsStore((s) => s.setAnchor)
  const sort = useFsStore((s) => s.sort)
  const order = useFsStore((s) => s.order)
  const setSort = useFsStore((s) => s.setSort)
  const compact = usePrefsStore((s) => s.compact)

  const parentRef = useRef<HTMLDivElement>(null)
  // Mobile rows are two lines (name / size · date) with 48px+ touch targets.
  const rowH = isMobile ? 56 : compact ? 26 : 30
  const rowVirtualizer = useVirtualizer({
    count: entries.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => rowH,
    overscan: 12,
  })
  // Row height changes with the breakpoint or the compact pref; re-measure
  // so rows don't overlap after a resize.
  useEffect(() => {
    rowVirtualizer.measure()
  }, [rowH, rowVirtualizer])

  // Infinite pagination: fetch the next page once the virtualizer's range
  // nears the end of what's currently loaded (20k-file dirs load in 2000-row
  // pages). Uses the unfiltered store state, since `entries` here may be a
  // filtered/hidden-pruned view smaller than the full loaded set.
  const storeEntries = useFsStore((s) => s.entries)
  const storeTotal = useFsStore((s) => s.total)
  const loadMore = useFsStore((s) => s.loadMore)
  const virtualItems = rowVirtualizer.getVirtualItems()
  const lastVirtualIndex = virtualItems.length ? virtualItems[virtualItems.length - 1].index : 0
  useEffect(() => {
    if (storeEntries.length >= storeTotal) return
    if (lastVirtualIndex >= entries.length - 20) void loadMore()
  }, [lastVirtualIndex, entries.length, storeEntries.length, storeTotal, loadMore])

  const [dropTargetPath, setDropTargetPath] = useState<string | null>(null)
  const [marquee, setMarquee] = useState<{ start: { x: number; y: number }; rect: Rect } | null>(null)
  const rowElsRef = useRef<Map<string, HTMLElement>>(new Map())
  const longPressTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const longPressTriggered = useRef(false)

  function openEntry(e: Entry) {
    actions.open(e)
  }

  function onRowPointerDown(e: React.PointerEvent, entry: Entry) {
    if (isMobile) {
      longPressTriggered.current = false
      longPressTimer.current = setTimeout(() => {
        longPressTriggered.current = true
        onEnterSelectionMode(entry)
      }, LONG_PRESS_MS)
      return
    }
    if (e.button !== 0) return
  }
  function onRowPointerUp() {
    if (longPressTimer.current) {
      clearTimeout(longPressTimer.current)
      longPressTimer.current = null
    }
  }

  function onRowClick(e: React.MouseEvent, entry: Entry, index: number) {
    // A completed long-press already entered selection mode for this tap;
    // the browser still fires a trailing click on touchend, which must not
    // also open the entry (or re-toggle the row it just long-pressed).
    if (isMobile && longPressTriggered.current) {
      longPressTriggered.current = false
      return
    }
    if (isMobile && !selectionMode) {
      openEntry(entry)
      return
    }
    if (isMobile && selectionMode) {
      const next = new Set(selection)
      if (next.has(entry.path)) next.delete(entry.path)
      else next.add(entry.path)
      setSelection(next)
      return
    }
    if (e.shiftKey && anchor) {
      const aIdx = entries.findIndex((v) => v.path === anchor)
      const [lo, hi] = aIdx < index ? [aIdx, index] : [index, aIdx]
      setSelection(new Set(entries.slice(lo, hi + 1).map((v) => v.path)))
    } else if (e.ctrlKey || e.metaKey) {
      const next = new Set(selection)
      if (next.has(entry.path)) next.delete(entry.path)
      else next.add(entry.path)
      setSelection(next)
      setAnchor(entry.path)
    } else {
      setSelection(new Set([entry.path]))
      setAnchor(entry.path)
    }
    setCursor(entry.path)
  }

  // ---- Rubber-band marquee selection (mouse drag starting on empty space) ----
  function onContainerMouseDown(e: React.MouseEvent) {
    if (isMobile || e.button !== 0) return
    if ((e.target as HTMLElement).closest('[data-row]')) return
    // React portals (context menu, dropdowns) bubble through the React tree
    // but are NOT real DOM descendants of this container. Ignore anything
    // whose real DOM target isn't actually inside us, or an open menu click
    // gets misread as "click on empty space" and wipes the selection.
    if (!(e.currentTarget as HTMLElement).contains(e.target as Node)) return
    const containerRect = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const start = { x: e.clientX - containerRect.left, y: e.clientY - containerRect.top }
    setMarquee({ start, rect: { x: start.x, y: start.y, w: 0, h: 0 } })
    if (!e.ctrlKey && !e.metaKey) setSelection(new Set())
  }
  function onContainerMouseMove(e: React.MouseEvent) {
    if (!marquee) return
    const containerRect = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const cur = { x: e.clientX - containerRect.left, y: e.clientY - containerRect.top }
    if (!isMarqueeDrag(marquee.start.x, marquee.start.y, cur.x, cur.y)) return
    const rect = rectFromPoints(marquee.start.x, marquee.start.y, cur.x, cur.y)
    setMarquee({ start: marquee.start, rect })
    const hit = new Set<string>()
    for (const [path, el] of rowElsRef.current) {
      const r = el.getBoundingClientRect()
      const relRect: Rect = { x: r.left - containerRect.left, y: r.top - containerRect.top, w: r.width, h: r.height }
      if (rectsIntersect(rect, relRect)) hit.add(path)
    }
    setSelection(e.ctrlKey || e.metaKey ? new Set([...selection, ...hit]) : hit)
  }
  function onContainerMouseUp() {
    setMarquee(null)
  }

  function onKeyDown(e: React.KeyboardEvent) {
    const idx = entries.findIndex((v) => v.path === cursor)
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      const next = entries[Math.min(entries.length - 1, idx + 1)]
      if (next) {
        setCursor(next.path)
        if (!e.shiftKey) { setSelection(new Set([next.path])); setAnchor(next.path) }
        rowVirtualizer.scrollToIndex(Math.min(entries.length - 1, idx + 1))
      }
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      const prev = entries[Math.max(0, idx - 1)]
      if (prev) {
        setCursor(prev.path)
        if (!e.shiftKey) { setSelection(new Set([prev.path])); setAnchor(prev.path) }
        rowVirtualizer.scrollToIndex(Math.max(0, idx - 1))
      }
    } else if (e.key === 'Enter') {
      const entry = entries.find((v) => v.path === cursor)
      if (entry) openEntry(entry)
    }
  }

  const showOwner = true // column itself hides responsively via CSS below ~1100px

  return (
    <div className="flex h-full min-h-0 flex-1 flex-col">
      {!isMobile && (
        <div className="flex h-7 shrink-0 items-center border-b border-rule bg-shelf px-3 text-[11.5px] font-medium text-ink-2">
          <SortableHeader label="Name" k="name" sort={sort} order={order} onSort={setSort} className="flex-1" />
          <SortableHeader label="Size" k="size" sort={sort} order={order} onSort={setSort} className="w-20 justify-end" />
          <SortableHeader label="Modified" k="mtime" sort={sort} order={order} onSort={setSort} className="w-28 justify-end" />
          <span className="font-mono-ferry w-24 shrink-0 text-right">Permissions</span>
          {showOwner && <span className="hidden min-[1100px]:inline w-32 shrink-0 text-right">Owner</span>}
        </div>
      )}

      <div
        ref={parentRef}
        tabIndex={0}
        role="listbox"
        aria-multiselectable
        onKeyDown={onKeyDown}
        onMouseDown={onContainerMouseDown}
        onMouseMove={onContainerMouseMove}
        onMouseUp={onContainerMouseUp}
        className="relative flex-1 overflow-auto outline-none"
      >
        {loading && <ListSkeleton rowH={rowH} />}
        {!loading && error && <div className="p-4 text-[12.5px] text-danger">{error}</div>}
        {!loading && !error && entries.length === 0 && (
          <div className="p-6 text-[12.5px] text-ink-3">
            This folder is empty. Drop files here or press N to create one.
          </div>
        )}

        {!loading && (
          <div style={{ height: rowVirtualizer.getTotalSize(), position: 'relative' }}>
            {rowVirtualizer.getVirtualItems().map((vi) => {
              const entry = entries[vi.index]
              const selected = selection.has(entry.path)
              const isCursor = cursor === entry.path
              const isRenaming = renaming === entry.path
              // Radix's ContextMenuTrigger implements its own ~700ms
              // touch-long-press-to-open-menu handling internally, which
              // races our selection-mode long-press timer on the same
              // pointer events and swallows them. Mobile never shows the
              // context menu content anyway (see below), so skip the
              // trigger/portal machinery entirely there.
              const row = (
                <div
                  data-row
                      ref={(el) => { if (el) rowElsRef.current.set(entry.path, el); else rowElsRef.current.delete(entry.path) }}
                      role="option"
                      aria-selected={selected}
                      onClick={(e) => onRowClick(e, entry, vi.index)}
                      onDoubleClick={() => !isMobile && openEntry(entry)}
                      onPointerDown={(e) => onRowPointerDown(e, entry)}
                      onPointerUp={onRowPointerUp}
                      onPointerLeave={onRowPointerUp}
                      draggable={!isMobile}
                      onDragStart={(e) => {
                        const paths = selected ? [...selection] : [entry.path]
                        e.dataTransfer.setData('application/x-ferry-paths', JSON.stringify(paths))
                        e.dataTransfer.setData('text/ferry-path', entry.path)
                      }}
                      onDragOver={(e) => {
                        if (entry.type === 'dir') { e.preventDefault(); setDropTargetPath(entry.path) }
                      }}
                      onDragLeave={() => setDropTargetPath(null)}
                      onDrop={async (e) => {
                        e.preventDefault()
                        e.stopPropagation()
                        setDropTargetPath(null)
                        if (entry.type !== 'dir') return
                        const raw = e.dataTransfer.getData('application/x-ferry-paths')
                        if (raw) {
                          const paths: string[] = JSON.parse(raw)
                          const copy = e.altKey || e.ctrlKey
                          try {
                            await (copy ? fsApi.copy : fsApi.move)(paths, entry.path, 'fail')
                          } catch { /* FileBrowser-level conflict handling can be added later */ }
                        } else if (e.dataTransfer.items?.length) {
                          onDropFilesToFolder(entry, e.dataTransfer.items)
                        }
                      }}
                      style={{ position: 'absolute', top: 0, left: 0, width: '100%', height: vi.size, transform: `translateY(${vi.start}px)` }}
                      className={cn(
                        'flex items-center px-3 text-[13px]',
                        isMobile ? 'flex-col items-start justify-center gap-0.5 border-b border-rule' : '',
                        selected ? 'bg-ink text-on-ink' : 'text-ink hover:bg-well',
                        dropTargetPath === entry.path && 'outline-dashed outline-2 outline-signal outline-offset-[-2px] bg-signal/[0.04]',
                      )}
                    >
                      {isCursor && !isMobile && (
                        <span
                          className="absolute left-0 top-0 h-full w-[2px]"
                          style={{ background: selected ? 'var(--on-ink)' : 'var(--ink)' }}
                        />
                      )}
                      <div className={cn('flex items-center', isMobile ? 'w-full' : 'flex-1 min-w-0')}>
                        <FileIcon entry={entry} selected={selected} className="mr-2" />
                        {isRenaming ? (
                          <input
                            autoFocus
                            value={renameValue}
                            onChange={(e) => onRenameChange(e.target.value)}
                            onClick={(e) => e.stopPropagation()}
                            onKeyDown={(e) => {
                              if (e.key === 'Enter') onRenameCommit()
                              if (e.key === 'Escape') onRenameCancel()
                            }}
                            onBlur={onRenameCommit}
                            className="flex-1 rounded border border-signal bg-paper px-1 text-ink outline-none"
                          />
                        ) : (
                          <span className="min-w-0 flex-1 truncate">{entry.name}</span>
                        )}
                        {!isMobile && (
                          <>
                            <span className={cn('w-20 shrink-0 text-right font-ui tabular-nums', selected ? 'text-on-ink' : 'text-ink-2')}>
                              {entry.type === 'dir' ? '—' : formatBytes(entry.size)}
                            </span>
                            <span
                              className={cn('w-28 shrink-0 text-right tabular-nums', selected ? 'text-on-ink' : 'text-ink-2')}
                              title={new Date(entry.mtime).toLocaleString()}
                            >
                              {formatNaturalDate(entry.mtime)}
                            </span>
                            <span className={cn('font-mono-ferry w-24 shrink-0 text-right', selected ? 'text-on-ink' : 'text-ink-2')}>
                              {entry.mode_str}
                            </span>
                            {showOwner && (
                              <span
                                className={cn('hidden min-[1100px]:inline w-32 shrink-0 text-right truncate', selected ? 'text-on-ink' : 'text-ink-2')}
                                title={formatOwner(entry).title}
                              >
                                {formatOwner(entry).text}
                              </span>
                            )}
                          </>
                        )}
                      </div>
                      {isMobile && (
                        <span className={cn('text-[11.5px] tabular-nums', selected ? 'text-on-ink' : 'text-ink-2')}>
                          {entry.type === 'dir' ? 'Folder' : formatBytes(entry.size)} · {formatNaturalDate(entry.mtime)}
                        </span>
                      )}
                    </div>
                  )

              return isMobile ? (
                <div key={entry.path}>{row}</div>
              ) : (
                <ContextMenu key={entry.path}>
                  <ContextMenuTrigger asChild>{row}</ContextMenuTrigger>
                  <EntryContextMenuItems entry={entry} actions={actions} />
                </ContextMenu>
              )
            })}
          </div>
        )}

        {marquee && (
          <div
            className="pointer-events-none absolute border border-signal bg-signal/[0.08]"
            style={{ left: marquee.rect.x, top: marquee.rect.y, width: marquee.rect.w, height: marquee.rect.h }}
          />
        )}
      </div>
    </div>
  )
}

function SortableHeader({ label, k, sort, order, onSort, className }: {
  label: string; k: SortKey; sort: SortKey; order: 'asc' | 'desc'; onSort: (k: SortKey) => void; className?: string
}) {
  const active = sort === k
  return (
    <button onClick={() => onSort(k)} className={cn('flex items-center gap-1 hover:text-ink', active && 'text-ink', className)}>
      {label}
      {active && (order === 'asc' ? <ArrowUp size={11} /> : <ArrowDown size={11} />)}
    </button>
  )
}

function ListSkeleton({ rowH }: { rowH: number }) {
  return (
    <div className="p-1">
      {Array.from({ length: 10 }).map((_, i) => (
        <div key={i} className="flex items-center gap-2 px-3" style={{ height: rowH }}>
          <div className="h-3.5 w-3.5 rounded bg-well" />
          <div className="h-3 flex-1 max-w-[40%] rounded bg-well" />
        </div>
      ))}
    </div>
  )
}
