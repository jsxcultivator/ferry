import { useEffect, useMemo, useRef, useState } from 'react'
import { useVirtualizer } from '@tanstack/react-virtual'
import {
  ArrowDownAZ, File, Folder, FolderInput, RefreshCw, Grid2x2, List as ListIcon,
  ChevronLeft, ChevronRight, ChevronUp, Eye, EyeOff,
} from 'lucide-react'
import { fsApi, bookmarksApi, recentApi, type Entry } from '@/lib/api'
import { cn, formatBytes, formatRelativeTime } from '@/lib/utils'
import { joinPath } from '@/lib/path'
import { useFsStore } from '@/store/fs'
import { usePrefsStore } from '@/store/prefs'
import { useTabsStore } from '@/store/tabs'
import { useUploadStore, collectDroppedFiles } from '@/store/upload'
import { PathBar } from '@/components/shell/PathBar'
import { Tooltip } from '@/components/ui/tooltip'
import { Button } from '@/components/ui/button'
import {
  ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuSeparator, ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { toast } from 'sonner'
import { DeleteConfirmDialog } from './DeleteConfirmDialog'
import { ConflictDialog } from './ConflictDialog'
import { PropertiesDialog } from './PropertiesDialog'

export function FileBrowser() {
  const path = useFsStore((s) => s.path)
  const entries = useFsStore((s) => s.entries)
  const loading = useFsStore((s) => s.loading)
  const error = useFsStore((s) => s.error)
  const selection = useFsStore((s) => s.selection)
  const setSelection = useFsStore((s) => s.setSelection)
  const cursor = useFsStore((s) => s.cursor)
  const setCursor = useFsStore((s) => s.setCursor)
  const anchor = useFsStore((s) => s.anchor)
  const setAnchor = useFsStore((s) => s.setAnchor)
  const filter = useFsStore((s) => s.filter)
  const setFilter = useFsStore((s) => s.setFilter)
  const navigate = useFsStore((s) => s.navigate)
  const refresh = useFsStore((s) => s.refresh)
  const back = useFsStore((s) => s.back)
  const forward = useFsStore((s) => s.forward)
  const up = useFsStore((s) => s.up)
  const clipboard = useFsStore((s) => s.clipboard)
  const setClipboard = useFsStore((s) => s.setClipboard)

  const view = usePrefsStore((s) => s.view)
  const showHidden = usePrefsStore((s) => s.showHidden)
  const update = usePrefsStore((s) => s.update)
  const openTab = useTabsStore((s) => s.open)
  const enqueueUpload = useUploadStore((s) => s.enqueue)

  const [renaming, setRenaming] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [creating, setCreating] = useState<'file' | 'dir' | null>(null)
  const [createValue, setCreateValue] = useState('')
  const [deleteTargets, setDeleteTargets] = useState<Entry[] | null>(null)
  const [conflict, setConflict] = useState<{ names: string[]; sources: string[]; dest: string; op: 'copy' | 'move' } | null>(null)
  const [propsTarget, setPropsTarget] = useState<Entry | null>(null)
  const [dragOver, setDragOver] = useState(false)
  const [dropTargetPath, setDropTargetPath] = useState<string | null>(null)

  const parentRef = useRef<HTMLDivElement>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const folderInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    void navigate('/')
  }, [navigate])

  const visible = useMemo(() => {
    let list = entries
    if (!showHidden) list = list.filter((e) => !e.hidden)
    if (filter) list = list.filter((e) => e.name.toLowerCase().includes(filter.toLowerCase()))
    return list
  }, [entries, showHidden, filter])

  const rowVirtualizer = useVirtualizer({
    count: visible.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => 30,
    overscan: 12,
  })

  function openEntry(e: Entry) {
    if (e.type === 'dir') {
      void navigate(e.path)
      void recentApi.record(e.path, 'dir').catch(() => {})
    } else {
      openTab({ kind: 'editor', path: e.path, title: e.name })
      void recentApi.record(e.path, 'file').catch(() => {})
    }
  }

  function onRowClick(e: React.MouseEvent, entry: Entry, index: number) {
    if (e.shiftKey && anchor) {
      const aIdx = visible.findIndex((v) => v.path === anchor)
      const [lo, hi] = aIdx < index ? [aIdx, index] : [index, aIdx]
      setSelection(new Set(visible.slice(lo, hi + 1).map((v) => v.path)))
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

  async function doDelete(targets: Entry[]) {
    try {
      await fsApi.delete(targets.map((t) => t.path))
      toast.success(`Deleted ${targets.length} item${targets.length === 1 ? '' : 's'}`)
      setDeleteTargets(null)
      void refresh()
      setSelection(new Set())
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not delete.')
    }
  }

  async function doPaste(destDir: string) {
    if (!clipboard) return
    const op = clipboard.mode === 'cut' ? fsApi.move : fsApi.copy
    try {
      await op(clipboard.paths, destDir, 'fail')
      toast.success(`${clipboard.mode === 'cut' ? 'Moved' : 'Copied'} ${clipboard.paths.length} item${clipboard.paths.length === 1 ? '' : 's'}`)
      if (clipboard.mode === 'cut') setClipboard(null)
      void refresh()
    } catch (e: unknown) {
      const err = e as { code?: string; conflicts?: string[] }
      if (err.code === 'exists') {
        setConflict({ names: err.conflicts ?? [], sources: clipboard.paths, dest: destDir, op: clipboard.mode === 'cut' ? 'move' : 'copy' })
      } else {
        toast.error(e instanceof Error ? e.message : 'Could not complete the operation.')
      }
    }
  }

  async function resolveConflict(mode: 'skip' | 'rename' | 'overwrite') {
    if (!conflict) return
    const op = conflict.op === 'move' ? fsApi.move : fsApi.copy
    try {
      await op(conflict.sources, conflict.dest, mode)
      toast.success('Done')
      setConflict(null)
      setClipboard(null)
      void refresh()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not complete the operation.')
    }
  }

  function startRename(entry: Entry) {
    setRenaming(entry.path)
    setRenameValue(entry.name)
  }

  async function commitRename() {
    if (!renaming) return
    try {
      await fsApi.rename(renaming, renameValue)
      setRenaming(null)
      void refresh()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not rename.')
    }
  }

  async function commitCreate() {
    if (!creating || !createValue) {
      setCreating(null)
      return
    }
    try {
      const dest = joinPath(path, createValue)
      if (creating === 'file') await fsApi.touch(dest)
      else await fsApi.mkdir(dest)
      setCreating(null)
      setCreateValue('')
      void refresh()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not create.')
    }
  }

  function uploadFiles(files: FileList | { file: File; relPath: string }[], dir: string) {
    const list = Array.isArray(files)
      ? files
      : Array.from(files).map((f) => ({ file: f, relPath: f.name }))
    enqueueUpload(list.map((f) => ({ file: f.file, dir, relPath: f.relPath })))
  }

  function onKeyDown(e: React.KeyboardEvent) {
    const idx = visible.findIndex((v) => v.path === cursor)
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      const next = visible[Math.min(visible.length - 1, idx + 1)]
      if (next) {
        setCursor(next.path)
        setSelection(new Set([next.path]))
        setAnchor(next.path)
        rowVirtualizer.scrollToIndex(idx + 1)
      }
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      const prev = visible[Math.max(0, idx - 1)]
      if (prev) {
        setCursor(prev.path)
        setSelection(new Set([prev.path]))
        setAnchor(prev.path)
        rowVirtualizer.scrollToIndex(Math.max(0, idx - 1))
      }
    } else if (e.key === 'Enter') {
      const entry = visible.find((v) => v.path === cursor)
      if (entry) openEntry(entry)
    } else if (e.key === 'Backspace') {
      up()
    } else if ((e.ctrlKey || e.metaKey) && e.key === 'a') {
      e.preventDefault()
      setSelection(new Set(visible.map((v) => v.path)))
    } else if ((e.ctrlKey || e.metaKey) && e.key === 'c') {
      if (selection.size) setClipboard({ paths: [...selection], mode: 'copy' })
    } else if ((e.ctrlKey || e.metaKey) && e.key === 'x') {
      if (selection.size) setClipboard({ paths: [...selection], mode: 'cut' })
    } else if ((e.ctrlKey || e.metaKey) && e.key === 'v') {
      void doPaste(path)
    } else if (e.key === 'F2') {
      const entry = visible.find((v) => v.path === cursor)
      if (entry) startRename(entry)
    } else if (e.key === 'Delete') {
      const targets = visible.filter((v) => selection.has(v.path))
      if (targets.length) setDeleteTargets(targets)
    } else if (e.key === 'n' && !e.ctrlKey && !e.metaKey) {
      setCreating('file')
    } else if (e.key === 'N' && e.shiftKey) {
      setCreating('dir')
    } else if (e.key === '/') {
      e.preventDefault()
      document.getElementById('ferry-filter-input')?.focus()
    }
  }

  const sortedCols: { key: Entry['type'] extends string ? string : never }[] = []
  void sortedCols

  return (
    <div className="flex h-full min-h-0 flex-1 flex-col" onDragOver={(e) => e.preventDefault()}>
      {/* Toolbar */}
      <div className="flex h-10 items-center gap-1 border-b border-rule px-2">
        <Tooltip label="Back"><button onClick={back} className="flex h-6 w-6 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink"><ChevronLeft size={14} /></button></Tooltip>
        <Tooltip label="Forward"><button onClick={forward} className="flex h-6 w-6 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink"><ChevronRight size={14} /></button></Tooltip>
        <Tooltip label="Up"><button onClick={up} className="flex h-6 w-6 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink"><ChevronUp size={14} /></button></Tooltip>
        <Tooltip label="Refresh"><button onClick={() => void refresh()} className="flex h-6 w-6 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink"><RefreshCw size={13} /></button></Tooltip>
        <PathBar path={path} onNavigate={(p) => void navigate(p)} />
        <input
          id="ferry-filter-input"
          placeholder="Filter"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          className="h-6 w-28 rounded border border-rule bg-paper px-2 text-[12px] text-ink outline-none focus-visible:border-signal"
        />
        <Tooltip label="Toggle hidden files">
          <button onClick={() => update({ showHidden: !showHidden })} className="flex h-6 w-6 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink">
            {showHidden ? <Eye size={14} /> : <EyeOff size={14} />}
          </button>
        </Tooltip>
        <Tooltip label="Grid view">
          <button onClick={() => update({ view: 'grid' })} className={cn('flex h-6 w-6 items-center justify-center rounded hover:bg-well', view === 'grid' ? 'text-ink' : 'text-ink-2')}><Grid2x2 size={14} /></button>
        </Tooltip>
        <Tooltip label="List view">
          <button onClick={() => update({ view: 'list' })} className={cn('flex h-6 w-6 items-center justify-center rounded hover:bg-well', view === 'list' ? 'text-ink' : 'text-ink-2')}><ListIcon size={14} /></button>
        </Tooltip>
      </div>

      {/* Column header */}
      {view === 'list' && (
        <div className="flex h-7 items-center border-b border-rule bg-shelf px-3 text-[11.5px] font-medium text-ink-2">
          <span className="flex-1">Name</span>
          <span className="w-20 text-right">Size</span>
          <span className="w-28 text-right">Modified</span>
          <span className="w-24 text-right font-mono-ferry">Perms</span>
        </div>
      )}

      <div
        ref={parentRef}
        tabIndex={0}
        role="listbox"
        aria-multiselectable
        onKeyDown={onKeyDown}
        onDragEnter={() => setDragOver(true)}
        onDragLeave={() => setDragOver(false)}
        onDrop={async (e) => {
          e.preventDefault()
          setDragOver(false)
          if (e.dataTransfer.items?.length) {
            const files = await collectDroppedFiles(e.dataTransfer.items)
            if (files.length) uploadFiles(files, path)
          }
        }}
        className={cn('relative flex-1 overflow-auto outline-none', dragOver && 'outline-dashed outline-2 outline-signal')}
      >
        {loading && <div className="p-4 text-[12.5px] text-ink-3">Loading…</div>}
        {error && <div className="p-4 text-[12.5px] text-danger">{error}</div>}
        {!loading && !error && visible.length === 0 && (
          <div className="p-6 text-[12.5px] text-ink-3">
            This folder is empty. Drop files here or press N to create one.
          </div>
        )}

        <div style={{ height: rowVirtualizer.getTotalSize(), position: 'relative' }}>
          {rowVirtualizer.getVirtualItems().map((vi) => {
            const entry = visible[vi.index]
            const selected = selection.has(entry.path)
            const isRenaming = renaming === entry.path
            return (
              <ContextMenu key={entry.path}>
                <ContextMenuTrigger asChild>
                  <div
                    role="option"
                    aria-selected={selected}
                    onClick={(e) => onRowClick(e, entry, vi.index)}
                    onDoubleClick={() => openEntry(entry)}
                    draggable
                    onDragStart={(e) => e.dataTransfer.setData('text/ferry-path', entry.path)}
                    onDragOver={(e) => {
                      if (entry.type === 'dir') {
                        e.preventDefault()
                        setDropTargetPath(entry.path)
                      }
                    }}
                    onDragLeave={() => setDropTargetPath(null)}
                    onDrop={async (e) => {
                      e.preventDefault()
                      e.stopPropagation()
                      setDropTargetPath(null)
                      const draggedPath = e.dataTransfer.getData('text/ferry-path')
                      if (draggedPath && entry.type === 'dir') {
                        try {
                          await fsApi.move([draggedPath], entry.path, 'fail')
                          void refresh()
                        } catch {
                          /* conflict ignored in quick DnD path */
                        }
                      } else if (e.dataTransfer.items?.length && entry.type === 'dir') {
                        const files = await collectDroppedFiles(e.dataTransfer.items)
                        if (files.length) uploadFiles(files, entry.path)
                      }
                    }}
                    style={{
                      position: 'absolute',
                      top: 0,
                      left: 0,
                      width: '100%',
                      height: vi.size,
                      transform: `translateY(${vi.start}px)`,
                    }}
                    className={cn(
                      'flex items-center px-3 text-[13px]',
                      selected ? 'bg-ink text-on-ink' : 'text-ink hover:bg-well',
                      dropTargetPath === entry.path && 'outline outline-2 outline-signal outline-offset-[-2px]',
                    )}
                  >
                    {entry.type === 'dir' ? (
                      <Folder size={14} className={cn('mr-2 shrink-0', selected ? 'text-on-ink' : 'text-ink')} />
                    ) : (
                      <File size={14} className={cn('mr-2 shrink-0', selected ? 'text-on-ink' : 'text-ink-2')} />
                    )}
                    {isRenaming ? (
                      <input
                        autoFocus
                        value={renameValue}
                        onChange={(e) => setRenameValue(e.target.value)}
                        onClick={(e) => e.stopPropagation()}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter') void commitRename()
                          if (e.key === 'Escape') setRenaming(null)
                        }}
                        onBlur={() => void commitRename()}
                        className="flex-1 rounded border border-signal bg-paper px-1 text-ink outline-none"
                      />
                    ) : (
                      <span className="flex-1 truncate">{entry.name}</span>
                    )}
                    <span className={cn('w-20 shrink-0 text-right font-ui tabular-nums', selected ? 'text-on-ink' : 'text-ink-2')}>
                      {entry.type === 'dir' ? '—' : formatBytes(entry.size)}
                    </span>
                    <span className={cn('w-28 shrink-0 text-right tabular-nums', selected ? 'text-on-ink' : 'text-ink-2')}>
                      {formatRelativeTime(entry.mtime)}
                    </span>
                    <span className={cn('font-mono-ferry w-24 shrink-0 text-right', selected ? 'text-on-ink' : 'text-ink-2')}>
                      {entry.mode_str}
                    </span>
                  </div>
                </ContextMenuTrigger>
                <ContextMenuContent>
                  <ContextMenuItem onSelect={() => openEntry(entry)}>Open</ContextMenuItem>
                  {entry.type === 'file' && (
                    <ContextMenuItem onSelect={() => openTab({ kind: 'editor', path: entry.path, title: entry.name })}>Open in editor</ContextMenuItem>
                  )}
                  {entry.type === 'file' && (
                    <ContextMenuItem onSelect={() => openTab({ kind: 'preview', path: entry.path, title: entry.name })}>Preview</ContextMenuItem>
                  )}
                  <ContextMenuItem onSelect={() => { window.location.href = fsApi.downloadUrl([entry.path]) }}>Download</ContextMenuItem>
                  <ContextMenuSeparator />
                  <ContextMenuItem onSelect={() => startRename(entry)}>Rename</ContextMenuItem>
                  <ContextMenuItem onSelect={() => setClipboard({ paths: [entry.path], mode: 'copy' })}>Copy</ContextMenuItem>
                  <ContextMenuItem onSelect={() => setClipboard({ paths: [entry.path], mode: 'cut' })}>Cut</ContextMenuItem>
                  <ContextMenuItem onSelect={() => void doPaste(path)} disabled={!clipboard}>Paste</ContextMenuItem>
                  <ContextMenuSeparator />
                  {entry.type === 'dir' && (
                    <ContextMenuItem onSelect={() => void bookmarksApi.add(entry.path, entry.name).then(() => toast.success('Bookmarked'))}>
                      Bookmark folder
                    </ContextMenuItem>
                  )}
                  <ContextMenuItem onSelect={() => setPropsTarget(entry)}>Permissions…</ContextMenuItem>
                  <ContextMenuItem onSelect={() => navigator.clipboard.writeText(entry.path)}>Copy path</ContextMenuItem>
                  <ContextMenuSeparator />
                  <ContextMenuItem danger onSelect={() => setDeleteTargets([entry])}>Delete</ContextMenuItem>
                </ContextMenuContent>
              </ContextMenu>
            )
          })}
        </div>
      </div>

      {/* Inline create row */}
      {creating && (
        <div className="flex h-8 items-center gap-2 border-t border-rule px-3">
          <span className="text-[12.5px] text-ink-2">New {creating === 'file' ? 'file' : 'folder'}:</span>
          <input
            autoFocus
            value={createValue}
            onChange={(e) => setCreateValue(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void commitCreate()
              if (e.key === 'Escape') setCreating(null)
            }}
            onBlur={() => void commitCreate()}
            className="h-6 flex-1 rounded border border-signal bg-paper px-2 text-[12.5px] text-ink outline-none"
          />
        </div>
      )}

      <div className="flex h-8 items-center gap-2 border-t border-rule px-2">
        <Button size="sm" onClick={() => setCreating('file')}>New file</Button>
        <Button size="sm" onClick={() => setCreating('dir')}>New folder</Button>
        <Button size="sm" onClick={() => fileInputRef.current?.click()}>Upload</Button>
        <Button size="sm" onClick={() => folderInputRef.current?.click()}><FolderInput size={12} className="mr-1" />Upload folder</Button>
        <Tooltip label="Sort"><span className="ml-auto flex items-center gap-1 text-ink-3"><ArrowDownAZ size={13} /></span></Tooltip>
      </div>
      <input ref={fileInputRef} type="file" multiple hidden onChange={(e) => { if (e.target.files) uploadFiles(e.target.files, path); e.target.value = '' }} />
      <input
        ref={folderInputRef}
        type="file"
        multiple
        hidden
        {...{ webkitdirectory: 'true' }}
        onChange={(e) => {
          if (e.target.files) {
            const list = Array.from(e.target.files).map((f) => ({ file: f, relPath: (f as File & { webkitRelativePath?: string }).webkitRelativePath || f.name }))
            uploadFiles(list, path)
          }
          e.target.value = ''
        }}
      />

      {deleteTargets && (
        <DeleteConfirmDialog
          targets={deleteTargets}
          onCancel={() => setDeleteTargets(null)}
          onConfirm={() => void doDelete(deleteTargets)}
        />
      )}
      {conflict && (
        <ConflictDialog
          names={conflict.names}
          onCancel={() => setConflict(null)}
          onResolve={(mode) => void resolveConflict(mode)}
        />
      )}
      {propsTarget && <PropertiesDialog entry={propsTarget} onClose={() => setPropsTarget(null)} onChanged={() => { setPropsTarget(null); void refresh() }} />}
    </div>
  )
}
