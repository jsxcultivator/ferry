import { useEffect, useMemo, useRef, useState } from 'react'
import { Download, Scissors, Copy as CopyIcon, Trash2, MoreHorizontal, X } from 'lucide-react'
import { fsApi, ApiError, type Entry } from '@/lib/api'
import { joinPath } from '@/lib/path'
import { useFsStore } from '@/store/fs'
import { usePrefsStore } from '@/store/prefs'
import { useTabsStore } from '@/store/tabs'
import { useUploadStore, collectDroppedFiles } from '@/store/upload'
import { useUiStore } from '@/store/ui'
import { useTerminalStore } from '@/store/terminal'
import { useAuthStore } from '@/store/auth'
import { bookmarksApi, recentApi } from '@/lib/api'
import { toast } from 'sonner'
import { Toolbar } from './Toolbar'
import { FileList } from './FileList'
import { FileGrid } from './FileGrid'
import { DeleteConfirmDialog } from './DeleteConfirmDialog'
import { ConflictDialog } from './ConflictDialog'
import { PropertiesDialog } from './PropertiesDialog'
import { CompressDialog } from './CompressDialog'
import { ExtractDialog } from './ExtractDialog'
import type { EntryActions } from './EntryContextMenu'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

function useIsMobile(breakpoint = 768) {
  const [mobile, setMobile] = useState(() => typeof window !== 'undefined' && window.innerWidth < breakpoint)
  useEffect(() => {
    const mq = window.matchMedia(`(max-width: ${breakpoint - 1}px)`)
    const onChange = () => setMobile(mq.matches)
    onChange()
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [breakpoint])
  return mobile
}

export function FileBrowser() {
  const path = useFsStore((s) => s.path)
  const entries = useFsStore((s) => s.entries)
  const loading = useFsStore((s) => s.loading)
  const error = useFsStore((s) => s.error)
  const selection = useFsStore((s) => s.selection)
  const setSelection = useFsStore((s) => s.setSelection)
  const cursor = useFsStore((s) => s.cursor)
  const filter = useFsStore((s) => s.filter)
  const setFilter = useFsStore((s) => s.setFilter)
  const navigate = useFsStore((s) => s.navigate)
  const refresh = useFsStore((s) => s.refresh)
  const back = useFsStore((s) => s.back)
  const forward = useFsStore((s) => s.forward)
  const up = useFsStore((s) => s.up)
  const history = useFsStore((s) => s.history)
  const future = useFsStore((s) => s.future)
  const clipboard = useFsStore((s) => s.clipboard)
  const setClipboard = useFsStore((s) => s.setClipboard)

  const view = usePrefsStore((s) => s.view)
  const showHidden = usePrefsStore((s) => s.showHidden)
  const update = usePrefsStore((s) => s.update)
  const openTab = useTabsStore((s) => s.open)
  const enqueueUpload = useUploadStore((s) => s.enqueue)
  const isMobile = useIsMobile()
  const newTerminal = useTerminalStore((s) => s.newTerminal)
  const setTerminalOpen = useUiStore((s) => s.setTerminalOpen)
  const canTerminal = useAuthStore((s) => s.capabilities.terminal && s.user?.can_terminal) ?? false

  const [renaming, setRenaming] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [creating, setCreating] = useState<'file' | 'dir' | null>(null)
  const [createValue, setCreateValue] = useState('')
  const [deleteTargets, setDeleteTargets] = useState<Entry[] | null>(null)
  const [conflict, setConflict] = useState<{ names: string[]; sources: string[]; dest: string; op: 'copy' | 'move' } | null>(null)
  const [propsTarget, setPropsTarget] = useState<Entry | null>(null)
  const [compressTargets, setCompressTargets] = useState<Entry[] | null>(null)
  const [extractTarget, setExtractTarget] = useState<Entry | null>(null)
  const [dragOver, setDragOver] = useState(false)
  const [selectionMode, setSelectionMode] = useState(false)
  const [showSkeleton, setShowSkeleton] = useState(false)

  const skeletonTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const folderInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    void navigate('/')
  }, [navigate])

  // Mobile FAB dispatches actions through the ui store; mirror them onto
  // the same local handlers the desktop toolbar uses.
  const fileAction = useUiStore((s) => s.fileAction)
  const clearFileAction = useUiStore((s) => s.clearFileAction)
  useEffect(() => {
    if (!fileAction) return
    if (fileAction.type === 'newFile') setCreating('file')
    else if (fileAction.type === 'newFolder') setCreating('dir')
    else if (fileAction.type === 'upload') fileInputRef.current?.click()
    else if (fileAction.type === 'uploadFolder') folderInputRef.current?.click()
    clearFileAction()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fileAction])

  // Skeleton only after 150ms of loading, so fast loads never flash it.
  useEffect(() => {
    if (loading) {
      skeletonTimer.current = setTimeout(() => setShowSkeleton(true), 150)
    } else {
      if (skeletonTimer.current) clearTimeout(skeletonTimer.current)
      setShowSkeleton(false)
    }
    return () => { if (skeletonTimer.current) clearTimeout(skeletonTimer.current) }
  }, [loading])

  useEffect(() => {
    if (selection.size === 0) setSelectionMode(false)
  }, [selection.size])

  const visible = useMemo(() => {
    let list = entries
    if (!showHidden) list = list.filter((e) => !e.hidden)
    if (filter) list = list.filter((e) => e.name.toLowerCase().includes(filter.toLowerCase()))
    return list
  }, [entries, showHidden, filter])

  function openEntry(e: Entry) {
    if (e.type === 'dir') {
      void navigate(e.path)
      void recentApi.record(e.path, 'dir').catch(() => {})
    } else {
      openTab({ kind: 'editor', path: e.path, title: e.name })
      void recentApi.record(e.path, 'file').catch(() => {})
    }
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
    if (!renaming) { return }
    const original = entries.find((e) => e.path === renaming)
    if (!original || renameValue === original.name) { setRenaming(null); return }
    try {
      await fsApi.rename(renaming, renameValue)
      setRenaming(null)
      void refresh()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not rename.')
    }
  }

  async function commitCreate() {
    if (!creating || !createValue) { setCreating(null); return }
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
    const list = Array.isArray(files) ? files : Array.from(files).map((f) => ({ file: f, relPath: f.name }))
    enqueueUpload(list.map((f) => ({ file: f.file, dir, relPath: f.relPath })))
  }

  function targetsFor(entry: Entry): Entry[] {
    return selection.has(entry.path) && selection.size > 1 ? visible.filter((v) => selection.has(v.path)) : [entry]
  }

  async function extractHere(entry: Entry) {
    try {
      const res = await fsApi.extract(entry.path, null, 'fail')
      toast.success(`Extracted ${res.files} file${res.files === 1 ? '' : 's'}`)
      void refresh()
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : e instanceof Error ? e.message : 'Could not extract this archive.')
    }
  }

  async function duplicate(entry: Entry) {
    try {
      await fsApi.copy([entry.path], path, 'rename')
      toast.success(`Duplicated "${entry.name}"`)
      void refresh()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not duplicate.')
    }
  }

  const actions: EntryActions = {
    open: openEntry,
    openEditor: (e) => openTab({ kind: 'editor', path: e.path, title: e.name }),
    openPreview: (e) => openTab({ kind: 'preview', path: e.path, title: e.name }),
    download: (e) => { window.location.href = fsApi.downloadUrl(targetsFor(e).map((t) => t.path)) },
    rename: startRename,
    copy: (e) => setClipboard({ paths: targetsFor(e).map((t) => t.path), mode: 'copy' }),
    cut: (e) => setClipboard({ paths: targetsFor(e).map((t) => t.path), mode: 'cut' }),
    paste: () => void doPaste(path),
    canPaste: !!clipboard,
    duplicate: (e) => void duplicate(e),
    bookmark: (e) => void bookmarksApi.add(e.path, e.name).then(() => toast.success('Bookmarked')),
    properties: (e) => setPropsTarget(e),
    compress: (e) => setCompressTargets(targetsFor(e)),
    extractHere: (e) => void extractHere(e),
    extractTo: (e) => setExtractTarget(e),
    copyPath: (e) => void navigator.clipboard.writeText(e.path),
    openTerminalHere: (e) => { setTerminalOpen(true); void newTerminal({ cwd: e.path }) },
    del: (e) => setDeleteTargets(targetsFor(e)),
    canTerminal,
  }

  function onKeyDown(e: React.KeyboardEvent) {
    if (renaming || creating) return
    if ((e.ctrlKey || e.metaKey) && e.key === 'a') {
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

  const selected = visible.filter((v) => selection.has(v.path))

  return (
    <div
      className="flex h-full min-h-0 flex-1 flex-col"
      onKeyDownCapture={onKeyDown}
      onDragOver={(e) => e.preventDefault()}
      onDragEnter={() => setDragOver(true)}
      onDrop={async (e) => {
        e.preventDefault()
        setDragOver(false)
        if (e.dataTransfer.items?.length) {
          const files = await collectDroppedFiles(e.dataTransfer.items)
          if (files.length) uploadFiles(files, path)
        }
      }}
    >
      {!isMobile && (
        <Toolbar
          path={path}
          onNavigate={(p) => void navigate(p)}
          onBack={back}
          onForward={forward}
          onUp={up}
          onRefresh={() => void refresh()}
          canBack={history.length > 0}
          canForward={future.length > 0}
          filter={filter}
          onFilterChange={setFilter}
          showHidden={showHidden}
          onToggleHidden={() => update({ showHidden: !showHidden })}
          view={view}
          onViewChange={(v) => update({ view: v })}
          onNewFile={() => setCreating('file')}
          onNewFolder={() => setCreating('dir')}
          onUploadFiles={(files) => uploadFiles(files, path)}
          onUploadFolder={(files) => {
            const list = Array.from(files).map((f) => ({ file: f, relPath: (f as File & { webkitRelativePath?: string }).webkitRelativePath || f.name }))
            uploadFiles(list, path)
          }}
        />
      )}
      {isMobile && (
        <div className="flex h-9 shrink-0 items-center border-b border-rule px-2">
          <button onClick={up} className="mr-1 text-ink-2" aria-label="Up one folder">‹</button>
          <span className="flex-1 truncate font-mono-ferry text-[13px]" style={{ fontWeight: 560 }}>{path}</span>
        </div>
      )}

      <div
        className={dragOver ? 'relative flex-1 outline-dashed outline-2 outline-signal outline-offset-[-2px] min-h-0' : 'relative flex-1 min-h-0'}
        onDragLeave={() => setDragOver(false)}
      >
        {view === 'list' ? (
          <FileList
            entries={visible}
            loading={showSkeleton && loading}
            error={error}
            actions={actions}
            isMobile={isMobile}
            selectionMode={selectionMode}
            onEnterSelectionMode={(entry) => { setSelectionMode(true); setSelection(new Set([entry.path])) }}
            renaming={renaming}
            renameValue={renameValue}
            onRenameChange={setRenameValue}
            onRenameCommit={() => void commitRename()}
            onRenameCancel={() => setRenaming(null)}
            onDropFilesToFolder={async (folder, items) => {
              const files = await collectDroppedFiles(items)
              if (files.length) uploadFiles(files, folder.path)
            }}
          />
        ) : (
          <FileGrid
            entries={visible}
            loading={showSkeleton && loading}
            error={error}
            actions={actions}
            isMobile={isMobile}
            selectionMode={selectionMode}
            onEnterSelectionMode={(entry) => { setSelectionMode(true); setSelection(new Set([entry.path])) }}
            onDropFilesToFolder={async (folder, items) => {
              const files = await collectDroppedFiles(items)
              if (files.length) uploadFiles(files, folder.path)
            }}
          />
        )}
      </div>

      {/* Inline create row */}
      {creating && (
        <div className="flex h-8 shrink-0 items-center gap-2 border-t border-rule px-3">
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

      {isMobile && selectionMode && selected.length > 0 && (
        <div className="flex h-12 shrink-0 items-center justify-between border-t border-rule bg-shelf px-2">
          <span className="text-[12px] text-ink-2">{selected.length} selected</span>
          <div className="flex items-center gap-3">
            <button aria-label="Delete" onClick={() => setDeleteTargets(selected)} className="flex h-9 w-9 items-center justify-center text-danger">
              <Trash2 size={17} />
            </button>
            <button
              aria-label="Cut"
              onClick={() => { setClipboard({ paths: selected.map((s) => s.path), mode: 'cut' }); toast.success('Cut. Navigate to a folder and paste.') }}
              className="flex h-9 w-9 items-center justify-center text-ink"
            >
              <Scissors size={16} />
            </button>
            <button
              aria-label="Copy"
              onClick={() => { setClipboard({ paths: selected.map((s) => s.path), mode: 'copy' }); toast.success('Copied. Navigate to a folder and paste.') }}
              className="flex h-9 w-9 items-center justify-center text-ink"
            >
              <CopyIcon size={16} />
            </button>
            <button aria-label="Download" onClick={() => { window.location.href = fsApi.downloadUrl(selected.map((s) => s.path)) }} className="flex h-9 w-9 items-center justify-center text-ink">
              <Download size={16} />
            </button>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <button aria-label="More" className="flex h-9 w-9 items-center justify-center text-ink"><MoreHorizontal size={16} /></button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {clipboard && <DropdownMenuItem onSelect={() => void doPaste(path)}>Paste here</DropdownMenuItem>}
                {selected.length === 1 && <DropdownMenuItem onSelect={() => setCompressTargets(selected)}>Compress…</DropdownMenuItem>}
                {selected.length === 1 && <DropdownMenuItem onSelect={() => setPropsTarget(selected[0])}>Permissions…</DropdownMenuItem>}
              </DropdownMenuContent>
            </DropdownMenu>
            <button aria-label="Cancel selection" onClick={() => { setSelectionMode(false); setSelection(new Set()) }} className="flex h-9 w-9 items-center justify-center text-ink-2">
              <X size={16} />
            </button>
          </div>
        </div>
      )}

      <input
        ref={fileInputRef}
        type="file"
        multiple
        hidden
        onChange={(e) => { if (e.target.files?.length) uploadFiles(e.target.files, path); e.target.value = '' }}
      />
      <input
        ref={folderInputRef}
        type="file"
        multiple
        hidden
        {...{ webkitdirectory: 'true' }}
        onChange={(e) => {
          if (e.target.files?.length) {
            const list = Array.from(e.target.files).map((f) => ({ file: f, relPath: (f as File & { webkitRelativePath?: string }).webkitRelativePath || f.name }))
            uploadFiles(list, path)
          }
          e.target.value = ''
        }}
      />

      {deleteTargets && (
        <DeleteConfirmDialog targets={deleteTargets} onCancel={() => setDeleteTargets(null)} onConfirm={() => void doDelete(deleteTargets)} />
      )}
      {conflict && (
        <ConflictDialog names={conflict.names} onCancel={() => setConflict(null)} onResolve={(mode) => void resolveConflict(mode)} />
      )}
      {propsTarget && <PropertiesDialog entry={propsTarget} onClose={() => setPropsTarget(null)} onChanged={() => { setPropsTarget(null); void refresh() }} />}
      {compressTargets && (
        <CompressDialog
          targets={compressTargets}
          dir={path}
          onCancel={() => setCompressTargets(null)}
          onDone={() => { setCompressTargets(null); void refresh() }}
        />
      )}
      {extractTarget && (
        <ExtractDialog entry={extractTarget} onCancel={() => setExtractTarget(null)} onDone={() => { setExtractTarget(null); void refresh() }} />
      )}
    </div>
  )
}
