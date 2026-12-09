import { Entry } from '@/lib/api'
import { isArchiveName } from '@/lib/file-icons'
import {
  ContextMenuContent, ContextMenuItem, ContextMenuSeparator,
} from '@/components/ui/context-menu'

export interface EntryActions {
  open: (e: Entry) => void
  openEditor: (e: Entry) => void
  openPreview: (e: Entry) => void
  download: (e: Entry) => void
  rename: (e: Entry) => void
  copy: (e: Entry) => void
  cut: (e: Entry) => void
  paste: () => void
  canPaste: boolean
  duplicate: (e: Entry) => void
  bookmark: (e: Entry) => void
  properties: (e: Entry) => void
  compress: (e: Entry) => void
  extractHere: (e: Entry) => void
  extractTo: (e: Entry) => void
  copyPath: (e: Entry) => void
  openTerminalHere: (e: Entry) => void
  del: (e: Entry) => void
  canTerminal: boolean
}

/** Shared context-menu body for a file/dir row or tile. */
export function EntryContextMenuItems({ entry, actions }: { entry: Entry; actions: EntryActions }) {
  const archive = entry.type === 'file' && isArchiveName(entry.name)
  return (
    <ContextMenuContent>
      <ContextMenuItem onSelect={() => actions.open(entry)}>Open</ContextMenuItem>
      {entry.type === 'file' && <ContextMenuItem onSelect={() => actions.openEditor(entry)}>Open in editor</ContextMenuItem>}
      {entry.type === 'file' && <ContextMenuItem onSelect={() => actions.openPreview(entry)}>Preview</ContextMenuItem>}
      <ContextMenuItem onSelect={() => actions.download(entry)}>Download</ContextMenuItem>
      <ContextMenuSeparator />
      <ContextMenuItem onSelect={() => actions.rename(entry)}>Rename</ContextMenuItem>
      <ContextMenuItem onSelect={() => actions.copy(entry)}>Copy</ContextMenuItem>
      <ContextMenuItem onSelect={() => actions.cut(entry)}>Cut</ContextMenuItem>
      <ContextMenuItem onSelect={() => actions.paste()} disabled={!actions.canPaste}>Paste</ContextMenuItem>
      <ContextMenuItem onSelect={() => actions.duplicate(entry)}>Duplicate</ContextMenuItem>
      <ContextMenuSeparator />
      <ContextMenuItem onSelect={() => actions.compress(entry)}>Compress…</ContextMenuItem>
      {archive && <ContextMenuItem onSelect={() => actions.extractHere(entry)}>Extract here</ContextMenuItem>}
      {archive && <ContextMenuItem onSelect={() => actions.extractTo(entry)}>Extract to…</ContextMenuItem>}
      <ContextMenuSeparator />
      {entry.type === 'dir' && <ContextMenuItem onSelect={() => actions.bookmark(entry)}>Bookmark folder</ContextMenuItem>}
      <ContextMenuItem onSelect={() => actions.properties(entry)}>Permissions…</ContextMenuItem>
      <ContextMenuItem onSelect={() => actions.copyPath(entry)}>Copy path</ContextMenuItem>
      {actions.canTerminal && entry.type === 'dir' && (
        <ContextMenuItem onSelect={() => actions.openTerminalHere(entry)}>Open terminal here</ContextMenuItem>
      )}
      <ContextMenuSeparator />
      <ContextMenuItem danger onSelect={() => actions.del(entry)}>Delete</ContextMenuItem>
    </ContextMenuContent>
  )
}
