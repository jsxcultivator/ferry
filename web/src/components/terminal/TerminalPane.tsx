import { Suspense, lazy, useEffect, useState } from 'react'
import { terminalApi, type TerminalSession } from '@/lib/api'
import { usePrefsStore } from '@/store/prefs'
import { cn } from '@/lib/utils'

const XTermView = lazy(() => import('./XTermView'))

export function TerminalPane() {
  const [sessions, setSessions] = useState<TerminalSession[]>([])
  const [activeId, setActiveId] = useState<string | null>(null)
  const [shells, setShells] = useState<string[]>([])
  const fontSize = usePrefsStore((s) => s.terminal.fontSize)

  useEffect(() => {
    void (async () => {
      try {
        const [list, shellRes] = await Promise.all([terminalApi.list(), terminalApi.shells()])
        setSessions(list.sessions)
        setShells(shellRes.shells)
        if (list.sessions.length) setActiveId(list.sessions[0].id)
      } catch {
        /* terminal may be disabled */
      }
    })()
  }, [])

  async function newTerminal(shell?: string) {
    const session = await terminalApi.create({ shell, cols: 80, rows: 24 })
    setSessions((s) => [...s, session])
    setActiveId(session.id)
  }

  async function closeTerminal(id: string) {
    await terminalApi.close(id).catch(() => {})
    setSessions((s) => s.filter((x) => x.id !== id))
    setActiveId((cur) => (cur === id ? sessions.find((s) => s.id !== id)?.id ?? null : cur))
  }

  return (
    <div className="flex h-full flex-col bg-paper">
      <div className="flex h-7 items-center gap-1 border-b border-rule bg-shelf px-2 text-[12px]">
        {sessions.map((s) => (
          <div
            key={s.id}
            className={cn(
              'flex items-center gap-1 rounded px-2 py-0.5 cursor-pointer',
              activeId === s.id ? 'bg-paper text-ink' : 'text-ink-2 hover:bg-well',
            )}
            onClick={() => setActiveId(s.id)}
          >
            <span className={cn('h-1.5 w-1.5 rounded-full', s.exited ? 'bg-ink-3' : 'bg-ok')} />
            {s.title || s.shell}
            <button onClick={(e) => { e.stopPropagation(); void closeTerminal(s.id) }} className="ml-1 text-ink-3 hover:text-ink">×</button>
          </div>
        ))}
        <button onClick={() => void newTerminal()} className="rounded px-2 py-0.5 text-ink-2 hover:bg-well">+</button>
        {shells.length > 1 && (
          <select
            className="ml-1 h-5 rounded border border-rule bg-paper text-[11px]"
            onChange={(e) => void newTerminal(e.target.value)}
            value=""
          >
            <option value="" disabled>shell…</option>
            {shells.map((sh) => (
              <option key={sh} value={sh}>{sh}</option>
            ))}
          </select>
        )}
      </div>
      <div className="relative flex-1">
        {sessions.map((s) => (
          <div key={s.id} className={cn('absolute inset-0', activeId === s.id ? 'block' : 'hidden')}>
            <Suspense fallback={<div className="p-3 text-[12px] text-ink-3">Loading terminal…</div>}>
              <XTermView sessionId={s.id} fontSize={fontSize} />
            </Suspense>
          </div>
        ))}
        {sessions.length === 0 && (
          <div className="flex h-full items-center justify-center text-[12.5px] text-ink-3">
            No terminals yet. Press + to start one.
          </div>
        )}
      </div>
    </div>
  )
}
