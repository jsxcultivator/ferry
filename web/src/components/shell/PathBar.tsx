import { useEffect, useRef, useState } from 'react'
import { fsApi } from '@/lib/api'
import { completeSegment, crumbPath, normalizePath, pathSegments, splitForCompletion } from '@/lib/path'
import { cn } from '@/lib/utils'

export function PathBar({ path, onNavigate }: { path: string; onNavigate: (path: string) => void }) {
  const [editing, setEditing] = useState(false)
  const [typed, setTyped] = useState(path)
  const [candidates, setCandidates] = useState<string[]>([])
  const [candidateIdx, setCandidateIdx] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (editing) {
      setTyped(path)
      requestAnimationFrame(() => inputRef.current?.focus())
    }
  }, [editing, path])

  async function refreshCandidates(value: string) {
    const { dir, partial } = splitForCompletion(value)
    try {
      const res = await fsApi.list({ path: dir, hidden: true, sort: 'name', order: 'asc', limit: 2000 })
      const dirNames = res.entries.filter((e) => e.type === 'dir').map((e) => e.name)
      setCandidates(completeSegment(partial, dirNames))
      setCandidateIdx(0)
    } catch {
      setCandidates([])
    }
  }

  function applyCandidate(name: string) {
    const { dir } = splitForCompletion(typed)
    const next = dir === '/' ? `/${name}/` : `${dir}${name}/`
    setTyped(next)
    void refreshCandidates(next)
  }

  function onKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'Tab') {
      e.preventDefault()
      if (candidates.length > 0) applyCandidate(candidates[candidateIdx])
    } else if (e.key === 'ArrowDown') {
      e.preventDefault()
      if (candidates.length) setCandidateIdx((i) => (i + 1) % candidates.length)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      if (candidates.length) setCandidateIdx((i) => (i - 1 + candidates.length) % candidates.length)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      onNavigate(normalizePath(typed))
      setEditing(false)
    } else if (e.key === 'Escape') {
      e.preventDefault()
      setEditing(false)
    }
  }

  if (editing) {
    return (
      <div className="relative flex-1">
        <input
          ref={inputRef}
          className="font-mono-ferry h-7 w-full rounded border border-signal bg-paper px-2 text-[13px] text-ink outline-none"
          value={typed}
          onChange={(e) => {
            setTyped(e.target.value)
            void refreshCandidates(e.target.value)
          }}
          onBlur={() => setEditing(false)}
          onKeyDown={onKeyDown}
          spellCheck={false}
        />
        {candidates.length > 0 && (
          <ul className="absolute left-0 top-8 z-20 w-full max-h-48 overflow-auto rounded-md border border-rule bg-paper py-1 shadow-[var(--shadow-float)] font-mono-ferry text-[12.5px]">
            {candidates.map((c, i) => (
              <li
                key={c}
                className={cn('cursor-pointer px-2 py-1', i === candidateIdx ? 'bg-ink text-on-ink' : 'text-ink')}
                onMouseDown={(e) => {
                  e.preventDefault()
                  applyCandidate(c)
                }}
              >
                {c}/
              </li>
            ))}
          </ul>
        )}
      </div>
    )
  }

  const segs = pathSegments(path)
  return (
    <div
      className="font-mono-ferry flex h-7 flex-1 items-center overflow-hidden whitespace-nowrap rounded border border-transparent px-1 text-[13px] text-ink hover:border-rule"
      onClick={(e) => {
        if (e.target === e.currentTarget) setEditing(true)
      }}
    >
      <button
        className="rounded px-1 text-ink-2 hover:text-ink hover:underline"
        onClick={() => onNavigate('/')}
      >
        /
      </button>
      {segs.map((seg, i) => (
        <span key={i} className="flex items-center">
          <button
            className="rounded px-0.5 text-ink hover:underline"
            onClick={() => onNavigate(crumbPath(path, i))}
          >
            {seg}
          </button>
          {i < segs.length - 1 && <span className="text-ink-3">/</span>}
        </span>
      ))}
      <span className="ml-1 flex-1 cursor-text" onClick={() => setEditing(true)} aria-hidden />
    </div>
  )
}
