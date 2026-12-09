import { useEffect, useMemo, useRef, useState } from 'react'
import { File, Folder, Search as SearchIcon, X } from 'lucide-react'
import { fsApi, ApiError, recentApi, type Entry } from '@/lib/api'
import { parentPath, normalizePath } from '@/lib/path'
import { requestReveal } from '@/lib/reveal'
import { cn } from '@/lib/utils'
import { useFsStore } from '@/store/fs'
import { useTabsStore } from '@/store/tabs'

type SearchResult = Entry & { match?: { line: number; text: string } }

interface FlatRow {
  kind: 'header' | 'entry'
  folder?: string
  entry?: SearchResult
}

const DEBOUNCE_MS = 250

export default function SearchPanel() {
  const currentPath = useFsStore((s) => s.path)
  const navigate = useFsStore((s) => s.navigate)
  const setSelection = useFsStore((s) => s.setSelection)
  const setCursor = useFsStore((s) => s.setCursor)
  const openTab = useTabsStore((s) => s.open)

  const [query, setQuery] = useState('')
  const [scopeRoot, setScopeRoot] = useState(false)
  const [includeHidden, setIncludeHidden] = useState(false)
  const [searchContent, setSearchContent] = useState(false)
  const [results, setResults] = useState<SearchResult[]>([])
  const [truncated, setTruncated] = useState(false)
  const [scanned, setScanned] = useState(0)
  const [elapsedMs, setElapsedMs] = useState(0)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [selectedIndex, setSelectedIndex] = useState(0)

  const inputRef = useRef<HTMLInputElement>(null)
  const abortRef = useRef<AbortController | null>(null)
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const listRef = useRef<HTMLDivElement>(null)

  const scopePath = scopeRoot ? '/' : currentPath

  useEffect(() => {
    inputRef.current?.focus()
  }, [])

  // Refocus the search input with '/' when the user isn't typing elsewhere.
  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      const target = e.target as HTMLElement | null
      const typing = target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)
      if (e.key === '/' && !typing) {
        e.preventDefault()
        inputRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  useEffect(() => {
    if (debounceRef.current) clearTimeout(debounceRef.current)
    abortRef.current?.abort()
    if (!query.trim()) {
      setResults([])
      setError(null)
      setLoading(false)
      setTruncated(false)
      return
    }
    setLoading(true)
    debounceRef.current = setTimeout(() => {
      const controller = new AbortController()
      abortRef.current = controller
      void fsApi
        .search(
          { path: scopePath, q: query.trim(), hidden: includeHidden, limit: 200, content: searchContent },
          controller.signal,
        )
        .then((res) => {
          if (controller.signal.aborted) return
          setResults(res.results)
          setTruncated(res.truncated)
          setScanned(res.scanned)
          setElapsedMs(res.elapsed_ms)
          setError(null)
          setLoading(false)
          setSelectedIndex(0)
        })
        .catch((e) => {
          if (controller.signal.aborted) return
          setLoading(false)
          if (e instanceof ApiError && e.code === 'network') return
          setError(e instanceof Error ? e.message : 'Search failed.')
        })
    }, DEBOUNCE_MS)
    return () => {
      if (debounceRef.current) clearTimeout(debounceRef.current)
    }
  }, [query, scopePath, includeHidden, searchContent])

  useEffect(() => () => abortRef.current?.abort(), [])

  const grouped = useMemo(() => {
    const byFolder = new Map<string, SearchResult[]>()
    for (const r of results) {
      const folder = parentPath(r.path)
      if (!byFolder.has(folder)) byFolder.set(folder, [])
      byFolder.get(folder)!.push(r)
    }
    const folders = Array.from(byFolder.keys()).sort()
    for (const f of folders) byFolder.get(f)!.sort((a, b) => a.name.localeCompare(b.name))
    return folders.map((folder) => ({ folder, entries: byFolder.get(folder)! }))
  }, [results])

  const flatRows: FlatRow[] = useMemo(() => {
    const rows: FlatRow[] = []
    for (const g of grouped) {
      rows.push({ kind: 'header', folder: g.folder })
      for (const e of g.entries) rows.push({ kind: 'entry', entry: e })
    }
    return rows
  }, [grouped])

  const entryRows = flatRows.filter((r) => r.kind === 'entry')

  function openResult(entry: SearchResult, revealInFolder = false) {
    if (entry.type === 'dir') {
      void navigate(entry.path)
      return
    }
    if (revealInFolder) {
      void navigate(parentPath(entry.path)).then(() => {
        setSelection(new Set([entry.path]))
        setCursor(entry.path)
      })
      return
    }
    if (entry.match) requestReveal(entry.path, entry.match.line)
    openTab({ kind: 'editor', path: entry.path, title: entry.name })
    void recentApi.record(entry.path, 'file').catch(() => {})
  }

  function onKeyDown(e: React.KeyboardEvent) {
    if (entryRows.length === 0) return
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setSelectedIndex((i) => Math.min(i + 1, entryRows.length - 1))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setSelectedIndex((i) => Math.max(i - 1, 0))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      const row = entryRows[selectedIndex]
      if (row?.entry) openResult(row.entry, e.ctrlKey || e.metaKey)
    }
  }

  useEffect(() => {
    const el = listRef.current?.querySelector(`[data-row-index="${selectedIndex}"]`)
    el?.scrollIntoView({ block: 'nearest' })
  }, [selectedIndex])

  let entryCursor = -1

  return (
    <div className="flex h-full flex-col" onKeyDown={onKeyDown}>
      <div className="flex items-center gap-2 border-b border-rule px-2 py-2">
        <SearchIcon size={14} className="shrink-0 text-ink-3" />
        <input
          ref={inputRef}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Search files"
          aria-label="Search files"
          className="min-w-0 flex-1 bg-transparent text-[13px] text-ink outline-none placeholder:text-ink-3"
          spellCheck={false}
        />
        {query && (
          <button aria-label="Clear search" onClick={() => setQuery('')} className="text-ink-3 hover:text-ink">
            <X size={13} />
          </button>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-rule px-2 py-1.5 text-[11.5px] text-ink-2">
        <button
          onClick={() => setScopeRoot((v) => !v)}
          className={cn(
            'rounded px-1.5 py-0.5 font-mono-ferry',
            scopeRoot ? 'bg-ink text-on-ink' : 'bg-well text-ink-2 hover:text-ink',
          )}
          title={scopeRoot ? 'Searching from root. Click to search current folder.' : 'Search from root'}
        >
          {scopeRoot ? '/' : normalizePath(currentPath)}
        </button>
        <label className="flex items-center gap-1">
          <input type="checkbox" checked={includeHidden} onChange={(e) => setIncludeHidden(e.target.checked)} />
          Hidden files
        </label>
        <label className="flex items-center gap-1">
          <input type="checkbox" checked={searchContent} onChange={(e) => setSearchContent(e.target.checked)} />
          File contents
        </label>
      </div>

      <div ref={listRef} className="min-h-0 flex-1 overflow-y-auto">
        {!query.trim() && (
          <p className="px-3 py-6 text-center text-[12.5px] text-ink-3">
            Type to search {scopeRoot ? 'everywhere' : 'this folder'}. Press / to focus, Ctrl+Enter on a result to reveal it in its folder.
          </p>
        )}
        {query.trim() && error && <p className="px-3 py-6 text-center text-[12.5px] text-danger">{error}</p>}
        {query.trim() && !error && !loading && results.length === 0 && (
          <p className="px-3 py-6 text-center text-[12.5px] text-ink-3">No results for &ldquo;{query}&rdquo;.</p>
        )}
        {grouped.map((g) => (
          <div key={g.folder}>
            <div className="sticky top-0 bg-shelf px-2 py-1 text-[11.5px] font-mono-ferry text-ink-3">{g.folder}</div>
            {g.entries.map((entry) => {
              entryCursor += 1
              const idx = entryCursor
              const selected = idx === selectedIndex
              return (
                <ResultRow
                  key={entry.path + (entry.match?.line ?? '')}
                  entry={entry}
                  selected={selected}
                  rowIndex={idx}
                  query={query}
                  onClick={(e) => openResult(entry, e.ctrlKey || e.metaKey)}
                />
              )
            })}
          </div>
        ))}
      </div>

      {query.trim() && !error && (scanned > 0 || !loading) && (
        <div className="flex items-center justify-between border-t border-rule px-2 py-1 text-[11px] text-ink-3">
          <span>{loading ? 'Searching…' : `Scanned ${scanned} entries in ${elapsedMs} ms`}</span>
          {truncated && <span className="text-warn">Showing first 200 results. Narrow your search.</span>}
        </div>
      )}
    </div>
  )
}

function highlight(text: string, query: string): React.ReactNode[] {
  if (!query) return [text]
  const lower = text.toLowerCase()
  const q = query.toLowerCase()
  const parts: React.ReactNode[] = []
  let i = 0
  let key = 0
  while (i < text.length) {
    const idx = lower.indexOf(q, i)
    if (idx === -1) {
      parts.push(text.slice(i))
      break
    }
    if (idx > i) parts.push(text.slice(i, idx))
    parts.push(
      <mark key={key++} className="rounded-sm bg-ink text-on-ink">
        {text.slice(idx, idx + q.length)}
      </mark>,
    )
    i = idx + q.length
  }
  return parts
}

function ResultRow({
  entry,
  selected,
  rowIndex,
  query,
  onClick,
}: {
  entry: SearchResult
  selected: boolean
  rowIndex: number
  query: string
  onClick: (e: React.MouseEvent) => void
}) {
  const isDir = entry.type === 'dir'
  return (
    <button
      data-row-index={rowIndex}
      onClick={onClick}
      className={cn(
        'flex w-full flex-col gap-0.5 px-2 py-1.5 text-left',
        selected ? 'bg-ink text-on-ink' : 'text-ink hover:bg-well',
      )}
    >
      <span className="flex items-center gap-1.5 text-[13px]">
        {isDir ? <Folder size={13} className="shrink-0" /> : <File size={13} className="shrink-0 text-ink-2" />}
        <span className="truncate">{highlight(entry.name, query)}</span>
      </span>
      {entry.match && (
        <span className={cn('truncate pl-5 text-[11.5px] font-mono-ferry', selected ? 'text-on-ink/80' : 'text-ink-2')}>
          <span className="text-ink-3">{entry.match.line}:</span> {highlight(entry.match.text.trim(), query)}
        </span>
      )}
    </button>
  )
}
