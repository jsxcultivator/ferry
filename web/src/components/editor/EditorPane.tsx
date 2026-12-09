import { Suspense, lazy, useEffect, useRef, useState } from 'react'
import { editorApi, ApiError } from '@/lib/api'
import { detectLanguage, LANGUAGE_OPTIONS } from '@/lib/language'
import { usePrefsStore } from '@/store/prefs'
import { useTabsStore } from '@/store/tabs'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Button } from '@/components/ui/button'
import { toast } from 'sonner'

const MonacoEditor = lazy(async () => {
  const [{ configureMonaco }, mod] = await Promise.all([
    import('@/lib/monaco-setup'),
    import('@monaco-editor/react'),
  ])
  configureMonaco()
  return mod
})

interface EditorState {
  content: string
  originalContent: string
  etag: string | null
  encoding: string
  lineEnding: string
  size: number
  writable: boolean
  language: string
  loading: boolean
  error: { kind: 'too_large' | 'binary' | 'other'; message: string } | null
  staleEtag: string | null
}

export function EditorPane({ path, tabId }: { path: string; tabId: string }) {
  const [state, setState] = useState<EditorState | null>(null)
  const prefs = usePrefsStore((s) => s.editor)
  const setDirty = useTabsStore((s) => s.setDirty)
  const editorRef = useRef<{ getValue: () => string } | null>(null)

  async function load() {
    setState((s) => (s ? { ...s, loading: true } : s))
    try {
      const res = await editorApi.open(path)
      setState({
        content: res.content,
        originalContent: res.content,
        etag: res.etag,
        encoding: res.encoding,
        lineEnding: res.line_ending,
        size: res.size,
        writable: res.writable,
        language: detectLanguage(path),
        loading: false,
        error: null,
        staleEtag: null,
      })
    } catch (e) {
      if (e instanceof ApiError && (e.code === 'too_large' || e.code === 'binary')) {
        setState({
          content: '', originalContent: '', etag: null, encoding: '', lineEnding: '', size: 0,
          writable: false, language: 'plaintext', loading: false,
          error: { kind: e.code, message: e.message }, staleEtag: null,
        })
      } else {
        setState({
          content: '', originalContent: '', etag: null, encoding: '', lineEnding: '', size: 0,
          writable: false, language: 'plaintext', loading: false,
          error: { kind: 'other', message: e instanceof Error ? e.message : 'Could not open this file.' }, staleEtag: null,
        })
      }
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [path])

  useEffect(() => {
    function onFocus() {
      // optional external-change check: only on window focus, no polling
    }
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
  }, [])

  useEffect(() => {
    function onBeforeUnload(e: BeforeUnloadEvent) {
      if (state && state.content !== state.originalContent) {
        e.preventDefault()
      }
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [state])

  async function save(overwrite = false) {
    if (!state) return
    try {
      const res = await editorApi.save({
        path,
        content: state.content,
        etag: overwrite ? state.staleEtag ?? state.etag : state.etag,
        encoding: state.encoding || 'utf-8',
      })
      setState((s) => (s ? { ...s, etag: res.etag, originalContent: s.content, staleEtag: null } : s))
      setDirty(tabId, false)
      toast.success('Saved')
    } catch (e) {
      if (e instanceof ApiError && e.code === 'stale') {
        setState((s) => (s ? { ...s, staleEtag: e.currentEtag ?? null } : s))
      } else {
        toast.error(e instanceof Error ? e.message : 'Could not save.')
      }
    }
  }

  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key === 's') {
        e.preventDefault()
        void save()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state])

  if (!state || state.loading) {
    return <div className="p-4 text-[12.5px] text-ink-3">Opening…</div>
  }

  if (state.error) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
        <p className="text-[13px] text-ink">
          {state.error.kind === 'too_large' && 'This file is too large to edit here.'}
          {state.error.kind === 'binary' && "This looks like a binary file, so Ferry won't open it as text."}
          {state.error.kind === 'other' && state.error.message}
        </p>
        <Button variant="primary" onClick={() => { window.location.href = `/api/fs/download?path=${encodeURIComponent(path)}` }}>
          Download instead
        </Button>
      </div>
    )
  }

  return (
    <div className="flex h-full flex-col">
      {state.staleEtag && (
        <div className="flex items-center justify-between border-b border-rule bg-warn/10 px-3 py-1.5 text-[12.5px] text-warn">
          <span>This file changed on disk since you opened it.</span>
          <div className="flex gap-2">
            <button className="underline" onClick={() => void load()}>Reload</button>
            <button className="underline" onClick={() => void save(true)}>Overwrite</button>
          </div>
        </div>
      )}
      <Suspense fallback={<div className="p-4 text-[12.5px] text-ink-3">Loading editor…</div>}>
        <MonacoEditor
          height="100%"
          language={state.language}
          value={state.content}
          theme={document.documentElement.classList.contains('dark') ? 'ferry-dark' : 'ferry-light'}
          options={{
            readOnly: !state.writable,
            minimap: { enabled: prefs.minimap },
            wordWrap: prefs.wordWrap ? 'on' : 'off',
            fontSize: prefs.fontSize,
            tabSize: prefs.tabSize,
            fontFamily: "'JetBrains Mono Variable', monospace",
          }}
          onMount={(editor) => {
            editorRef.current = editor
          }}
          onChange={(value) => {
            setState((s) => (s ? { ...s, content: value ?? '' } : s))
            setDirty(tabId, (value ?? '') !== state.originalContent)
          }}
        />
      </Suspense>
      <div className="flex h-6 items-center gap-3 border-t border-rule bg-shelf px-3 text-[11px] text-ink-2 font-mono-ferry">
        <span>{state.language}</span>
        <span>{state.lineEnding.toUpperCase()}</span>
        <span>{state.encoding}</span>
        <Select value={state.language} onValueChange={(v) => setState((s) => (s ? { ...s, language: v } : s))}>
          <SelectTrigger className="ml-auto">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {LANGUAGE_OPTIONS.map((l) => (
              <SelectItem key={l} value={l}>{l}</SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
    </div>
  )
}
