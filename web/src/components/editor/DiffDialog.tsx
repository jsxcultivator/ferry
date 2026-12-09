import { Suspense, lazy } from 'react'
import { X } from 'lucide-react'
import { Button } from '@/components/ui/button'

const DiffEditor = lazy(async () => {
  const [{ configureMonaco }, mod] = await Promise.all([
    import('@/lib/monaco-setup'),
    import('@monaco-editor/react'),
  ])
  configureMonaco()
  return { default: mod.DiffEditor }
})

/**
 * Side-by-side Monaco diff for the stale-file banner's "Compare" action:
 * disk (left, read-only) vs. your unsaved edits (right).
 */
export function DiffDialog({
  diskContent,
  yourContent,
  language,
  theme,
  onKeepMine,
  onUseDisk,
  onClose,
}: {
  diskContent: string
  yourContent: string
  language: string
  theme: string
  onKeepMine: () => void
  onUseDisk: () => void
  onClose: () => void
}) {
  return (
    <div className="ferry-overlay fixed inset-0 z-50 flex flex-col bg-black/30" data-state="open">
      <div className="m-6 flex flex-1 flex-col overflow-hidden rounded-lg border border-rule bg-paper shadow-[var(--shadow-float)]">
        <div className="flex items-center justify-between border-b border-rule px-4 py-2">
          <div>
            <p className="text-[14px] font-semibold text-ink">Compare with disk</p>
            <p className="text-[12px] text-ink-2">Left: on disk now. Right: your unsaved edits.</p>
          </div>
          <button onClick={onClose} aria-label="Close" className="text-ink-3 hover:text-ink">
            <X size={16} />
          </button>
        </div>
        <div className="min-h-0 flex-1">
          <Suspense fallback={<div className="p-4 text-[12.5px] text-ink-3">Loading diff…</div>}>
            <DiffEditor
              height="100%"
              language={language}
              original={diskContent}
              modified={yourContent}
              theme={theme}
              options={{ readOnly: true, renderSideBySide: true, fontFamily: "'JetBrains Mono Variable', monospace", fontSize: 13 }}
            />
          </Suspense>
        </div>
        <div className="flex justify-end gap-2 border-t border-rule px-4 py-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button onClick={onUseDisk}>Use disk version</Button>
          <Button variant="primary" onClick={onKeepMine}>Keep mine</Button>
        </div>
      </div>
    </div>
  )
}
