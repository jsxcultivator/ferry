import { useEffect, useRef } from 'react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { WebLinksAddon } from '@xterm/addon-web-links'
import { Unicode11Addon } from '@xterm/addon-unicode11'
import { terminalApi } from '@/lib/api'
import '@xterm/xterm/css/xterm.css'

export default function XTermView({ sessionId, fontSize }: { sessionId: string; fontSize: number }) {
  const containerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const el = containerRef.current
    if (!el) return

    const term = new Terminal({
      fontFamily: "'JetBrains Mono Variable', monospace",
      fontSize,
      cursorBlink: true,
      allowProposedApi: true,
      theme: document.documentElement.classList.contains('dark')
        ? { background: '#1B1B1B', foreground: '#EDEDED' }
        : { background: '#FFFFFF', foreground: '#161616' },
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.loadAddon(new WebLinksAddon())
    term.loadAddon(new Unicode11Addon())
    term.open(el)
    fit.fit()

    let ws: WebSocket | null = null
    let reconnectAttempt = 0
    let closedByUs = false

    function connect() {
      ws = new WebSocket(terminalApi.wsUrl(sessionId))
      ws.binaryType = 'arraybuffer'
      ws.onopen = () => {
        reconnectAttempt = 0
        ws?.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
      }
      ws.onmessage = (ev) => {
        if (typeof ev.data === 'string') {
          try {
            const msg = JSON.parse(ev.data)
            if (msg.type === 'exit') term.writeln(`\r\n[process exited with code ${msg.code}]`)
            if (msg.type === 'error') term.writeln(`\r\n[error: ${msg.message}]`)
          } catch {
            /* ignore */
          }
        } else {
          term.write(new Uint8Array(ev.data as ArrayBuffer))
        }
      }
      ws.onclose = (ev) => {
        if (closedByUs || ev.code === 4001) return
        const delay = Math.min(10000, 500 * 2 ** reconnectAttempt)
        reconnectAttempt++
        setTimeout(connect, delay)
      }
    }
    connect()

    const onData = term.onData((data) => {
      if (ws?.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(data))
    })

    const resizeObserver = new ResizeObserver(() => {
      fit.fit()
      if (ws?.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
      }
    })
    resizeObserver.observe(el)

    return () => {
      closedByUs = true
      onData.dispose()
      resizeObserver.disconnect()
      ws?.close()
      term.dispose()
    }
  }, [sessionId, fontSize])

  return <div ref={containerRef} className="h-full w-full p-1" />
}
