import { Files, Search, TerminalSquare, MoreHorizontal } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/store/auth'
import { useUiStore } from '@/store/ui'

export type MobilePanel = 'files' | 'search' | 'terminal' | 'more'

/** Bottom tab bar for <768px. Safe-area aware; 'more' opens the sheet instead of switching panel. */
export function MobileBar() {
  const panel = useUiStore((s) => s.mobilePanel)
  const setPanel = useUiStore((s) => s.setMobilePanel)
  const setSheetOpen = useUiStore((s) => s.setMobileSheetOpen)
  const canTerminal = useAuthStore((s) => s.capabilities.terminal && s.user?.can_terminal)

  const items: { key: MobilePanel; icon: React.ReactNode; label: string }[] = [
    { key: 'files', icon: <Files size={19} />, label: 'Files' },
    { key: 'search', icon: <Search size={19} />, label: 'Search' },
    ...(canTerminal ? [{ key: 'terminal' as const, icon: <TerminalSquare size={19} />, label: 'Terminal' }] : []),
    { key: 'more', icon: <MoreHorizontal size={19} />, label: 'More' },
  ]

  return (
    <nav
      aria-label="Sections"
      className="flex shrink-0 items-stretch border-t border-rule bg-shelf"
      style={{ paddingBottom: 'env(safe-area-inset-bottom)' }}
    >
      {items.map((it) => (
        <button
          key={it.key}
          aria-label={it.label}
          aria-pressed={panel === it.key}
          onClick={() => (it.key === 'more' ? setSheetOpen(true) : setPanel(it.key))}
          className={cn(
            'flex flex-1 flex-col items-center justify-center gap-0.5 py-1.5 text-[11px]',
            panel === it.key ? 'text-ink' : 'text-ink-2',
          )}
        >
          {it.icon}
          <span>{it.label}</span>
        </button>
      ))}
    </nav>
  )
}
