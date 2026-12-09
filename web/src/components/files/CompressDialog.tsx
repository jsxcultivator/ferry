import { useState } from 'react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { fsApi, type Entry } from '@/lib/api'
import { joinPath, basename } from '@/lib/path'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'

export function CompressDialog({
  targets,
  dir,
  onCancel,
  onDone,
}: {
  targets: Entry[]
  dir: string
  onCancel: () => void
  onDone: () => void
}) {
  const defaultName = targets.length === 1 ? `${basename(targets[0].path)}.zip` : 'archive.zip'
  const [name, setName] = useState(defaultName)
  const [format, setFormat] = useState<'zip' | 'tar.gz'>('zip')
  const [busy, setBusy] = useState(false)

  function withExt(n: string, fmt: 'zip' | 'tar.gz') {
    const stripped = n.replace(/\.(zip|tar\.gz|tgz)$/i, '')
    return `${stripped}.${fmt === 'zip' ? 'zip' : 'tar.gz'}`
  }

  async function run() {
    setBusy(true)
    try {
      const dest = joinPath(dir, withExt(name || defaultName, format))
      await fsApi.compress(targets.map((t) => t.path), dest, format)
      toast.success(`Compressed ${targets.length} item${targets.length === 1 ? '' : 's'}`)
      onDone()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not compress these items.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onCancel()}>
      <DialogContent title={`Compress ${targets.length} item${targets.length === 1 ? '' : 's'}`}>
        <div className="flex flex-col gap-3">
          <label className="flex flex-col gap-1 text-[12.5px] text-ink-2">
            Archive name
            <input
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && void run()}
              className="font-mono-ferry h-7 rounded border border-rule bg-paper px-2 text-ink outline-none focus-visible:border-signal"
            />
          </label>
          <div className="flex items-center gap-1 text-[12.5px]">
            <span className="mr-1 text-ink-2">Format</span>
            <div className="flex rounded border border-rule p-0.5">
              {(['zip', 'tar.gz'] as const).map((f) => (
                <button
                  key={f}
                  onClick={() => setFormat(f)}
                  className={cn('rounded px-2 py-0.5', format === f ? 'bg-ink text-on-ink' : 'text-ink-2 hover:text-ink')}
                >
                  {f}
                </button>
              ))}
            </div>
          </div>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button onClick={onCancel} disabled={busy}>Cancel</Button>
          <Button variant="primary" onClick={run} disabled={busy}>
            {busy ? 'Compressing…' : 'Compress'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
