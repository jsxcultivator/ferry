import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import type { Entry } from '@/lib/api'

export function DeleteConfirmDialog({ targets, onCancel, onConfirm }: { targets: Entry[]; onCancel: () => void; onConfirm: () => void }) {
  return (
    <Dialog open onOpenChange={(o) => !o && onCancel()}>
      <DialogContent title={`Delete ${targets.length} item${targets.length === 1 ? '' : 's'}`} description="This can't be undone.">
        <ul className="max-h-40 overflow-y-auto rounded border border-rule bg-shelf p-2 text-[12.5px] text-ink-2">
          {targets.map((t) => (
            <li key={t.path} className="truncate font-mono-ferry">{t.path}</li>
          ))}
        </ul>
        <div className="mt-4 flex justify-end gap-2">
          <Button onClick={onCancel}>Cancel</Button>
          <Button variant="danger" onClick={onConfirm}>Delete {targets.length === 1 ? '1 item' : `${targets.length} items`}</Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
