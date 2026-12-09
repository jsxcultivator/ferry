import { useAuthStore } from '@/store/auth'
import { formatBytes } from '@/lib/utils'

export function StatusBar({ path, selectionCount, free, onPalette }: { path: string; selectionCount: number; free: number | null; onPalette: () => void }) {
  const user = useAuthStore((s) => s.user)
  const hostname = useAuthStore((s) => s.server?.hostname)

  const facts = [
    user && hostname ? `${user.username}@${hostname}` : null,
    path,
    selectionCount > 0 ? `${selectionCount} selected` : null,
    free !== null ? `${formatBytes(free)} free` : null,
  ].filter(Boolean)

  return (
    <div className="flex h-6 items-center justify-between border-t border-rule bg-shelf px-3 text-[11.5px] text-ink-2">
      <div className="font-ui tabular-nums flex items-center gap-1 truncate">
        {facts.map((f, i) => (
          <span key={i} className="flex items-center gap-1">
            {i > 0 && <span className="text-ink-3">·</span>}
            <span className="truncate">{f}</span>
          </span>
        ))}
      </div>
      <button onClick={onPalette} className="shrink-0 rounded px-1.5 py-0.5 text-ink-3 hover:bg-well hover:text-ink">
        ⌘K
      </button>
    </div>
  )
}
