import { useEffect, useState } from 'react'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import { fsApi, type Entry } from '@/lib/api'
import { Button } from '@/components/ui/button'

function extOf(path: string) {
  return path.split('.').pop()?.toLowerCase() ?? ''
}

export function PreviewPane({ path }: { path: string }) {
  const [entry, setEntry] = useState<Entry | null>(null)
  const [text, setText] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const ext = extOf(path)
  const rawUrl = fsApi.rawUrl(path)

  useEffect(() => {
    void (async () => {
      try {
        const e = await fsApi.stat(path)
        setEntry(e)
        if (['md', 'markdown', 'txt', 'json', 'csv', 'log'].includes(ext) && e.size < 2_000_000) {
          const res = await fetch(rawUrl)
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

  const isImage = ['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp', 'ico'].includes(ext)
  const isPdf = ext === 'pdf'
  const isMarkdown = ext === 'md' || ext === 'markdown'
  const isCsv = ext === 'csv'
  const isJson = ext === 'json'

  if (isImage) {
    return <div className="flex h-full items-center justify-center bg-shelf p-4"><img src={rawUrl} alt={entry.name} className="max-h-full max-w-full" /></div>
  }
  if (isPdf) {
    return (
      <div className="flex h-full flex-col">
        <iframe title={entry.name} sandbox="" src={rawUrl} className="flex-1 border-0" />
        <p className="border-t border-rule p-2 text-[11.5px] text-ink-3">
          If the PDF doesn't render, your browser may block sandboxed PDFs. <a className="underline" href={rawUrl} target="_blank" rel="noreferrer">Open in a new tab</a> or download it.
        </p>
      </div>
    )
  }
  if (isMarkdown && text !== null) {
    const html = DOMPurify.sanitize(marked.parse(text, { async: false }) as string)
    return <div className="h-full overflow-auto p-6 prose-sm" dangerouslySetInnerHTML={{ __html: html }} />
  }
  if (isJson && text !== null) {
    let pretty = text
    try {
      pretty = JSON.stringify(JSON.parse(text), null, 2)
    } catch {
      /* leave as-is */
    }
    return <pre className="font-mono-ferry h-full overflow-auto p-4 text-[12.5px] text-ink">{pretty}</pre>
  }
  if (isCsv && text !== null) {
    const rows = text.split(/\r?\n/).filter(Boolean).slice(0, 1000).map((r) => r.split(','))
    return (
      <div className="h-full overflow-auto p-2">
        <table className="w-full text-[12px]">
          <tbody>
            {rows.map((r, i) => (
              <tr key={i} className={i === 0 ? 'font-medium text-ink' : 'text-ink-2'}>
                {r.map((c, j) => <td key={j} className="border-b border-rule px-2 py-1">{c}</td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    )
  }
  if (text !== null) {
    return <pre className="font-mono-ferry h-full overflow-auto p-4 text-[12.5px] text-ink whitespace-pre-wrap">{text}</pre>
  }
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
      <p className="text-[13px] text-ink-2">Ferry can't preview this file type here.</p>
      <Button variant="primary" onClick={() => { window.location.href = fsApi.downloadUrl([path]) }}>Download</Button>
    </div>
  )
}
