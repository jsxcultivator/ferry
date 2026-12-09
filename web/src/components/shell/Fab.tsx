import { useState } from 'react'
import { Plus, FilePlus, FolderPlus, Upload } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useUiStore } from '@/store/ui'

/** Mobile floating action button, bottom-right, sitting above MobileBar. */
export function Fab() {
  const [open, setOpen] = useState(false)
  const requestFileAction = useUiStore((s) => s.requestFileAction)

  const actions = [
    { key: 'upload' as const, icon: <Upload size={15} />, label: 'Upload files' },
    { key: 'newFolder' as const, icon: <FolderPlus size={15} />, label: 'New folder' },
    { key: 'newFile' as const, icon: <FilePlus size={15} />, label: 'New file' },
  ]

  return (
    <div className="pointer-events-none absolute inset-0">
      {open && (
        <button
          aria-label="Close menu"
          className="pointer-events-auto absolute inset-0 bg-black/10"
          style={{ animation: 'ferry-fade-in 120ms var(--ease-out)' }}
          onClick={() => setOpen(false)}
        />
      )}
      <div className="pointer-events-auto absolute bottom-4 right-4 flex flex-col items-end gap-2">
        {open &&
          actions.map((a, i) => (
            <button
              key={a.key}
              onClick={() => {
                requestFileAction(a.key)
                setOpen(false)
              }}
              className="flex items-center gap-2 rounded-full border border-rule bg-paper px-3 py-2 text-[12.5px] text-ink shadow-[var(--shadow-float)]"
              style={{ animation: `ferry-fade-in 140ms var(--ease-out) ${i * 20}ms both` }}
            >
              {a.icon}
              {a.label}
            </button>
          ))}
        <button
          aria-label={open ? 'Close actions menu' : 'Open actions menu'}
          aria-expanded={open}
          onClick={() => setOpen((v) => !v)}
          className={cn(
            'flex h-12 w-12 items-center justify-center rounded-full bg-ink text-on-ink shadow-[var(--shadow-float)] transition-transform duration-140',
            open && 'rotate-45',
          )}
        >
          <Plus size={22} />
        </button>
      </div>
    </div>
  )
}
