import { useEffect, useState } from 'react'
import { Terminal as TerminalIcon } from 'lucide-react'
import { useAuthStore } from '@/store/auth'
import { terminalApi } from '@/lib/api'
import { formatBytes, modKeyLabel } from '@/lib/utils'

export function StatusBar({
  path,
  selectionCount,
  free,
  onPalette,
  onAbout,
  terminalOpen,
  onToggleTerminal,
}: {
  path: string
  selectionCount: number
  free: number | null
  onPalette: () => void
  onAbout?: () => void
  terminalOpen?: boolean
  onToggleTerminal?: () => void
}) {
  const user = useAuthStore((s) => s.user)
  const hostname = useAuthStore((s) => s.server?.hostname)
  const canTerminal = useAuthStore((s) => s.capabilities.terminal && s.user?.can_terminal)
  const [terminalCount, setTerminalCount] = useState(0)

  // Poll the terminal session count lightly so the connection indicator
  // reflects reality without needing a websocket just for this badge.
  useEffect(() => {
    if (!canTerminal) return
    let cancelled = false
    async function poll() {
      try {
        const { sessions } = await terminalApi.list()
        if (!cancelled) setTerminalCount(sessions.filter((s) => !s.exited).length)
      } catch {
        /* ignore */
      }
    }
    void poll()
    const id = window.setInterval(poll, 5000)
    return () => {
      cancelled = true
      window.clearInterval(id)
    }
  }, [canTerminal, terminalOpen])

  const facts = [
    user && hostname ? `${user.username}@${hostname}` : null,
    path,
    selectionCount > 0 ? `${selectionCount} selected` : null,
    free !== null ? `${formatBytes(free)} free` : null,
  ].filter(Boolean)

  return (
    <div className="flex h-6 items-center justify-between border-t border-rule bg-shelf px-3 text-[11.5px] text-ink-2">
      <div className="font-ui tabular-nums flex items-center gap-1 truncate">
        {facts.map((f, i) => {
          const isFree = i === facts.length - 1 && free !== null
          return (
            <span key={i} className="flex items-center gap-1">
              {i > 0 && <span className="text-ink-3">·</span>}
              {isFree ? (
                <button onClick={onAbout} className="truncate rounded hover:text-ink hover:underline" title="About Ferry">
                  {f}
                </button>
              ) : (
                <span className="truncate">{f}</span>
              )}
            </span>
          )
        })}
      </div>
      <div className="flex items-center gap-2">
        {canTerminal && (
          <button
            onClick={onToggleTerminal}
            className="flex items-center gap-1 rounded px-1.5 py-0.5 hover:bg-well hover:text-ink"
            title={terminalOpen ? 'Close terminal panel' : 'Open terminal panel'}
          >
            <TerminalIcon size={11} />
            <span className={terminalCount > 0 ? 'text-ok' : 'text-ink-3'}>{terminalCount}</span>
          </button>
        )}
        <button onClick={onPalette} className="shrink-0 flex items-center gap-1 rounded px-1.5 py-0.5 text-ink-3 hover:bg-well hover:text-ink" title="Command palette">
          <kbd className="font-mono-ferry rounded border border-rule bg-well px-1 py-px text-[10.5px] leading-tight text-ink-2">
            {modKeyLabel()}
          </kbd>
          <kbd className="font-mono-ferry rounded border border-rule bg-well px-1 py-px text-[10.5px] leading-tight text-ink-2">K</kbd>
        </button>
      </div>
    </div>
  )
}
