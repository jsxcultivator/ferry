import { ChevronDown, ChevronUp, RotateCcw, X, Check } from 'lucide-react'
import { useUploadStore } from '@/store/upload'
import { cn, formatBytes, formatEta } from '@/lib/utils'

export function UploadTray() {
  const items = useUploadStore((s) => s.items)
  const trayOpen = useUploadStore((s) => s.trayOpen)
  const setTrayOpen = useUploadStore((s) => s.setTrayOpen)
  const retry = useUploadStore((s) => s.retry)
  const cancel = useUploadStore((s) => s.cancel)
  const clearFinished = useUploadStore((s) => s.clearFinished)
  const resolveConflict = useUploadStore((s) => s.resolveConflict)

  if (items.length === 0) return null

  const active = items.filter((i) => i.status === 'uploading' || i.status === 'queued').length
  const totalBytes = items.reduce((a, i) => a + i.size, 0)
  const doneBytes = items.reduce((a, i) => a + i.offset, 0)
  const overallPct = totalBytes > 0 ? Math.round((doneBytes / totalBytes) * 100) : 0
  const conflicts = items.filter((i) => i.status === 'conflict')

  return (
    <div className="fixed bottom-4 right-4 z-40 w-80 overflow-hidden rounded-lg border border-rule bg-paper shadow-[var(--shadow-float)]">
      <div className="relative flex h-9 items-center justify-between border-b border-rule bg-shelf px-3">
        <span className="text-[12.5px] text-ink">
          {active > 0 ? `Uploading ${active} item${active === 1 ? '' : 's'}` : 'Uploads'} · {overallPct}%
        </span>
        <div className="flex items-center gap-1">
          <button onClick={clearFinished} className="text-ink-3 hover:text-ink" aria-label="Clear finished">
            <RotateCcw size={13} />
          </button>
          <button onClick={() => setTrayOpen(!trayOpen)} aria-label={trayOpen ? 'Collapse' : 'Expand'} className="text-ink-3 hover:text-ink">
            {trayOpen ? <ChevronDown size={14} /> : <ChevronUp size={14} />}
          </button>
        </div>
        {/* Overall progress, scaleX transform per DESIGN.md */}
        <div className="absolute bottom-0 left-0 h-[2px] w-full bg-well">
          <div
            className="h-[2px] origin-left bg-signal transition-transform duration-200"
            style={{ transform: `scaleX(${overallPct / 100})` }}
          />
        </div>
      </div>
      {conflicts.length > 0 && (
        <div className="border-b border-rule bg-paper px-3 py-2.5" role="alertdialog" aria-label="Name conflict">
          <p className="text-[12.5px] text-ink">
            {conflicts.length === 1
              ? `${conflicts[0].relPath} already exists in this folder.`
              : `${conflicts.length} files already exist in this folder.`}
          </p>
          <div className="mt-2 flex gap-1.5">
            <button className="rounded border border-rule px-2 py-1 text-[12px] hover:bg-well active:scale-[.97]" onClick={() => resolveConflict('skip', true)}>
              Skip
            </button>
            <button className="rounded border border-rule px-2 py-1 text-[12px] hover:bg-well active:scale-[.97]" onClick={() => resolveConflict('rename', true)}>
              Keep both
            </button>
            <button className="rounded bg-ink px-2 py-1 text-[12px] text-on-ink active:scale-[.97]" onClick={() => resolveConflict('overwrite', true)}>
              Replace
            </button>
          </div>
        </div>
      )}
      {trayOpen && (
        <div className="max-h-72 overflow-y-auto">
          {items.map((i) => {
            const pct = i.size > 0 ? Math.round((i.offset / i.size) * 100) : 100
            return (
              <div key={i.id} className="border-b border-rule px-3 py-2 last:border-b-0">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-[12.5px] text-ink">{i.relPath}</span>
                  <div className="flex shrink-0 items-center gap-1">
                    {i.status === 'done' && (
                      <Check size={13} className="text-ok" style={{ animation: 'ferry-fade-in 160ms var(--ease-out)' }} />
                    )}
                    {i.status === 'error' && (
                      <button onClick={() => retry(i.id)} aria-label="Retry" className="text-ink-3 hover:text-ink">
                        <RotateCcw size={12} />
                      </button>
                    )}
                    {(i.status === 'uploading' || i.status === 'queued') && (
                      <button onClick={() => cancel(i.id)} aria-label="Cancel" className="text-ink-3 hover:text-ink">
                        <X size={12} />
                      </button>
                    )}
                  </div>
                </div>
                <div className="mt-1 h-1 w-full overflow-hidden rounded-full bg-well">
                  <div
                    className={cn('h-1 origin-left rounded-full transition-transform duration-200', i.status === 'error' ? 'bg-danger' : i.status === 'done' ? 'bg-ok' : 'bg-signal')}
                    style={{ transform: `scaleX(${pct / 100})` }}
                  />
                </div>
                <div className="mt-0.5 flex justify-between text-[11px] text-ink-3">
                  <span>
                    {i.status === 'error'
                      ? i.error
                      : i.status === 'done'
                        ? 'Done'
                        : i.status === 'canceled'
                          ? i.error === 'Skipped' ? 'Skipped' : 'Canceled'
                          : i.status === 'conflict'
                            ? 'Already exists'
                          : `${formatBytes(i.offset)} / ${formatBytes(i.size)}`}
                  </span>
                  {i.status === 'uploading' && <span>{formatBytes(i.speed)}/s · {formatEta(i.etaSeconds)}</span>}
                </div>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
