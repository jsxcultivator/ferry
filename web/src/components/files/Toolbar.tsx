import { useRef } from 'react'
import {
  ChevronLeft, ChevronRight, ChevronUp, RefreshCw, Grid2x2, List as ListIcon,
  Eye, EyeOff, FilePlus2, FolderPlus, Upload, ChevronDown, FolderInput,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { PathBar } from '@/components/shell/PathBar'
import { Tooltip } from '@/components/ui/tooltip'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import type { ViewMode } from '@/store/ui'

const iconBtn = 'flex h-6 w-6 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink disabled:opacity-40 disabled:pointer-events-none'

export function Toolbar({
  path,
  onNavigate,
  onBack,
  onForward,
  onUp,
  onRefresh,
  canBack,
  canForward,
  filter,
  onFilterChange,
  showHidden,
  onToggleHidden,
  view,
  onViewChange,
  onNewFile,
  onNewFolder,
  onUploadFiles,
  onUploadFolder,
}: {
  path: string
  onNavigate: (p: string) => void
  onBack: () => void
  onForward: () => void
  onUp: () => void
  onRefresh: () => void
  canBack: boolean
  canForward: boolean
  filter: string
  onFilterChange: (v: string) => void
  showHidden: boolean
  onToggleHidden: () => void
  view: ViewMode
  onViewChange: (v: ViewMode) => void
  onNewFile: () => void
  onNewFolder: () => void
  onUploadFiles: (files: FileList) => void
  onUploadFolder: (files: FileList) => void
}) {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const folderInputRef = useRef<HTMLInputElement>(null)

  return (
    <div className="flex h-10 shrink-0 items-center gap-1 border-b border-rule px-2">
      <Tooltip label="Back"><button onClick={onBack} disabled={!canBack} className={iconBtn} aria-label="Back"><ChevronLeft size={14} /></button></Tooltip>
      <Tooltip label="Forward"><button onClick={onForward} disabled={!canForward} className={iconBtn} aria-label="Forward"><ChevronRight size={14} /></button></Tooltip>
      <Tooltip label="Up"><button onClick={onUp} className={iconBtn} aria-label="Up one folder"><ChevronUp size={14} /></button></Tooltip>
      <Tooltip label="Refresh"><button onClick={onRefresh} className={iconBtn} aria-label="Refresh"><RefreshCw size={13} /></button></Tooltip>

      <PathBar path={path} onNavigate={onNavigate} />

      <Tooltip label="New file">
        <button onClick={onNewFile} className={iconBtn} aria-label="New file"><FilePlus2 size={14} /></button>
      </Tooltip>
      <Tooltip label="New folder">
        <button onClick={onNewFolder} className={iconBtn} aria-label="New folder"><FolderPlus size={14} /></button>
      </Tooltip>

      <DropdownMenu>
        <div className="flex items-center overflow-hidden rounded">
          <Tooltip label="Upload files">
            <button onClick={() => fileInputRef.current?.click()} className={cn(iconBtn, 'w-6 rounded-r-none')} aria-label="Upload files">
              <Upload size={14} />
            </button>
          </Tooltip>
          <DropdownMenuTrigger asChild>
            <button className={cn(iconBtn, 'w-4 rounded-l-none')} aria-label="Upload options">
              <ChevronDown size={11} />
            </button>
          </DropdownMenuTrigger>
        </div>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={() => fileInputRef.current?.click()}>
            <Upload size={13} /> Upload files
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => folderInputRef.current?.click()}>
            <FolderInput size={13} /> Upload folder
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <div className="mx-1 h-4 w-px bg-rule" />

      <Tooltip label="List view">
        <button onClick={() => onViewChange('list')} className={cn(iconBtn, view === 'list' && 'text-ink')} aria-label="List view" aria-pressed={view === 'list'}><ListIcon size={14} /></button>
      </Tooltip>
      <Tooltip label="Grid view">
        <button onClick={() => onViewChange('grid')} className={cn(iconBtn, view === 'grid' && 'text-ink')} aria-label="Grid view" aria-pressed={view === 'grid'}><Grid2x2 size={14} /></button>
      </Tooltip>
      <Tooltip label={showHidden ? 'Hide hidden files' : 'Show hidden files'}>
        <button onClick={onToggleHidden} className={cn(iconBtn, showHidden && 'text-ink')} aria-label="Show hidden files" aria-pressed={showHidden}>
          {showHidden ? <Eye size={14} /> : <EyeOff size={14} />}
        </button>
      </Tooltip>

      <input
        id="ferry-filter-input"
        placeholder="Filter"
        value={filter}
        onChange={(e) => onFilterChange(e.target.value)}
        className="h-6 w-28 rounded border border-rule bg-paper px-2 text-[12px] text-ink outline-none focus-visible:border-signal"
      />

      <input
        ref={fileInputRef}
        type="file"
        multiple
        hidden
        onChange={(e) => { if (e.target.files?.length) onUploadFiles(e.target.files); e.target.value = '' }}
      />
      <input
        ref={folderInputRef}
        type="file"
        multiple
        hidden
        {...{ webkitdirectory: 'true' }}
        onChange={(e) => { if (e.target.files?.length) onUploadFolder(e.target.files); e.target.value = '' }}
      />
    </div>
  )
}
