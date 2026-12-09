import { useEffect, useImperativeHandle, useRef, useState, forwardRef } from 'react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { WebLinksAddon } from '@xterm/addon-web-links'
import { Unicode11Addon } from '@xterm/addon-unicode11'
import { terminalApi } from '@/lib/api'
import { usePrefsStore } from '@/store/prefs'
import { type ConnStatus, useTerminalStore } from '@/store/terminal'
import { themeForMode } from './themes'
import { KeyStrip } from './KeyStrip'
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuSeparator, ContextMenuTrigger } from '@/components/ui/context-menu'
import '@xterm/xterm/css/xterm.css'

const MAX_RETRIES = 8
const BASE_DELAY = 500 // ms
const MAX_DELAY = 8000 // ms

export interface XTermViewHandle {
  focus: () => void
}

interface Props {
  sessionId: string
  fontSize: number
}

function useIsDark() {
  const theme = usePrefsStore((s) => s.theme)
  const [dark, setDark] = useState(() => document.documentElement.classList.contains('dark'))
  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const compute = () => setDark(document.documentElement.classList.contains('dark'))
    compute()
    mq.addEventListener('change', compute)
    return () => mq.removeEventListener('change', compute)
  }, [theme])
  return dark
}

function useIsTouch() {
  const [touch, setTouch] = useState(() => window.matchMedia('(pointer: coarse)').matches || window.innerWidth < 768)
  useEffect(() => {
    const mq = window.matchMedia('(pointer: coarse)')
    function onResize() {
      setTouch(mq.matches || window.innerWidth < 768)
    }
    onResize()
    window.addEventListener('resize', onResize)
    mq.addEventListener('change', onResize)
    return () => {
      window.removeEventListener('resize', onResize)
      mq.removeEventListener('change', onResize)
    }
  }, [])
  return touch
}

const XTermView = forwardRef<XTermViewHandle, Props>(function XTermView({ sessionId, fontSize }, ref) {
  const containerRef = useRef<HTMLDivElement>(null)
  const termRef = useRef<Terminal | null>(null)
  const appCursorRef = useRef(false)
  const isDark = useIsDark()
  const isTouch = useIsTouch()
  const setConnStatus = useTerminalStore((s) => s.setConnStatus)
  const restartTerminal = useTerminalStore((s) => s.restartTerminal)
  const closeTerminal = useTerminalStore((s) => s.closeTerminal)
  const [status, setStatus] = useState<ConnStatus>('connecting')
  const [exitCode, setExitCode] = useState<number | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const retryRef = useRef<() => void>(() => {})
  const statusRef = useRef<ConnStatus>('connecting')

  useImperativeHandle(ref, () => ({
    focus: () => termRef.current?.focus(),
  }))

  function report(s: ConnStatus) {
    statusRef.current = s
    setStatus(s)
    setConnStatus(sessionId, s)
  }

  // Live theme switching: recreate the colours object on xterm without a full remount.
  useEffect(() => {
    if (termRef.current) termRef.current.options.theme = themeForMode(isDark ? 'dark' : 'light')
  }, [isDark])

  useEffect(() => {
    const el = containerRef.current
    if (!el) return

    const term = new Terminal({
      fontFamily: "'JetBrains Mono Variable', monospace",
      fontSize,
      lineHeight: 1.2,
      cursorBlink: true,
      scrollback: 5000,
      allowProposedApi: true,
      theme: themeForMode(isDark ? 'dark' : 'light'),
    })
    termRef.current = term
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.loadAddon(
      new WebLinksAddon((_event, uri) => {
        window.open(uri, '_blank', 'noopener,noreferrer')
      }),
    )
    term.loadAddon(new Unicode11Addon())
    term.unicode.activeVersion = '11'
    term.open(el)
    fit.fit()

    // Track DECCKM (application cursor keys mode) so arrow-key encoding matches.
    const csiHandlerHigh = term.parser.registerCsiHandler({ final: 'h' }, (params) => {
      if (params[0] === 1) appCursorRef.current = true
      return false
    })
    const csiHandlerLow = term.parser.registerCsiHandler({ final: 'l' }, (params) => {
      if (params[0] === 1) appCursorRef.current = false
      return false
    })

    let ws: WebSocket | null = null
    let retryCount = 0
    let retryTimer: ReturnType<typeof setTimeout> | null = null
    let closedByUs = false
    let hasConnectedOnce = false
    let scrollbackCleared = false

    function scheduleRetry() {
      if (retryCount >= MAX_RETRIES) {
        report('failed')
        return
      }
      report('reconnecting')
      const delay = Math.min(MAX_DELAY, BASE_DELAY * 2 ** retryCount)
      retryCount++
      retryTimer = setTimeout(connect, delay)
    }

    function connect() {
      report(hasConnectedOnce ? 'reconnecting' : 'connecting')
      scrollbackCleared = false
      ws = new WebSocket(terminalApi.wsUrl(sessionId))
      ws.binaryType = 'arraybuffer'
      ws.onopen = () => {
        retryCount = 0
        report('connected')
        hasConnectedOnce = true
        ws?.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
      }
      ws.onmessage = (ev) => {
        if (typeof ev.data === 'string') {
          try {
            const msg = JSON.parse(ev.data) as { type: string; code?: number; message?: string }
            if (msg.type === 'exit') {
              setExitCode(msg.code ?? 0)
              term.writeln(`\r\n[Process exited with code ${msg.code ?? 0}]`)
              report('exited')
            } else if (msg.type === 'error') {
              setErrorMessage(msg.message ?? 'Unknown error')
              report('failed')
            }
          } catch {
            /* ignore malformed control frame */
          }
        } else {
          // Clear the buffer right before the very first batch of replayed
          // scrollback lands on a (re)connect, so we never show duplicates.
          if (!scrollbackCleared) {
            term.clear()
            term.reset()
            scrollbackCleared = true
          }
          term.write(new Uint8Array(ev.data as ArrayBuffer))
        }
      }
      ws.onclose = (ev) => {
        if (closedByUs) return
        if (ev.code === 4001) {
          report('replaced')
          return
        }
        if (statusRef.current === 'exited') return
        scheduleRetry()
      }
      ws.onerror = () => {
        /* onclose follows and drives retry/failed state */
      }
    }

    retryRef.current = () => {
      retryCount = 0
      connect()
    }

    connect()

    const onData = term.onData((data) => {
      if (ws?.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(data))
    })

    let lastCols = term.cols
    let lastRows = term.rows
    let debounceTimer: ReturnType<typeof setTimeout> | null = null
    const resizeObserver = new ResizeObserver(() => {
      if (debounceTimer) clearTimeout(debounceTimer)
      debounceTimer = setTimeout(() => {
        fit.fit()
        if (term.cols !== lastCols || term.rows !== lastRows) {
          lastCols = term.cols
          lastRows = term.rows
          if (ws?.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
          }
        }
      }, 50)
    })
    resizeObserver.observe(el)

    return () => {
      closedByUs = true
      if (retryTimer) clearTimeout(retryTimer)
      if (debounceTimer) clearTimeout(debounceTimer)
      onData.dispose()
      csiHandlerHigh.dispose()
      csiHandlerLow.dispose()
      resizeObserver.disconnect()
      ws?.close()
      term.dispose()
      termRef.current = null
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sessionId, fontSize])

  function sendKeyStripInput(data: string) {
    const term = termRef.current
    if (!term) return
    term.focus()
    term.input(data, false)
  }

  function overlay() {
    if (status === 'failed') {
      return (
        <OverlayCard
          title="Connection lost"
          body={errorMessage ?? 'The session is still running on the server for up to 30 minutes.'}
          actions={[{ label: 'Retry', onClick: () => retryRef.current() }]}
        />
      )
    }
    if (status === 'replaced') {
      return (
        <OverlayCard
          title="Session opened elsewhere"
          body="This session was opened in another window."
          actions={[{ label: 'Take over', onClick: () => retryRef.current() }]}
        />
      )
    }
    if (status === 'exited') {
      return (
        <OverlayCard
          title={`Process exited${exitCode !== null ? ` with code ${exitCode}` : ''}`}
          body="This terminal session has ended."
          actions={[
            { label: 'Restart', onClick: () => void restartTerminal(sessionId) },
            { label: 'Close', onClick: () => void closeTerminal(sessionId), secondary: true },
          ]}
        />
      )
    }
    if (status === 'disabled') {
      return <OverlayCard title="Terminal disabled" body="Your account does not have terminal access." actions={[]} />
    }
    if (status === 'gone') {
      return <OverlayCard title="Session gone" body="This terminal session no longer exists." actions={[]} />
    }
    return null
  }

  return (
    <div className="flex h-full flex-col">
      <ContextMenu>
        <ContextMenuTrigger asChild>
          <div className="relative min-h-0 flex-1">
            <div ref={containerRef} className="h-full w-full p-1" />
            {overlay()}
          </div>
        </ContextMenuTrigger>
        <ContextMenuContent>
          <ContextMenuItem onSelect={() => void copySelection(termRef.current)}>Copy</ContextMenuItem>
          <ContextMenuItem onSelect={() => void pasteClipboard(termRef.current)}>Paste</ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem onSelect={() => termRef.current?.selectAll()}>Select all</ContextMenuItem>
          <ContextMenuItem onSelect={() => termRef.current?.clear()}>Clear</ContextMenuItem>
        </ContextMenuContent>
      </ContextMenu>
      {isTouch && <KeyStrip onInput={sendKeyStripInput} appCursorMode={appCursorRef.current} />}
    </div>
  )
})

export default XTermView

async function copySelection(term: Terminal | null) {
  if (!term) return
  const sel = term.getSelection()
  if (sel) await navigator.clipboard.writeText(sel).catch(() => {})
}

async function pasteClipboard(term: Terminal | null) {
  if (!term) return
  try {
    const text = await navigator.clipboard.readText()
    if (text) term.paste(text)
  } catch {
    /* clipboard read denied; ignore */
  }
}

function OverlayCard({
  title,
  body,
  actions,
}: {
  title: string
  body: string
  actions: { label: string; onClick: () => void; secondary?: boolean }[]
}) {
  return (
    <div
      className="absolute inset-0 flex items-center justify-center bg-paper/85"
      style={{ animation: 'ferry-fade-in 140ms var(--ease-out)' }}
    >
      <div className="max-w-[320px] rounded-lg border border-rule bg-shelf p-4 text-center shadow-[var(--shadow-float)]">
        <div className="text-[13px] font-medium text-ink">{title}</div>
        <div className="mt-1.5 text-[12px] leading-relaxed text-ink-2">{body}</div>
        {actions.length > 0 && (
          <div className="mt-3 flex items-center justify-center gap-2">
            {actions.map((a) => (
              <button
                key={a.label}
                onClick={a.onClick}
                className={
                  a.secondary
                    ? 'rounded px-3 py-1 text-[12.5px] text-ink-2 hover:bg-well'
                    : 'rounded bg-signal px-3 py-1 text-[12.5px] text-on-ink hover:opacity-90'
                }
              >
                {a.label}
              </button>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
