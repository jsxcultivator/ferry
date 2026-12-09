import { Bookmark, FolderTree, History, Search, Settings, TerminalSquare } from 'lucide-react'
import { Tooltip } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/store/auth'
import { useUiStore } from '@/store/ui'

export type RailSection = 'explorer' | 'search' | 'bookmarks' | 'recent'

export function ActivityRail({
  section,
  onSection,
  onSettings,
}: {
  section: RailSection
  onSection: (s: RailSection) => void
  onSettings: () => void
}) {
  const canTerminal = useAuthStore((s) => s.capabilities.terminal && s.user?.can_terminal)
  const terminalOpen = useUiStore((s) => s.terminalOpen)
  const setTerminalOpen = useUiStore((s) => s.setTerminalOpen)

  const items: { key: RailSection; icon: React.ReactNode; label: string }[] = [
    { key: 'explorer', icon: <FolderTree size={17} />, label: 'Explorer' },
    { key: 'search', icon: <Search size={17} />, label: 'Search' },
    { key: 'bookmarks', icon: <Bookmark size={17} />, label: 'Bookmarks' },
    { key: 'recent', icon: <History size={17} />, label: 'Recent' },
  ]

  return (
    <nav className="flex w-12 flex-col items-center justify-between border-r border-rule bg-shelf py-2" aria-label="Activity">
      <div className="flex flex-col items-center gap-1">
        {items.map((it) => (
          <Tooltip key={it.key} label={it.label} side="right">
            <button
              aria-label={it.label}
              aria-pressed={section === it.key}
              onClick={() => onSection(it.key)}
              className={cn(
                'flex h-8 w-8 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink',
                section === it.key && 'bg-well text-ink',
              )}
            >
              {it.icon}
            </button>
          </Tooltip>
        ))}
        {canTerminal && (
          <Tooltip label="Terminal" side="right">
            <button
              aria-label="Toggle terminal"
              aria-pressed={terminalOpen}
              onClick={() => setTerminalOpen(!terminalOpen)}
              className={cn(
                'flex h-8 w-8 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink',
                terminalOpen && 'bg-well text-ink',
              )}
            >
              <TerminalSquare size={17} />
            </button>
          </Tooltip>
        )}
      </div>
      <Tooltip label="Settings" side="right">
        <button
          aria-label="Settings"
          onClick={onSettings}
          className="flex h-8 w-8 items-center justify-center rounded text-ink-2 hover:bg-well hover:text-ink"
        >
          <Settings size={17} />
        </button>
      </Tooltip>
    </nav>
  )
}
