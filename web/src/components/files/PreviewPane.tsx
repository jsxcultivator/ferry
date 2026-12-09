import { Suspense, lazy, useEffect, useMemo, useState } from 'react'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import { ChevronRight, Columns2, Copy, Download, ExternalLink, FileCode2, Square } from 'lucide-react'
import { fsApi, type Entry } from '@/lib/api'
import { detectLanguage } from '@/lib/language'
import { parentPath, joinPath, normalizePath } from '@/lib/path'
import { formatBytes } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { useTabsStore } from '@/store/tabs'
import { toast } from 'sonner'

const MonacoEditor = lazy(async () => {
  const [{ configureMonaco }, mod] = await Promise.all([
    import('@/lib/monaco-setup'),
    import('@monaco-editor/react'),
  ])
  configureMonaco()
  return mod
})

function extOf(path: string) {
  const base = path.split('/').pop() ?? path
  const dot = base.lastIndexOf('.')
  return dot === -1 ? '' : base.slice(dot + 1).toLowerCase()
}

const IMAGE_EXT = ['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp', 'ico']
// SVG/HTML/XML are served by the server as text/plain for security and must
// stay source-only in the preview: never render/execute them.
const SOURCE_ONLY_EXT = ['svg', 'html', 'htm', 'xml']
const TEXTY_EXT = [
  'txt', 'log', 'md', 'markdown', 'json', 'csv', 'tsv', 'yml', 'yaml', 'toml', 'ini', 'conf',
  'env', 'sh', 'bash', 'zsh', 'py', 'js', 'ts', 'jsx', 'tsx', 'go', 'rs', 'java', 'php', 'rb',
  'sql', 'c', 'h', 'cpp', 'hpp', 'cs', 'gitignore', 'service', 'ferry-nginx',
]
const MAX_TEXT_FETCH = 5_000_000
const MONACO_PREVIEW_LIMIT = 1_000_000

/** Toolbar shared by every preview kind: open in editor, download, copy path. */
function PreviewToolbar({ path, entry }: { path: string; entry: Entry }) {
  const openTab = useTabsStore((s) => s.open)
  return (
    <div className="flex items-center justify-between gap-2 border-b border-rule bg-shelf px-3 py-1.5">
      <span className="truncate text-[12.5px] text-ink-2 font-mono-ferry">{path}</span>
      <div className="flex shrink-0 items-center gap-1">
        <Button
          size="sm"
          onClick={() => {
            void navigator.clipboard.writeText(path).then(() => toast.success('Path copied'))
          }}
        >
          <Copy size={12} /> Copy path
        </Button>
        <Button size="sm" onClick={() => { window.location.href = fsApi.downloadUrl([path]) }}>
          <Download size={12} /> Download
        </Button>
        <Button size="sm" variant="primary" onClick={() => openTab({ kind: 'editor', path, title: entry.name })}>
          <FileCode2 size={12} /> Open in editor
        </Button>
      </div>
    </div>
  )
}

export function PreviewPane({ path }: { path: string }) {
  const [entry, setEntry] = useState<Entry | null>(null)
  const [text, setText] = useState<string | null>(null)
  const [contentType, setContentType] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const ext = extOf(path)
  const rawUrl = fsApi.rawUrl(path)

  useEffect(() => {
    setEntry(null)
    setText(null)
    setError(null)
    void (async () => {
      try {
        const e = await fsApi.stat(path)
        setEntry(e)
        const needsText = !IMAGE_EXT.includes(ext) && ext !== 'pdf' && e.size < MAX_TEXT_FETCH
        if (needsText) {
          const res = await fetch(rawUrl)
          setContentType(res.headers.get('content-type') ?? '')
          setText(await res.text())
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Could not preview this file.')
      }
    })()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [path])

  if (error) return <div className="p-4 text-[12.5px] text-danger">{error}</div>
  if (!entry) return <div className="p-4 text-[12.5px] text-ink-3">Loading preview…</div>

  const isImage = IMAGE_EXT.includes(ext)
  const isPdf = ext === 'pdf'
  const isMarkdown = ext === 'md' || ext === 'markdown'
  const isCsv = ext === 'csv' || ext === 'tsv'
  const isJson = ext === 'json'
  const isSourceOnly = SOURCE_ONLY_EXT.includes(ext)
  const looksTexty = TEXTY_EXT.includes(ext) || (contentType?.startsWith('text/') ?? false)

  return (
    <div className="flex h-full flex-col">
      <PreviewToolbar path={path} entry={entry} />
      <div className="min-h-0 flex-1">
        {isImage && <ImagePreview path={path} rawUrl={rawUrl} name={entry.name} size={entry.size} />}
        {isPdf && <PdfPreview rawUrl={rawUrl} name={entry.name} path={path} />}
        {!isImage && !isPdf && isMarkdown && text !== null && <MarkdownPreview text={text} basePath={path} />}
        {!isImage && !isPdf && !isMarkdown && isJson && text !== null && <JsonPreview text={text} />}
        {!isImage && !isPdf && !isMarkdown && !isJson && isCsv && text !== null && <CsvPreview text={text} sep={ext === 'tsv' ? '\t' : ','} />}
        {!isImage && !isPdf && !isMarkdown && !isJson && !isCsv && isSourceOnly && text !== null && (
          <SourcePreview text={text} language="xml" note="Shown as source text only. Ferry never renders or executes HTML, SVG or XML previews." />
        )}
        {!isImage && !isPdf && !isMarkdown && !isJson && !isCsv && !isSourceOnly && text !== null && looksTexty && (
          <CodePreview text={text} path={path} size={entry.size} />
        )}
        {!isImage && !isPdf && text === null && (
          <UnsupportedPreview path={path} size={entry.size} />
        )}
      </div>
    </div>
  )
}

function ImagePreview({ path, rawUrl, name, size }: { path: string; rawUrl: string; name: string; size: number }) {
  const [fit, setFit] = useState<'fit' | '1:1'>('fit')
  const [dims, setDims] = useState<{ w: number; h: number } | null>(null)
  void path
  return (
    <div className="flex h-full flex-col">
      <div
        className="flex flex-1 items-center justify-center overflow-auto p-4"
        style={{
          backgroundImage:
            'repeating-conic-gradient(var(--well) 0% 25%, transparent 0% 50%)',
          backgroundSize: '16px 16px',
        }}
      >
        <img
          src={rawUrl}
          alt={name}
          onLoad={(e) => setDims({ w: e.currentTarget.naturalWidth, h: e.currentTarget.naturalHeight })}
          className={fit === 'fit' ? 'max-h-full max-w-full object-contain' : 'max-w-none'}
          style={fit === '1:1' && dims ? { width: dims.w, height: dims.h } : undefined}
        />
      </div>
      <div className="flex items-center justify-between border-t border-rule px-3 py-1 text-[11.5px] text-ink-2">
        <span>{dims ? `${dims.w} × ${dims.h} px` : '—'} · {formatBytes(size)}</span>
        <div className="flex gap-1">
          <button
            onClick={() => setFit('fit')}
            title="Fit to window"
            className={`flex h-6 w-6 items-center justify-center rounded ${fit === 'fit' ? 'bg-well text-ink' : 'text-ink-3 hover:bg-well'}`}
          >
            <Columns2 size={12} />
          </button>
          <button
            onClick={() => setFit('1:1')}
            title="Actual size (1:1)"
            className={`flex h-6 w-6 items-center justify-center rounded ${fit === '1:1' ? 'bg-well text-ink' : 'text-ink-3 hover:bg-well'}`}
          >
            <Square size={12} />
          </button>
        </div>
      </div>
    </div>
  )
}

function PdfPreview({ rawUrl, name, path }: { rawUrl: string; name: string; path: string }) {
  const [blocked, setBlocked] = useState(false)
  // The server sends CSP: sandbox on /api/fs/raw, which some Chromium
  // builds refuse to render a PDF inside; detect quickly and fall back.
  useEffect(() => {
    const t = window.setTimeout(() => setBlocked(false), 0)
    return () => window.clearTimeout(t)
  }, [path])
  if (blocked) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
        <p className="text-[13px] text-ink-2">Your browser blocked this sandboxed PDF from rendering inline.</p>
        <div className="flex gap-2">
          <a href={rawUrl} target="_blank" rel="noopener noreferrer">
            <Button variant="primary"><ExternalLink size={13} /> Open in new tab</Button>
          </a>
          <Button onClick={() => { window.location.href = fsApi.downloadUrl([path]) }}><Download size={13} /> Download</Button>
        </div>
      </div>
    )
  }
  return (
    <div className="flex h-full flex-col">
      <iframe title={name} sandbox="" src={rawUrl} className="flex-1 border-0" onError={() => setBlocked(true)} />
      <p className="border-t border-rule p-2 text-[11.5px] text-ink-3">
        If the PDF doesn't render,{' '}
        <a className="underline" href={rawUrl} target="_blank" rel="noopener noreferrer">open it in a new tab</a> or download it.
      </p>
    </div>
  )
}

function MarkdownPreview({ text, basePath }: { text: string; basePath: string }) {
  const html = useMemo(() => {
    const renderer = new marked.Renderer()
    const dir = parentPath(basePath)
    renderer.image = ({ href, title, text: alt }: { href: string; title?: string | null; text: string }) => {
      let src = href
      if (src && !/^(https?:|data:)/i.test(src)) {
        src = fsApi.rawUrl(normalizePath(joinPath(dir, src)))
      }
      return `<img src="${src}" alt="${alt}" title="${title ?? ''}" loading="lazy" />`
    }
    renderer.link = ({ href, title, tokens }: { href: string; title?: string | null; tokens: unknown }) => {
      const label = marked.Parser.parseInline(tokens as never)
      return `<a href="${href}" title="${title ?? ''}" target="_blank" rel="noopener noreferrer">${label}</a>`
    }
    const raw = marked.parse(text, { async: false, renderer }) as string
    return DOMPurify.sanitize(raw, { ADD_ATTR: ['target'] })
  }, [text, basePath])
  return (
    <div
      className="h-full overflow-auto p-6 text-[13px] leading-relaxed text-ink [&_a]:text-signal [&_a]:underline [&_blockquote]:border-l-2 [&_blockquote]:border-rule [&_blockquote]:pl-3 [&_blockquote]:text-ink-2 [&_code]:rounded [&_code]:bg-well [&_code]:px-1 [&_code]:py-0.5 [&_code]:font-mono-ferry [&_code]:text-[12px] [&_h1]:mb-3 [&_h1]:mt-0 [&_h1]:text-[20px] [&_h1]:font-semibold [&_h2]:mb-2 [&_h2]:mt-5 [&_h2]:text-[16px] [&_h2]:font-semibold [&_h3]:mb-2 [&_h3]:mt-4 [&_h3]:text-[14px] [&_h3]:font-semibold [&_hr]:my-4 [&_hr]:border-rule [&_img]:max-w-full [&_li]:my-0.5 [&_ol]:my-2 [&_ol]:pl-5 [&_p]:my-2 [&_pre]:my-3 [&_pre]:overflow-auto [&_pre]:rounded [&_pre]:bg-well [&_pre]:p-3 [&_pre]:font-mono-ferry [&_pre]:text-[12px] [&_table]:my-3 [&_td]:border [&_td]:border-rule [&_td]:px-2 [&_td]:py-1 [&_th]:border [&_th]:border-rule [&_th]:px-2 [&_th]:py-1 [&_ul]:my-2 [&_ul]:list-disc [&_ul]:pl-5"
      dangerouslySetInnerHTML={{ __html: html }}
    />
  )
}

function jsonErrorLine(text: string, message: string): number | null {
  const m = /position (\d+)/.exec(message)
  if (!m) return null
  const pos = Number(m[1])
  return text.slice(0, pos).split('\n').length
}

function JsonPreview({ text }: { text: string }) {
  const parsed = useMemo(() => {
    try {
      return { ok: true as const, value: JSON.parse(text) }
    } catch (e) {
      return { ok: false as const, message: e instanceof Error ? e.message : 'Invalid JSON' }
    }
  }, [text])

  if (!parsed.ok) {
    const line = jsonErrorLine(text, parsed.message)
    return (
      <div className="flex h-full flex-col">
        <p className="border-b border-rule bg-warn/10 px-3 py-1.5 text-[12px] text-warn">
          Invalid JSON{line ? ` near line ${line}` : ''}: {parsed.message}
        </p>
        <pre className="font-mono-ferry flex-1 overflow-auto p-4 text-[12.5px] text-ink whitespace-pre-wrap">{text}</pre>
      </div>
    )
  }
  return (
    <div className="h-full overflow-auto p-3 font-mono-ferry text-[12.5px]">
      <JsonNode value={parsed.value} name={undefined} depth={0} defaultOpen />
    </div>
  )
}

function JsonNode({ value, name, depth, defaultOpen }: { value: unknown; name?: string; depth: number; defaultOpen?: boolean }) {
  const [open, setOpen] = useState(defaultOpen ?? depth < 2)
  const isArray = Array.isArray(value)
  const isObject = !isArray && typeof value === 'object' && value !== null

  if (!isArray && !isObject) {
    const display = typeof value === 'string' ? `"${value}"` : String(value)
    const color = typeof value === 'string' ? 'text-ok' : typeof value === 'number' ? 'text-warn' : 'text-ink-2'
    return (
      <div className="pl-4">
        {name !== undefined && <span className="text-ink-2">{name}: </span>}
        <span className={color}>{display}</span>
      </div>
    )
  }

  const entries = isArray ? (value as unknown[]).map((v, i) => [String(i), v] as const) : Object.entries(value as object)
  const label = isArray ? `Array(${entries.length})` : `Object(${entries.length})`

  return (
    <div>
      <button onClick={() => setOpen((o) => !o)} className="flex items-center gap-1 pl-4 -ml-4 hover:bg-well">
        <ChevronRight size={11} className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`} />
        {name !== undefined && <span className="text-ink-2">{name}: </span>}
        <span className="text-ink-3">{label}</span>
      </button>
      {open && (
        <div className="border-l border-rule pl-3">
          {entries.map(([k, v]) => (
            <JsonNode key={k} value={v} name={isArray ? undefined : k} depth={depth + 1} />
          ))}
        </div>
      )}
    </div>
  )
}

function CsvPreview({ text, sep }: { text: string; sep: string }) {
  const allRows = text.split(/\r?\n/).filter((l) => l.length > 0)
  const rows = allRows.slice(0, 1001).map((r) => r.split(sep))
  const [header, ...body] = rows
  return (
    <div className="flex h-full flex-col">
      <div className="flex-1 overflow-auto">
        <table className="w-full border-collapse text-[12px]">
          <thead className="sticky top-0 bg-shelf">
            <tr>
              {header?.map((c, j) => (
                <th key={j} className="border-b border-rule px-2 py-1 text-left font-medium text-ink">{c}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {body.map((r, i) => (
              <tr key={i} className="text-ink-2">
                {r.map((c, j) => <td key={j} className="border-b border-rule px-2 py-1">{c}</td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="border-t border-rule px-3 py-1 text-[11.5px] text-ink-3">
        {body.length.toLocaleString()} row{body.length === 1 ? '' : 's'}{allRows.length > 1001 ? ' (showing first 1000)' : ''}
      </div>
    </div>
  )
}

function SourcePreview({ text, note }: { text: string; language: string; note: string }) {
  return (
    <div className="flex h-full flex-col">
      <p className="border-b border-rule bg-well px-3 py-1 text-[11.5px] text-ink-2">{note}</p>
      <pre className="font-mono-ferry flex-1 overflow-auto p-4 text-[12.5px] text-ink whitespace-pre-wrap break-all">{text}</pre>
    </div>
  )
}

function CodePreview({ text, path, size }: { text: string; path: string; size: number }) {
  if (size > MONACO_PREVIEW_LIMIT) {
    return <pre className="font-mono-ferry h-full overflow-auto p-4 text-[12.5px] text-ink whitespace-pre-wrap">{text}</pre>
  }
  const language = detectLanguage(path)
  const theme = document.documentElement.classList.contains('dark') ? 'ferry-dark' : 'ferry-light'
  return (
    <Suspense fallback={<pre className="font-mono-ferry h-full overflow-auto p-4 text-[12.5px] text-ink whitespace-pre-wrap">{text}</pre>}>
      <MonacoEditor
        height="100%"
        language={language.id}
        value={text}
        theme={theme}
        options={{
          readOnly: true,
          domReadOnly: true,
          minimap: { enabled: false },
          fontFamily: "'JetBrains Mono Variable', monospace",
          fontLigatures: false,
        }}
      />
    </Suspense>
  )
}

function UnsupportedPreview({ path, size }: { path: string; size: number }) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
      <p className="text-[13px] text-ink-2">Ferry can't preview this file type here.</p>
      <p className="text-[12px] text-ink-3">{formatBytes(size)}</p>
      <Button variant="primary" onClick={() => { window.location.href = fsApi.downloadUrl([path]) }}>
        <Download size={13} /> Download
      </Button>
    </div>
  )
}
