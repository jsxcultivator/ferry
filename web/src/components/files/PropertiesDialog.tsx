import { useState } from 'react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { fsApi, type Entry } from '@/lib/api'
import { octalToGrid, gridToOctal, octalToSymbolic, isValidOctal, type RwxGrid } from '@/lib/chmod'
import { useAuthStore } from '@/store/auth'
import { toast } from 'sonner'

const CATEGORIES: { key: keyof Pick<RwxGrid, 'owner' | 'group' | 'other'>; label: string }[] = [
  { key: 'owner', label: 'Owner' },
  { key: 'group', label: 'Group' },
  { key: 'other', label: 'Other' },
]

export function PropertiesDialog({ entry, onClose, onChanged }: { entry: Entry; onClose: () => void; onChanged: () => void }) {
  const [grid, setGrid] = useState<RwxGrid>(() => octalToGrid(entry.mode))
  const [octalInput, setOctalInput] = useState(gridToOctal(octalToGrid(entry.mode)))
  const [recursive, setRecursive] = useState(false)
  const [owner, setOwner] = useState(entry.owner)
  const [group, setGroup] = useState(entry.group)
  const canChown = useAuthStore((s) => s.capabilities.chown)
  const process = useAuthStore((s) => s.server)
  void process

  function updateGrid(next: RwxGrid) {
    setGrid(next)
    setOctalInput(gridToOctal(next))
  }

  function updateOctal(value: string) {
    setOctalInput(value)
    if (isValidOctal(value)) setGrid(octalToGrid(value))
  }

  async function apply() {
    try {
      if (!isValidOctal(octalInput)) {
        toast.error('Enter a valid octal mode, e.g. 0755.')
        return
      }
      await fsApi.chmod(entry.path, octalInput, recursive)
      if (canChown && (owner !== entry.owner || group !== entry.group)) {
        await fsApi.chown(entry.path, owner, group, recursive)
      }
      toast.success('Permissions updated')
      onChanged()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ferry can't change this. Check that it has permission.")
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={entry.name} description={entry.path}>
        <div className="flex flex-col gap-3">
          <table className="w-full text-[12.5px]">
            <thead>
              <tr className="text-ink-2">
                <th className="text-left font-normal"></th>
                <th className="font-normal">Read</th>
                <th className="font-normal">Write</th>
                <th className="font-normal">Execute</th>
              </tr>
            </thead>
            <tbody>
              {CATEGORIES.map((cat) => (
                <tr key={cat.key}>
                  <td className="text-ink">{cat.label}</td>
                  {(['r', 'w', 'x'] as const).map((perm) => (
                    <td key={perm} className="text-center">
                      <input
                        type="checkbox"
                        checked={grid[cat.key][perm]}
                        onChange={(e) =>
                          updateGrid({ ...grid, [cat.key]: { ...grid[cat.key], [perm]: e.target.checked } })
                        }
                      />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>

          <label className="flex items-center justify-between text-[12.5px] text-ink-2">
            <span>Octal</span>
            <input
              value={octalInput}
              onChange={(e) => updateOctal(e.target.value)}
              className="font-mono-ferry h-6 w-20 rounded border border-rule bg-paper px-2 text-right text-ink outline-none focus-visible:border-signal"
            />
          </label>
          <p className="font-mono-ferry text-[12.5px] text-ink-2">{octalToSymbolic(octalInput, entry.type === 'dir')}</p>

          {canChown && (
            <div className="flex gap-2">
              <label className="flex-1 flex flex-col gap-1 text-[12px] text-ink-2">
                Owner
                <input value={owner} onChange={(e) => setOwner(e.target.value)} className="h-6 rounded border border-rule bg-paper px-2 text-ink outline-none" />
              </label>
              <label className="flex-1 flex flex-col gap-1 text-[12px] text-ink-2">
                Group
                <input value={group} onChange={(e) => setGroup(e.target.value)} className="h-6 rounded border border-rule bg-paper px-2 text-ink outline-none" />
              </label>
            </div>
          )}

          {entry.type === 'dir' && (
            <label className="flex items-center justify-between text-[12.5px] text-ink-2">
              <span>Apply recursively</span>
              <Switch checked={recursive} onCheckedChange={setRecursive} />
            </label>
          )}

          {!entry.writable && (
            <p className="text-[12px] text-warn">
              Ferry can't write here. Check that the owning user matches the process user shown in Settings → About.
            </p>
          )}
        </div>

        <div className="mt-4 flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" onClick={apply}>Apply</Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
