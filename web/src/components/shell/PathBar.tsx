import { useEffect, useRef, useState } from 'react'
import { ChevronLeft, MoreHorizontal } from 'lucide-react'
import { fsApi, ApiError } from '@/lib/api'
import { completeSegment, collapseCrumbs, crumbPath, normalizePath, splitForCompletion } from '@/lib/path'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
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

export function PathBar({ path, onNavigate }: { path: string; onNavigate: (path: string) => void }) {
  const [editing, setEditing] = useState(false)
  const [typed, setTyped] = useState(path)
  const [candidates, setCandidates] = useState<string[]>([])
  const [candidateIdx, setCandidateIdx] = useState(0)
  const [mobileExpanded, setMobileExpanded] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)
  const isMobile = useIsMobile()

  useEffect(() => {
    if (editing) {
      setTyped(path)
      requestAnimationFrame(() => {
        inputRef.current?.focus()
        inputRef.current?.select()
      })
    }
  }, [editing, path])

  // Global Ctrl/Cmd+L enters edit mode, per the path-bar signature.
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'l') {
        e.preventDefault()
        setEditing(true)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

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

  async function commit() {
    const target = normalizePath(typed)
    try {
      const stat = await fsApi.stat(target)
      if (stat.type !== 'dir') {
        toast.error(`"${target}" is not a folder.`)
        return
      }
      onNavigate(target)
      setEditing(false)
    } catch (e) {
      const msg = e instanceof ApiError
        ? (e.code === 'not_found' ? `Ferry can't find "${target}".` : e.message)
        : 'Could not find that folder.'
      toast.error(msg)
      // stay in edit mode so the user can correct the path
    }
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
      void commit()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      setTyped(path)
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
          aria-label="Path"
        />
        {candidates.length > 0 && (
          <ul
            className="font-mono-ferry absolute left-0 top-8 z-20 max-h-48 w-full origin-top overflow-auto rounded-md border border-rule bg-paper py-1 text-[12.5px] shadow-[var(--shadow-float)]"
            style={{ animation: 'ferry-pop-in 140ms var(--ease-out)' }}
          >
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

  // Fold the middle crumbs only when the full path would not fit. Rough
  // budget: viewport minus rail, sidebar and toolbar buttons, at ~8px per
  // JetBrains Mono character at 13px.
  const budgetChars = typeof window === 'undefined' ? 60 : Math.floor((window.innerWidth - 300 - 360) / 8.2)
  const plan = path.length <= budgetChars ? collapseCrumbs(path, Number.MAX_SAFE_INTEGER) : collapseCrumbs(path, 2)
  const lastIndex = plan.tail.length ? plan.tail[plan.tail.length - 1].index : plan.head[plan.head.length - 1]?.index

  if (isMobile && !mobileExpanded) {
    const current = plan.tail.length ? plan.tail[plan.tail.length - 1] : plan.head[plan.head.length - 1]
    return (
      <button
        className="font-mono-ferry flex h-9 flex-1 items-center gap-1 overflow-hidden px-1 text-[13px] text-ink"
        onClick={() => setMobileExpanded(true)}
      >
        <ChevronLeft
          size={15}
          className="shrink-0 text-ink-2"
          onClick={(e) => { e.stopPropagation(); onNavigate(path.split('/').slice(0, -1).join('/') || '/') }}
        />
        <span className="truncate" style={{ fontWeight: 560 }}>{current ? current.seg : '/'}</span>
      </button>
    )
  }

  return (
    <div
      className="font-mono-ferry flex h-7 flex-1 items-center overflow-hidden whitespace-nowrap rounded border border-transparent px-1 text-[13px] text-ink hover:border-rule"
      onClick={(e) => {
        if (e.target === e.currentTarget) setEditing(true)
        if (isMobile) setMobileExpanded(false)
      }}
    >
      <button
        className="rounded px-1 text-ink-2 hover:text-ink hover:underline"
        onClick={() => onNavigate('/')}
      >
        /
      </button>
      {plan.head.map((s) => (
        <Crumb key={s.index} seg={s.seg} isLast={s.index === lastIndex} onClick={() => onNavigate(crumbPath(path, s.index))} />
      ))}
      {plan.collapsed && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button className="mx-0.5 rounded px-1 text-ink-3 hover:text-ink" aria-label="Show hidden path segments">
              <MoreHorizontal size={14} />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start">
            {plan.collapsed.map((s) => (
              <DropdownMenuItem key={s.index} onSelect={() => onNavigate(crumbPath(path, s.index))} className="font-mono-ferry">
                {s.seg}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {plan.tail.map((s) => (
        <Crumb key={s.index} seg={s.seg} isLast={s.index === lastIndex} onClick={() => onNavigate(crumbPath(path, s.index))} />
      ))}
      <span className="ml-1 flex-1 cursor-text" onClick={() => setEditing(true)} aria-hidden />
    </div>
  )
}

function Crumb({ seg, isLast, onClick }: { seg: string; isLast: boolean; onClick: () => void }) {
  return (
    <span className="flex items-center">
      <button
        className="rounded px-0.5 text-ink hover:underline"
        style={{ fontWeight: isLast ? 560 : 420 }}
        onClick={onClick}
      >
        {seg}
      </button>
      {!isLast && <span className="text-ink-3">/</span>}
    </span>
  )
}
