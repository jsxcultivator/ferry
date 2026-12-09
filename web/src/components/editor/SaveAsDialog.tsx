import { useEffect, useRef, useState } from 'react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { fsApi } from '@/lib/api'
import { completeSegment, splitForCompletion, normalizePath } from '@/lib/path'

export type SaveAsResult = 'ok' | 'exists'

/**
 * Save As dialog: a path input with directory tab-completion (reusing the
 * same completion primitives as the path bar), create:true semantics, and
 * an explicit replace confirmation on 409 exists.
 */
export function SaveAsDialog({
  initialPath,
  trySave,
  onDone,
  onCancel,
}: {
  initialPath: string
  /** Attempts the save; return 'exists' to trigger the replace-confirm step. */
  trySave: (path: string, overwrite: boolean) => Promise<SaveAsResult>
  onDone: (path: string) => void
  onCancel: () => void
}) {
  const [value, setValue] = useState(initialPath)
  const [candidates, setCandidates] = useState<string[]>([])
  const [candidateIdx, setCandidateIdx] = useState(0)
  const [phase, setPhase] = useState<'input' | 'confirm' | 'saving'>('input')
  const [error, setError] = useState<string | null>(null)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    inputRef.current?.focus()
    inputRef.current?.select()
  }, [])

  async function loadCandidates() {
    const { dir, partial } = splitForCompletion(value)
    try {
      const res = await fsApi.list({ path: dir, hidden: true, sort: 'name', order: 'asc', limit: 2000 })
      const names = res.entries.filter((e) => e.type === 'dir').map((e) => e.name)
      setCandidates(completeSegment(partial, names))
      setCandidateIdx(0)
    } catch {
      setCandidates([])
    }
  }

  async function submit(overwrite: boolean) {
    setError(null)
    setPhase('saving')
    try {
      const path = normalizePath(value)
      const result = await trySave(path, overwrite)
      if (result === 'exists') {
        setPhase('confirm')
      } else {
        onDone(path)
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not save this file.')
      setPhase('input')
    }
  }

  if (phase === 'confirm') {
    return (
      <Dialog open onOpenChange={(o) => !o && onCancel()}>
        <DialogContent title="Replace existing file?" description={`${normalizePath(value)} already exists.`}>
          <div className="flex justify-end gap-2">
            <Button onClick={() => setPhase('input')}>Cancel</Button>
            <Button variant="danger" onClick={() => void submit(true)}>Replace</Button>
          </div>
        </DialogContent>
      </Dialog>
    )
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onCancel()}>
      <DialogContent title="Save As" description="Type a destination path. Tab completes folder names.">
        <input
          ref={inputRef}
          value={value}
          disabled={phase === 'saving'}
          onChange={(e) => {
            setValue(e.target.value)
            void loadCandidates()
          }}
          onKeyDown={(e) => {
            if (e.key === 'Tab') {
              e.preventDefault()
              if (candidates.length) {
                const { dir } = splitForCompletion(value)
                const next = dir === '/' ? `/${candidates[candidateIdx]}/` : `${dir}${candidates[candidateIdx]}/`
                setValue(next)
                setCandidateIdx((i) => (i + 1) % candidates.length)
              }
            } else if (e.key === 'Enter') {
              e.preventDefault()
              void submit(false)
            } else if (e.key === 'Escape') {
              onCancel()
            }
          }}
          className="w-full rounded border border-rule bg-paper px-2 py-1.5 text-[13px] text-ink font-mono-ferry outline-none focus-visible:border-signal"
          spellCheck={false}
        />
        {candidates.length > 0 && (
          <p className="mt-1 truncate text-[11.5px] text-ink-3">
            Tab completes: {candidates.slice(0, 6).join(', ')}
          </p>
        )}
        {error && <p className="mt-1 text-[12px] text-danger">{error}</p>}
        <div className="mt-3 flex justify-end gap-2">
          <Button onClick={onCancel}>Cancel</Button>
          <Button variant="primary" disabled={phase === 'saving'} onClick={() => void submit(false)}>
            {phase === 'saving' ? 'Saving…' : 'Save'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
