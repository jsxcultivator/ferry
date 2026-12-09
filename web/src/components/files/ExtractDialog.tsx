import { useState } from 'react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { fsApi, ApiError, type Entry, type ConflictMode } from '@/lib/api'
import { completeSegment, normalizePath, splitForCompletion } from '@/lib/path'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'

export function ExtractDialog({
  entry,
  onCancel,
  onDone,
}: {
  entry: Entry
  onCancel: () => void
  onDone: () => void
}) {
  const [dest, setDest] = useState(entry.path.slice(0, entry.path.lastIndexOf('/')) || '/')
  const [candidates, setCandidates] = useState<string[]>([])
  const [conflict, setConflict] = useState<ConflictMode>('fail')
  const [busy, setBusy] = useState(false)

  async function refreshCandidates(value: string) {
    const { dir, partial } = splitForCompletion(value)
    try {
      const res = await fsApi.list({ path: dir, hidden: true, sort: 'name', order: 'asc', limit: 2000 })
      setCandidates(completeSegment(partial, res.entries.filter((e) => e.type === 'dir').map((e) => e.name)))
    } catch {
      setCandidates([])
    }
  }

  async function run() {
    setBusy(true)
    try {
      const res = await fsApi.extract(entry.path, normalizePath(dest), conflict)
      toast.success(`Extracted ${res.files} file${res.files === 1 ? '' : 's'} (${formatBytes(res.bytes)})`)
      onDone()
    } catch (e) {
      if (e instanceof ApiError && e.code === 'exists') {
        toast.error('Some files already exist there. Choose a different conflict option.')
      } else {
        toast.error(e instanceof Error ? e.message : 'Could not extract this archive.')
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onCancel()}>
      <DialogContent title={`Extract ${entry.name}`} description="Choose where to extract and what to do with conflicts.">
        <div className="flex flex-col gap-3">
          <label className="relative flex flex-col gap-1 text-[12.5px] text-ink-2">
            Destination
            <input
              autoFocus
              value={dest}
              onChange={(e) => { setDest(e.target.value); void refreshCandidates(e.target.value) }}
              onKeyDown={(e) => {
                if (e.key === 'Tab' && candidates.length) {
                  e.preventDefault()
                  const { dir } = splitForCompletion(dest)
                  const next = dir === '/' ? `/${candidates[0]}/` : `${dir}${candidates[0]}/`
                  setDest(next)
                  void refreshCandidates(next)
                } else if (e.key === 'Enter') void run()
              }}
              className="font-mono-ferry h-7 rounded border border-rule bg-paper px-2 text-ink outline-none focus-visible:border-signal"
              spellCheck={false}
            />
            {candidates.length > 0 && (
              <ul className="font-mono-ferry absolute left-0 top-14 z-10 max-h-32 w-full overflow-auto rounded-md border border-rule bg-paper py-1 text-[12px] shadow-[var(--shadow-float)]">
                {candidates.map((c) => (
                  <li
                    key={c}
                    className="cursor-pointer px-2 py-1 text-ink hover:bg-well"
                    onMouseDown={(e) => {
                      e.preventDefault()
                      const { dir } = splitForCompletion(dest)
                      const next = dir === '/' ? `/${c}/` : `${dir}${c}/`
                      setDest(next)
                      void refreshCandidates(next)
                    }}
                  >
                    {c}/
                  </li>
                ))}
              </ul>
            )}
          </label>
          <div className="flex items-center gap-1 text-[12.5px]">
            <span className="mr-1 text-ink-2">If files exist</span>
            <div className="flex rounded border border-rule p-0.5">
              {(['fail', 'skip', 'overwrite'] as const).map((m) => (
                <button
                  key={m}
                  onClick={() => setConflict(m)}
                  className={cn('rounded px-2 py-0.5', conflict === m ? 'bg-ink text-on-ink' : 'text-ink-2 hover:text-ink')}
                >
                  {m === 'fail' ? 'Stop' : m === 'skip' ? 'Skip' : 'Replace'}
                </button>
              ))}
            </div>
          </div>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button onClick={onCancel} disabled={busy}>Cancel</Button>
          <Button variant="primary" onClick={run} disabled={busy}>{busy ? 'Extracting…' : 'Extract'}</Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let v = n / 1024
  let i = 0
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++ }
  return `${v.toFixed(v < 10 ? 1 : 0)} ${units[i]}`
}
