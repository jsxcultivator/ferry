import { useEffect, useMemo, useRef, useState } from 'react'
import { useVirtualizer } from '@tanstack/react-virtual'
import type { Entry } from '@/lib/api'
import { fsApi } from '@/lib/api'
import { FileIcon, isPreviewableImage } from '@/lib/file-icons'
import { cn } from '@/lib/utils'
import { useFsStore } from '@/store/fs'
import { rectFromPoints, rectsIntersect, isMarqueeDrag, gridIndexFromDelta, type Rect } from '@/lib/marquee'
import { ContextMenu, ContextMenuTrigger } from '@/components/ui/context-menu'
import { EntryContextMenuItems, type EntryActions } from './EntryContextMenu'

const TILE_W = 112
const TILE_H = 104
const LONG_PRESS_MS = 500

export function FileGrid({
  entries,
  loading,
  error,
  actions,
  isMobile,
  selectionMode,
  onEnterSelectionMode,
  onDropFilesToFolder,
}: {
  entries: Entry[]
  loading: boolean
  error: string | null
  actions: EntryActions
  isMobile: boolean
  selectionMode: boolean
  onEnterSelectionMode: (entry: Entry) => void
  onDropFilesToFolder: (folder: Entry, items: DataTransferItemList) => void
}) {
  const selection = useFsStore((s) => s.selection)
  const setSelection = useFsStore((s) => s.setSelection)
  const cursor = useFsStore((s) => s.cursor)
  const setCursor = useFsStore((s) => s.setCursor)
  const anchor = useFsStore((s) => s.anchor)
  const setAnchor = useFsStore((s) => s.setAnchor)

  const parentRef = useRef<HTMLDivElement>(null)
  const [cols, setCols] = useState(6)
  const [dropTargetPath, setDropTargetPath] = useState<string | null>(null)
  const [marquee, setMarquee] = useState<{ start: { x: number; y: number }; rect: Rect } | null>(null)
  const tileElsRef = useRef<Map<string, HTMLElement>>(new Map())
  const longPressTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const longPressTriggered = useRef(false)

  const rows = Math.ceil(entries.length / cols)
  const rowVirtualizer = useVirtualizer({
    count: rows,
    getScrollElement: () => parentRef.current,
    estimateSize: () => TILE_H,
    overscan: 4,
  })

  // Infinite pagination, grid view: see FileList.tsx for the rationale.
  const storeEntries = useFsStore((s) => s.entries)
  const storeTotal = useFsStore((s) => s.total)
  const loadMore = useFsStore((s) => s.loadMore)
  const virtualRows = rowVirtualizer.getVirtualItems()
  const lastVirtualRow = virtualRows.length ? virtualRows[virtualRows.length - 1].index : 0
  useEffect(() => {
    if (storeEntries.length >= storeTotal) return
    if ((lastVirtualRow + 1) * cols >= entries.length - 20) void loadMore()
  }, [lastVirtualRow, cols, entries.length, storeEntries.length, storeTotal, loadMore])

  function measureCols() {
    const w = parentRef.current?.clientWidth ?? 0
    setCols(Math.max(1, Math.floor(w / TILE_W)))
  }

  const containerRef = (el: HTMLDivElement | null) => {
    parentRef.current = el
    if (el) measureCols()
  }

  useMemo(() => {
    const el = parentRef.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => measureCols())
    ro.observe(el)
    return () => ro.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [parentRef.current])

  function openEntry(e: Entry) {
    actions.open(e)
  }

  function onTileClick(e: React.MouseEvent, entry: Entry, index: number) {
    if (isMobile && longPressTriggered.current) {
      longPressTriggered.current = false
      return
    }
    if (isMobile && !selectionMode) { openEntry(entry); return }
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

  function onContainerMouseDown(e: React.MouseEvent) {
    if (isMobile || e.button !== 0) return
    if ((e.target as HTMLElement).closest('[data-tile]')) return
    // See FileList.tsx: portal'd menus bubble through the React tree but
    // aren't real DOM descendants here, so guard against misreading a menu
    // click as empty-space and clearing the selection.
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
    for (const [path, el] of tileElsRef.current) {
      const r = el.getBoundingClientRect()
      const relRect: Rect = { x: r.left - containerRect.left, y: r.top - containerRect.top, w: r.width, h: r.height }
      if (rectsIntersect(rect, relRect)) hit.add(path)
    }
    setSelection(e.ctrlKey || e.metaKey ? new Set([...selection, ...hit]) : hit)
  }
  function onContainerMouseUp() { setMarquee(null) }

  function onKeyDown(e: React.KeyboardEvent) {
    const idx = entries.findIndex((v) => v.path === cursor)
    const dirs: Record<string, 'up' | 'down' | 'left' | 'right'> = {
      ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right',
    }
    if (dirs[e.key]) {
      e.preventDefault()
      const base = idx === -1 ? 0 : idx
      const next = gridIndexFromDelta(base, dirs[e.key], cols, entries.length)
      const entry = entries[next]
      if (entry) {
        setCursor(entry.path)
        setSelection(new Set([entry.path]))
        setAnchor(entry.path)
        rowVirtualizer.scrollToIndex(Math.floor(next / cols))
      }
    } else if (e.key === 'Enter') {
      const entry = entries.find((v) => v.path === cursor)
      if (entry) openEntry(entry)
    }
  }

  return (
    <div
      ref={containerRef}
      tabIndex={0}
      role="listbox"
      aria-multiselectable
      onKeyDown={onKeyDown}
      onMouseDown={onContainerMouseDown}
      onMouseMove={onContainerMouseMove}
      onMouseUp={onContainerMouseUp}
      className="relative flex-1 overflow-auto outline-none p-2"
    >
      {loading && <GridSkeleton />}
      {!loading && error && <div className="p-4 text-[12.5px] text-danger">{error}</div>}
      {!loading && !error && entries.length === 0 && (
        <div className="p-6 text-[12.5px] text-ink-3">This folder is empty. Drop files here or press N to create one.</div>
      )}

      {!loading && (
        <div style={{ height: rowVirtualizer.getTotalSize(), position: 'relative' }}>
          {rowVirtualizer.getVirtualItems().map((vrow) => {
            const start = vrow.index * cols
            const rowEntries = entries.slice(start, start + cols)
            return (
              <div
                key={vrow.key}
                style={{ position: 'absolute', top: 0, left: 0, width: '100%', height: vrow.size, transform: `translateY(${vrow.start}px)`, display: 'flex', gap: 4 }}
              >
                {rowEntries.map((entry, i) => {
                  const index = start + i
                  const selected = selection.has(entry.path)
                  const isCursor = cursor === entry.path
                  const canThumb = entry.type === 'file' && isPreviewableImage(entry.name, entry.size)
                  return (
                    <GridTile
                      key={entry.path}
                      entry={entry}
                      selected={selected}
                      isCursor={isCursor}
                      canThumb={canThumb}
                      isMobile={isMobile}
                      actions={actions}
                      selection={selection}
                      dropTargetPath={dropTargetPath}
                      tileElsRef={tileElsRef}
                      onClick={(e) => onTileClick(e, entry, index)}
                      onDoubleClick={() => !isMobile && openEntry(entry)}
                      onPointerDownCapture={() => {
                        if (!isMobile) return
                        longPressTriggered.current = false
                        longPressTimer.current = setTimeout(() => {
                          longPressTriggered.current = true
                          onEnterSelectionMode(entry)
                        }, LONG_PRESS_MS)
                      }}
                      onPointerUpCapture={() => { if (longPressTimer.current) clearTimeout(longPressTimer.current) }}
                      setDropTargetPath={setDropTargetPath}
                      onDropFilesToFolder={onDropFilesToFolder}
                    />
                  )
                })}
              </div>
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
  )
}

function GridTile({
  entry,
  selected,
  isCursor,
  canThumb,
  isMobile,
  actions,
  selection,
  dropTargetPath,
  tileElsRef,
  onClick,
  onDoubleClick,
  onPointerDownCapture,
  onPointerUpCapture,
  setDropTargetPath,
  onDropFilesToFolder,
}: {
  entry: Entry
  selected: boolean
  isCursor: boolean
  canThumb: boolean
  isMobile: boolean
  actions: EntryActions
  selection: Set<string>
  dropTargetPath: string | null
  tileElsRef: React.MutableRefObject<Map<string, HTMLElement>>
  onClick: (e: React.MouseEvent) => void
  onDoubleClick: () => void
  onPointerDownCapture: () => void
  onPointerUpCapture: () => void
  setDropTargetPath: (p: string | null) => void
  onDropFilesToFolder: (folder: Entry, items: DataTransferItemList) => void
}) {
  const tile = (
    <div
      data-tile
      ref={(el) => { if (el) tileElsRef.current.set(entry.path, el); else tileElsRef.current.delete(entry.path) }}
      role="option"
      aria-selected={selected}
      onClick={onClick}
      onDoubleClick={onDoubleClick}
      onPointerDownCapture={onPointerDownCapture}
      onPointerUpCapture={onPointerUpCapture}
      draggable={!isMobile}
      onDragStart={(e) => {
        const paths = selected ? [...selection] : [entry.path]
        e.dataTransfer.setData('application/x-ferry-paths', JSON.stringify(paths))
      }}
      onDragOver={(e) => { if (entry.type === 'dir') { e.preventDefault(); setDropTargetPath(entry.path) } }}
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
          try { await (copy ? fsApi.copy : fsApi.move)(paths, entry.path, 'fail') } catch { /* handled upstream */ }
        } else if (e.dataTransfer.items?.length) {
          onDropFilesToFolder(entry, e.dataTransfer.items)
        }
      }}
      style={{ width: TILE_W, height: TILE_H }}
      className={cn(
        'flex shrink-0 flex-col items-center justify-start gap-1.5 rounded px-1.5 pt-3 text-center',
        selected ? 'bg-ink text-on-ink' : 'text-ink hover:bg-well',
        isCursor && !selected && 'ring-1 ring-inset ring-ink',
        dropTargetPath === entry.path && 'outline-dashed outline-2 outline-signal outline-offset-[-2px] bg-signal/[0.04]',
      )}
    >
      {canThumb ? (
        <img loading="lazy" src={fsApi.rawUrl(entry.path)} alt="" className="h-10 w-10 rounded-sm object-cover" />
      ) : (
        <FileIcon entry={entry} size={32} selected={selected} />
      )}
      <span className="line-clamp-2 w-full text-[12px] leading-tight break-words">{entry.name}</span>
    </div>
  )

  // See FileList.tsx: skip Radix's ContextMenuTrigger (and its competing
  // internal long-press-to-open handling) on mobile, since no context menu
  // content is ever shown there.
  if (isMobile) return tile
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>{tile}</ContextMenuTrigger>
      <EntryContextMenuItems entry={entry} actions={actions} />
    </ContextMenu>
  )
}

function GridSkeleton() {
  return (
    <div className="flex flex-wrap gap-1">
      {Array.from({ length: 24 }).map((_, i) => (
        <div key={i} style={{ width: TILE_W, height: TILE_H }} className="flex flex-col items-center gap-2 pt-3">
          <div className="h-8 w-8 rounded bg-well" />
          <div className="h-2.5 w-14 rounded bg-well" />
        </div>
      ))}
    </div>
  )
}
