// File-type icon mapping. Folders get a filled glyph in --ink; files get line
// icons in --ink-2, shaped by type (no colour coding, per DESIGN.md).
import {
  Folder, FileCode2, FileText, FileImage, FileArchive, FileCog, FileLock2,
  SquareTerminal, FileBadge2, File as FileIcon2, CornerDownRight,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import type { Entry } from '@/lib/api'

export type IconKind =
  | 'folder' | 'code' | 'text' | 'image' | 'archive' | 'pdf' | 'config' | 'secret' | 'executable' | 'unknown'

const CODE_EXT = new Set([
  'js', 'jsx', 'ts', 'tsx', 'mjs', 'cjs', 'py', 'go', 'rs', 'c', 'h', 'cc', 'cpp', 'hpp',
  'java', 'kt', 'rb', 'php', 'sql', 'lua', 'swift', 'vue', 'svelte', 'html', 'htm', 'css',
  'scss', 'sass', 'less', 'graphql', 'proto',
])
const TEXT_EXT = new Set(['txt', 'md', 'markdown', 'rst', 'log', 'csv', 'tsv'])
const IMAGE_EXT = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp', 'ico', 'svg'])
const ARCHIVE_EXT = new Set(['zip', 'tar', 'gz', 'tgz', 'bz2', 'tbz2', 'xz', 'txz', '7z', 'rar'])
const CONFIG_EXT = new Set(['json', 'yaml', 'yml', 'toml', 'ini', 'conf', 'cfg', 'editorconfig', 'xml'])
const EXECUTABLE_EXT = new Set(['sh', 'bash', 'zsh', 'bin', 'exe', 'appimage', 'ps1'])

/** Rasterizable preview formats the grid view can thumbnail inline. */
export const PREVIEWABLE_IMAGE_EXT = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp', 'ico'])
export const MAX_THUMBNAIL_BYTES = 5 * 1024 * 1024

const ARCHIVE_SUFFIXES = ['.tar.gz', '.tar.bz2', '.tar.xz', '.tgz', '.tbz2', '.txz', '.tar', '.zip']

export function isArchiveName(name: string): boolean {
  const lower = name.toLowerCase()
  return ARCHIVE_SUFFIXES.some((suf) => lower.endsWith(suf))
}

export function isPreviewableImage(name: string, size: number): boolean {
  if (size > MAX_THUMBNAIL_BYTES) return false
  const ext = extOf(name)
  return PREVIEWABLE_IMAGE_EXT.has(ext)
}

function extOf(name: string): string {
  const dot = name.lastIndexOf('.')
  if (dot <= 0) return ''
  return name.slice(dot + 1).toLowerCase()
}

function baseName(name: string): string {
  return name.toLowerCase()
}

/** Pure classifier: entry metadata -> icon kind. Unit-tested. */
export function iconKindFor(entry: Pick<Entry, 'type' | 'name' | 'mode_str'>): IconKind {
  if (entry.type === 'dir') return 'folder'
  const name = baseName(entry.name)
  const ext = extOf(entry.name)

  if (name === '.env' || name.startsWith('.env.') || ext === 'pem' || ext === 'key' || name === 'id_rsa' || ext === 'lock') {
    return 'secret'
  }
  if (ARCHIVE_EXT.has(ext) || isArchiveName(entry.name)) return 'archive'
  if (ext === 'pdf') return 'pdf'
  if (CONFIG_EXT.has(ext) || name.startsWith('.')) return 'config'
  if (CODE_EXT.has(ext)) return 'code'
  if (TEXT_EXT.has(ext)) return 'text'
  if (IMAGE_EXT.has(ext)) return 'image'
  if (EXECUTABLE_EXT.has(ext) || (entry.mode_str && /x/.test(entry.mode_str.slice(-3)) && !ext)) return 'executable'
  return 'unknown'
}

const KIND_ICON: Record<IconKind, typeof FileIcon2> = {
  folder: Folder,
  code: FileCode2,
  text: FileText,
  image: FileImage,
  archive: FileArchive,
  pdf: FileBadge2,
  config: FileCog,
  secret: FileLock2,
  executable: SquareTerminal,
  unknown: FileIcon2,
}

export function FileIcon({
  entry,
  size = 14,
  className,
  selected = false,
}: {
  entry: Pick<Entry, 'type' | 'name' | 'mode_str' | 'link_type'>
  size?: number
  className?: string
  selected?: boolean
}) {
  const kind = iconKindFor(entry)
  const Icon = KIND_ICON[kind]
  const isSymlink = entry.type === 'symlink'
  const colorClass = selected ? 'text-on-ink' : kind === 'folder' ? 'text-ink' : 'text-ink-2'
  return (
    <span className={cn('relative inline-flex shrink-0', className)} style={{ width: size, height: size }}>
      <Icon
        size={size}
        className={colorClass}
        fill={kind === 'folder' ? 'currentColor' : 'none'}
        fillOpacity={kind === 'folder' ? 1 : 0}
        strokeOpacity={kind === 'folder' ? 0 : 1}
      />
      {isSymlink && (
        <CornerDownRight
          size={Math.max(8, Math.round(size * 0.55))}
          className={cn('absolute -bottom-0.5 -right-0.5', selected ? 'text-on-ink' : 'text-ink-3')}
          strokeWidth={2.5}
        />
      )}
    </span>
  )
}
