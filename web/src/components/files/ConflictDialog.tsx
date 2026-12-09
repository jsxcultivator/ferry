import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'

export function ConflictDialog({
  names,
  onCancel,
  onResolve,
}: {
  names: string[]
  onCancel: () => void
  onResolve: (mode: 'skip' | 'rename' | 'overwrite') => void
}) {
  return (
    <Dialog open onOpenChange={(o) => !o && onCancel()}>
      <DialogContent title="Some items already exist" description="Choose how to handle the conflicts below.">
        <ul className="max-h-32 overflow-y-auto rounded border border-rule bg-shelf p-2 text-[12.5px] text-ink-2 font-mono-ferry">
          {names.map((n) => (
            <li key={n} className="truncate">{n}</li>
          ))}
        </ul>
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button onClick={onCancel}>Cancel</Button>
          <Button onClick={() => onResolve('skip')}>Skip</Button>
          <Button onClick={() => onResolve('rename')}>Keep both</Button>
          <Button variant="danger" onClick={() => onResolve('overwrite')}>Replace</Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
