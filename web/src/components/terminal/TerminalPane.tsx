import { Suspense, lazy, useEffect, useRef, useState } from 'react'
import { Plus, X, Maximize2, Minimize2, ChevronDown, PanelBottomClose, Trash2 } from 'lucide-react'
import { usePrefsStore } from '@/store/prefs'
import { useUiStore } from '@/store/ui'
import { useTerminalStore, type ConnStatus, type TerminalTab } from '@/store/terminal'
import { cn } from '@/lib/utils'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import type { XTermViewHandle } from './XTermView'

const XTermView = lazy(() => import('./XTermView'))

function statusColor(status: ConnStatus | undefined): string {
  switch (status) {
    case 'connected':
      return 'bg-ok'
    case 'connecting':
    case 'reconnecting':
      return 'bg-warn'
    case 'failed':
    case 'replaced':
    case 'gone':
    case 'disabled':
      return 'bg-danger'
    case 'exited':
      return 'bg-ink-3'
    default:
      return 'bg-ink-3'
  }
}

export function TerminalPane() {
  const tabs = useTerminalStore((s) => s.tabs)
  const activeId = useTerminalStore((s) => s.activeId)
  const shells = useTerminalStore((s) => s.shells)
  const defaultShell = useTerminalStore((s) => s.defaultShell)
  const disabled = useTerminalStore((s) => s.disabled)
  const loaded = useTerminalStore((s) => s.loaded)
  const connStatus = useTerminalStore((s) => s.connStatus)
  const init = useTerminalStore((s) => s.init)
  const newTerminal = useTerminalStore((s) => s.newTerminal)
  const closeTerminal = useTerminalStore((s) => s.closeTerminal)
  const closeAll = useTerminalStore((s) => s.closeAll)
  const renameTab = useTerminalStore((s) => s.renameTab)
  const setActive = useTerminalStore((s) => s.setActive)
  const fontSize = usePrefsStore((s) => s.terminal.fontSize)
  const setTerminalOpen = useUiStore((s) => s.setTerminalOpen)

  const [maximized, setMaximized] = useState(false)
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [confirmCloseAll, setConfirmCloseAll] = useState(false)
  const activeRef = useRef<XTermViewHandle>(null)

  useEffect(() => {
    void init()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key === '`') {
        e.preventDefault()
        setTerminalOpen(true)
        setTimeout(() => activeRef.current?.focus(), 0)
      }
      if ((e.ctrlKey || e.metaKey) && e.shiftKey && (e.key === 'W' || e.key === 'w')) {
        if (activeId) {
          e.preventDefault()
          void closeTerminal(activeId)
        }
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [activeId, closeTerminal, setTerminalOpen])

  function startRename(tab: TerminalTab) {
    setRenamingId(tab.id)
    setRenameValue(tab.title)
  }

  function commitRename() {
    if (renamingId) renameTab(renamingId, renameValue.trim())
    setRenamingId(null)
  }

  if (loaded && disabled) {
    return (
      <div className="flex h-full items-center justify-center bg-paper text-[12.5px] text-ink-3">
        Terminal access is disabled for this account.
      </div>
    )
  }

  return (
    <div
      className={cn('flex h-full flex-col bg-paper', maximized && 'fixed inset-0 z-40')}
      style={{ animation: maximized ? 'ferry-fade-in 140ms var(--ease-out)' : undefined }}
    >
      <div className="flex h-7 shrink-0 items-center gap-1 border-b border-rule bg-shelf px-2 text-[12px]" role="tablist">
        <div className="flex flex-1 items-center gap-1 overflow-x-auto">
          {tabs.map((t) => (
            <div
              key={t.id}
              role="tab"
              aria-selected={activeId === t.id}
              className={cn(
                'group flex shrink-0 items-center gap-1 rounded px-2 py-0.5 cursor-pointer',
                activeId === t.id ? 'bg-paper text-ink' : 'text-ink-2 hover:bg-well',
              )}
              onClick={() => setActive(t.id)}
              onDoubleClick={() => startRename(t)}
              title={t.cwdLabel}
            >
              <span className={cn('h-1.5 w-1.5 shrink-0 rounded-full', statusColor(connStatus[t.id]))} />
              {renamingId === t.id ? (
                <input
                  autoFocus
                  value={renameValue}
                  onChange={(e) => setRenameValue(e.target.value)}
                  onBlur={commitRename}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') commitRename()
                    if (e.key === 'Escape') setRenamingId(null)
                  }}
                  onClick={(e) => e.stopPropagation()}
                  className="w-20 rounded border border-rule bg-paper px-1 text-[12px] text-ink outline-none"
                />
              ) : (
                <span className="max-w-[140px] truncate">{t.title}</span>
              )}
              <button
                aria-label={`Close ${t.title}`}
                onClick={(e) => {
                  e.stopPropagation()
                  void closeTerminal(t.id)
                }}
                className="ml-0.5 shrink-0 rounded text-ink-3 opacity-0 hover:bg-rule hover:text-ink group-hover:opacity-100"
              >
                <X size={12} />
              </button>
            </div>
          ))}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button className="flex items-center rounded px-1.5 py-0.5 text-ink-2 hover:bg-well" aria-label="New terminal">
                <Plus size={13} />
                {shells.length > 1 && <ChevronDown size={11} className="ml-0.5" />}
              </button>
            </DropdownMenuTrigger>
            {shells.length > 1 && (
              <DropdownMenuContent>
                {shells.map((sh) => (
                  <DropdownMenuItem key={sh} onSelect={() => void newTerminal({ shell: sh })}>
                    {sh === defaultShell ? `${sh} (default)` : sh}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            )}
          </DropdownMenu>
        </div>
        <div className="flex shrink-0 items-center gap-0.5">
          <button
            title="Close all"
            aria-label="Close all terminals"
            onClick={() => tabs.length > 0 && setConfirmCloseAll(true)}
            className="rounded p-1 text-ink-3 hover:bg-well hover:text-ink disabled:opacity-40"
            disabled={tabs.length === 0}
          >
            <Trash2 size={13} />
          </button>
          <button
            title={maximized ? 'Restore' : 'Maximize'}
            aria-label={maximized ? 'Restore terminal panel' : 'Maximize terminal panel'}
            onClick={() => setMaximized((v) => !v)}
            className="rounded p-1 text-ink-3 hover:bg-well hover:text-ink"
          >
            {maximized ? <Minimize2 size={13} /> : <Maximize2 size={13} />}
          </button>
          <button
            title="Collapse panel"
            aria-label="Collapse terminal panel"
            onClick={() => {
              setMaximized(false)
              setTerminalOpen(false)
            }}
            className="rounded p-1 text-ink-3 hover:bg-well hover:text-ink"
          >
            <PanelBottomClose size={13} />
          </button>
        </div>
      </div>
      <div className="relative min-h-0 flex-1">
        {tabs.map((t) => (
          <div key={t.id} className={cn('absolute inset-0', activeId === t.id ? 'block' : 'hidden')}>
            <Suspense fallback={<div className="p-3 text-[12px] text-ink-3">Loading terminal…</div>}>
              <XTermView ref={activeId === t.id ? activeRef : undefined} sessionId={t.id} fontSize={fontSize} />
            </Suspense>
          </div>
        ))}
        {tabs.length === 0 && (
          <div className="flex h-full flex-col items-center justify-center gap-2 text-[12.5px] text-ink-3">
            <span>No terminals yet.</span>
            <button
              onClick={() => void newTerminal()}
              className="rounded border border-rule bg-shelf px-3 py-1 text-ink-2 hover:bg-well"
            >
              Start a terminal
            </button>
          </div>
        )}
      </div>
      {confirmCloseAll && (
        <Dialog open onOpenChange={(o) => !o && setConfirmCloseAll(false)}>
          <DialogContent
            title="Close all terminals?"
            description={`This ends ${tabs.length} terminal session${tabs.length === 1 ? '' : 's'} on the server.`}
          >
            <div className="flex items-center justify-end gap-2">
              <button
                onClick={() => setConfirmCloseAll(false)}
                className="rounded px-3 py-1.5 text-[12.5px] text-ink-2 hover:bg-well"
              >
                Cancel
              </button>
              <button
                onClick={() => {
                  setConfirmCloseAll(false)
                  void closeAll()
                }}
                className="rounded bg-danger px-3 py-1.5 text-[12.5px] text-on-ink hover:opacity-90"
              >
                Close all
              </button>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </div>
  )
}
