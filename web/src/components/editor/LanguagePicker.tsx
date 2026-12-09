import { useEffect, useRef, useState } from 'react'
import { Check } from 'lucide-react'
import { LANGUAGE_OPTIONS, type LanguageInfo } from '@/lib/language'
import { cn } from '@/lib/utils'

/** Searchable language override picker, opened from the status strip. */
export function LanguagePicker({
  value,
  onChange,
}: {
  value: LanguageInfo
  onChange: (lang: LanguageInfo) => void
}) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [highlight, setHighlight] = useState(0)
  const rootRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)

  const filtered = LANGUAGE_OPTIONS.filter((l) => l.label.toLowerCase().includes(query.toLowerCase()))

  useEffect(() => {
    if (!open) return
    inputRef.current?.focus()
    setQuery('')
    setHighlight(0)
    function onDocClick(e: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDocClick)
    return () => document.removeEventListener('mousedown', onDocClick)
  }, [open])

  function select(l: LanguageInfo) {
    onChange(l)
    setOpen(false)
  }

  return (
    <div ref={rootRef} className="relative">
      <button
        onClick={() => setOpen((o) => !o)}
        className="rounded px-1.5 py-0.5 text-ink-2 hover:bg-well hover:text-ink"
        aria-haspopup="listbox"
        aria-expanded={open}
      >
        {value.label}
      </button>
      {open && (
        <div
          className="ferry-pop absolute bottom-6 right-0 z-50 w-56 rounded-md border border-rule bg-paper shadow-[var(--shadow-float)]"
          data-state="open"
          role="listbox"
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault()
              setHighlight((h) => Math.min(h + 1, filtered.length - 1))
            } else if (e.key === 'ArrowUp') {
              e.preventDefault()
              setHighlight((h) => Math.max(h - 1, 0))
            } else if (e.key === 'Enter') {
              e.preventDefault()
              if (filtered[highlight]) select(filtered[highlight])
            } else if (e.key === 'Escape') {
              setOpen(false)
            }
          }}
        >
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value)
              setHighlight(0)
            }}
            placeholder="Search languages…"
            className="w-full border-b border-rule bg-transparent px-2 py-1.5 text-[12.5px] text-ink outline-none font-ui"
          />
          <div className="max-h-56 overflow-y-auto p-1">
            {filtered.length === 0 && <p className="px-2 py-2 text-[12px] text-ink-3">No matching language.</p>}
            {filtered.map((l, i) => (
              <button
                key={l.label}
                onMouseEnter={() => setHighlight(i)}
                onClick={() => select(l)}
                className={cn(
                  'flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px] text-ink',
                  i === highlight && 'bg-well',
                )}
              >
                <span className="w-3 shrink-0">{l.label === value.label && <Check size={12} />}</span>
                <span className="truncate">{l.label}</span>
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}
