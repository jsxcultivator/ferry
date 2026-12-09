import { FileText, Folder, X } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTabsStore, type Tab } from '@/store/tabs'

export function TabBar() {
  const tabs = useTabsStore((s) => s.tabs)
  const activeId = useTabsStore((s) => s.activeId)
  const setActive = useTabsStore((s) => s.setActive)
  const close = useTabsStore((s) => s.close)

  return (
    <div role="tablist" className="flex h-9 items-stretch overflow-x-auto border-b border-rule bg-shelf">
      {tabs.map((t) => (
        <TabButton key={t.id} tab={t} active={t.id === activeId} onSelect={() => setActive(t.id)} onClose={() => close(t.id)} />
      ))}
    </div>
  )
}

function TabButton({ tab, active, onSelect, onClose }: { tab: Tab; active: boolean; onSelect: () => void; onClose: () => void }) {
  return (
    <div
      role="tab"
      aria-selected={active}
      onClick={onSelect}
      className={cn(
        'group flex max-w-[200px] shrink-0 cursor-pointer items-center gap-1.5 border-r border-rule px-3 text-[12.5px]',
        active ? 'bg-paper text-ink' : 'text-ink-2 hover:bg-well',
      )}
      style={{ animation: 'ferry-fade-in 120ms var(--ease-out)' }}
    >
      {tab.kind === 'files' ? <Folder size={13} /> : <FileText size={13} />}
      <span className="truncate">{tab.title}</span>
      {!tab.pinned && (
        <span className="relative flex h-3 w-3 shrink-0 items-center justify-center">
          <span
            className={cn(
              'absolute h-1.5 w-1.5 rounded-full bg-warn transition-opacity duration-100',
              tab.dirty ? 'opacity-100' : 'opacity-0 group-hover:opacity-0',
            )}
          />
          <button
            aria-label={`Close ${tab.title}`}
            onClick={(e) => {
              e.stopPropagation()
              onClose()
            }}
            className={cn(
              'absolute inset-0 flex items-center justify-center rounded text-ink-3 opacity-0 transition-opacity duration-100 hover:bg-rule hover:text-ink group-hover:opacity-100',
              !tab.dirty && 'opacity-0',
            )}
          >
            <X size={11} />
          </button>
        </span>
      )}
    </div>
  )
}
