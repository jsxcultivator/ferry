import { AlertCircle, Check, Loader2, Lock, RotateCcw } from 'lucide-react'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { LanguagePicker } from './LanguagePicker'
import type { LanguageInfo } from '@/lib/language'
import type { IndentInfo } from '@/lib/indentation'
import type { EolKind } from '@/lib/eol'
import { cn } from '@/lib/utils'

export type SaveState = 'saved' | 'unsaved' | 'saving' | 'error'

const ENCODING_LABEL: Record<string, string> = {
  'utf-8': 'UTF-8',
  'utf-8-bom': 'UTF-8 with BOM',
  'latin-1': 'Latin-1',
}

/**
 * 24px status strip along the bottom of the editor: cursor position,
 * indentation, EOL, encoding, language and save state. Allo 12px tabular.
 */
export function StatusStrip({
  line,
  column,
  selectionCount,
  indent,
  onConvertIndent,
  eol,
  onChangeEol,
  encoding,
  language,
  onChangeLanguage,
  saveState,
  onRetrySave,
  readOnly,
}: {
  line: number
  column: number
  selectionCount: number
  indent: IndentInfo
  onConvertIndent: (to: IndentInfo) => void
  eol: EolKind
  onChangeEol: (to: 'lf' | 'crlf') => void
  encoding: string
  language: LanguageInfo
  onChangeLanguage: (lang: LanguageInfo) => void
  saveState: SaveState
  onRetrySave: () => void
  readOnly: boolean
}) {
  return (
    <div className="flex h-6 shrink-0 items-center gap-3 border-t border-rule bg-shelf px-3 text-[12px] text-ink-2 font-mono-ferry [font-feature-settings:'tnum'_on]">
      <span>
        Ln {line}, Col {column}
        {selectionCount > 0 && ` (${selectionCount} selected)`}
      </span>

      {readOnly && (
        <span className="flex items-center gap-1 text-warn" title="This file can't be saved">
          <Lock size={11} /> Read-only
        </span>
      )}

      <div className="ml-auto flex items-center gap-3">
        <DropdownMenu>
          <DropdownMenuTrigger className="rounded px-1 py-0.5 hover:bg-well hover:text-ink">
            {indent.type === 'spaces' ? `Spaces: ${indent.size}` : `Tab size: ${indent.size}`}
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {[2, 4, 8].map((size) => (
              <DropdownMenuItem key={`sp-${size}`} onSelect={() => onConvertIndent({ type: 'spaces', size })}>
                {indent.type === 'spaces' && indent.size === size && <Check size={12} className="mr-1" />}
                Indent using spaces: {size}
              </DropdownMenuItem>
            ))}
            <DropdownMenuSeparator />
            {[2, 4, 8].map((size) => (
              <DropdownMenuItem key={`tb-${size}`} onSelect={() => onConvertIndent({ type: 'tabs', size })}>
                {indent.type === 'tabs' && indent.size === size && <Check size={12} className="mr-1" />}
                Indent using tabs: {size}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>

        <DropdownMenu>
          <DropdownMenuTrigger className="rounded px-1 py-0.5 hover:bg-well hover:text-ink">
            {eol === 'mixed' ? 'Mixed' : eol.toUpperCase()}
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => onChangeEol('lf')}>
              {eol === 'lf' && <Check size={12} className="mr-1" />}
              LF (Unix)
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onChangeEol('crlf')}>
              {eol === 'crlf' && <Check size={12} className="mr-1" />}
              CRLF (Windows)
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>

        <span>{ENCODING_LABEL[encoding] ?? encoding}</span>

        <LanguagePicker value={language} onChange={onChangeLanguage} />

        <SaveIndicator state={saveState} onRetry={onRetrySave} />
      </div>
    </div>
  )
}

function SaveIndicator({ state, onRetry }: { state: SaveState; onRetry: () => void }) {
  if (state === 'saving') {
    return (
      <span className="flex items-center gap-1 text-ink-2">
        <Loader2 size={11} className="animate-spin" /> Saving…
      </span>
    )
  }
  if (state === 'error') {
    return (
      <button onClick={onRetry} className="flex items-center gap-1 text-danger hover:underline">
        <AlertCircle size={11} /> Save failed · Retry
      </button>
    )
  }
  if (state === 'unsaved') {
    return (
      <span className="flex items-center gap-1 text-warn">
        <RotateCcw size={11} className="rotate-0" /> Unsaved
      </span>
    )
  }
  return (
    <span className={cn('flex items-center gap-1 text-ok')}>
      <Check size={11} /> Saved
    </span>
  )
}
