import { useState } from 'react'

/**
 * Pure key-encoding helpers for the mobile key strip. Kept side-effect free
 * so they're independently unit-testable (see KeyStrip.test.ts).
 */

/** Ctrl+<letter> -> the corresponding C0 control byte, e.g. Ctrl+C -> \x03. */
export function ctrlEncode(char: string): string {
  const c = char.length === 1 ? char.toUpperCase().charCodeAt(0) : -1
  // Ctrl+A..Z -> 0x01..0x1a ; Ctrl+[ \ ] ^ _ -> 0x1b..0x1f ; Ctrl+? -> 0x7f
  if (c >= 64 && c <= 95) return String.fromCharCode(c - 64)
  if (char === '?') return '\x7f'
  if (char === '@') return '\x00'
  return char
}

/** Alt/Meta+<key> -> ESC-prefixed sequence (standard xterm "meta sends escape"). */
export function altEncode(char: string): string {
  return `\x1b${char}`
}

export type ArrowDir = 'up' | 'down' | 'left' | 'right'

const ARROW_FINAL: Record<ArrowDir, string> = { up: 'A', down: 'B', right: 'C', left: 'D' }

/** Arrow key escape sequence. appCursorMode uses SS3 (\x1bO) instead of CSI (\x1b[). */
export function arrowEncode(dir: ArrowDir, appCursorMode = false): string {
  const prefix = appCursorMode ? '\x1bO' : '\x1b['
  return `${prefix}${ARROW_FINAL[dir]}`
}

export const KEY_ESC = '\x1b'
export const KEY_TAB = '\t'
export const KEY_HOME = '\x1b[H'
export const KEY_END = '\x1b[F'

export interface KeyStripProps {
  onInput: (data: string) => void
  appCursorMode?: boolean
  className?: string
}

/**
 * Touch/coarse-pointer key strip: Esc, Tab, sticky Ctrl/Alt modifiers, arrows,
 * and a few shell-friendly punctuation keys. Rendered only by the parent when
 * the viewport is touch/coarse or narrow (see XTermView's media check).
 */
export function KeyStrip({ onInput, appCursorMode = false, className }: KeyStripProps) {
  const [ctrlSticky, setCtrlSticky] = useState(false)
  const [altSticky, setAltSticky] = useState(false)

  function send(data: string) {
    onInput(data)
  }

  function sendChar(char: string) {
    if (ctrlSticky) {
      send(ctrlEncode(char))
      setCtrlSticky(false)
      return
    }
    if (altSticky) {
      send(altEncode(char))
      setAltSticky(false)
      return
    }
    send(char)
  }

  function keyBtn(label: string, onPress: () => void, opts?: { active?: boolean; wide?: boolean }) {
    return (
      <button
        type="button"
        aria-pressed={opts?.active}
        onPointerDown={(e) => {
          e.preventDefault()
          onPress()
        }}
        className={[
          'flex h-11 shrink-0 items-center justify-center rounded-md border border-rule text-[12.5px] font-mono-ferry select-none',
          opts?.wide ? 'min-w-14 px-3' : 'min-w-11 px-2',
          opts?.active ? 'bg-signal text-on-ink border-signal' : 'bg-shelf text-ink active:bg-well',
        ].join(' ')}
      >
        {label}
      </button>
    )
  }

  return (
    <div
      className={['flex h-12 w-full items-center gap-1.5 overflow-x-auto border-t border-rule bg-shelf px-1.5', className]
        .filter(Boolean)
        .join(' ')}
      role="toolbar"
      aria-label="Terminal key strip"
    >
      {keyBtn('Esc', () => send(KEY_ESC))}
      {keyBtn('Tab', () => send(KEY_TAB))}
      {keyBtn('Ctrl', () => setCtrlSticky((v) => !v), { active: ctrlSticky, wide: true })}
      {keyBtn('Alt', () => setAltSticky((v) => !v), { active: altSticky, wide: true })}
      {keyBtn('←', () => send(arrowEncode('left', appCursorMode)))}
      {keyBtn('↑', () => send(arrowEncode('up', appCursorMode)))}
      {keyBtn('↓', () => send(arrowEncode('down', appCursorMode)))}
      {keyBtn('→', () => send(arrowEncode('right', appCursorMode)))}
      {keyBtn('Home', () => send(KEY_HOME))}
      {keyBtn('End', () => send(KEY_END))}
      {keyBtn('|', () => sendChar('|'))}
      {keyBtn('~', () => sendChar('~'))}
      {keyBtn('/', () => sendChar('/'))}
      {keyBtn('-', () => sendChar('-'))}
    </div>
  )
}
