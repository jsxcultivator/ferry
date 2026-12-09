import { Suspense, lazy, useCallback, useEffect, useRef, useState } from 'react'
import type { editor as MonacoNS } from 'monaco-editor'
import { editorApi, fsApi, ApiError, type Entry } from '@/lib/api'
import { detectLanguage, type LanguageInfo } from '@/lib/language'
import { detectIndentation, convertIndentation, type IndentInfo } from '@/lib/indentation'
import { normalizeEol, type EolKind } from '@/lib/eol'
import { consumeReveal } from '@/lib/reveal'
import { formatBytes } from '@/lib/utils'
import { usePrefsStore } from '@/store/prefs'
import { useTabsStore } from '@/store/tabs'
import { Button } from '@/components/ui/button'
import { StatusStrip, type SaveState } from './StatusStrip'
import { SaveAsDialog, type SaveAsResult } from './SaveAsDialog'
import { DiffDialog } from './DiffDialog'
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
  etag: string | null
  encoding: string
  lineEnding: EolKind
  size: number
  mtime: string
  writable: boolean
  language: LanguageInfo
  loading: boolean
  error: { kind: 'too_large' | 'binary' | 'other'; message: string; size?: number } | null
  staleBanner: boolean
}

const AUTOSAVE_DELAY = 1500

export function EditorPane({ path, tabId }: { path: string; tabId: string }) {
  const [state, setState] = useState<EditorState | null>(null)
  const [dirty, setDirtyLocal] = useState(false)
  // Read by async callbacks that must see the latest value, not the one
  // captured when they were created (e.g. the focus-reload check).
  const dirtyRef = useRef(false)
  dirtyRef.current = dirty
  const [saveState, setSaveState] = useState<SaveState>('saved')
  const [cursor, setCursor] = useState({ line: 1, column: 1, selectionCount: 0 })
  const [indent, setIndent] = useState<IndentInfo>({ type: 'spaces', size: 2 })
  const [showSaveAs, setShowSaveAs] = useState(false)
  const [showDiff, setShowDiff] = useState<{ disk: string; etag: string } | null>(null)

  const prefs = usePrefsStore((s) => s.editor)
  const setDirty = useTabsStore((s) => s.setDirty)
  const editorRef = useRef<MonacoNS.IStandaloneCodeEditor | null>(null)
  const baselineVersionRef = useRef<number>(1)
  const autosaveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const savingRef = useRef(false)

  const load = useCallback(async (opts?: { onlyIfClean?: boolean }) => {
    if (!opts?.onlyIfClean) setState((s) => (s ? { ...s, loading: true } : s))
    setShowDiff(null)
    try {
      const res = await editorApi.open(path)
      // A background reload must never discard edits typed while the
      // request was in flight: raise the stale banner instead.
      if (opts?.onlyIfClean && dirtyRef.current) {
        setState((s) => (s ? { ...s, staleBanner: true } : s))
        return false
      }
      setState({
        content: res.content,
        etag: res.etag,
        encoding: res.encoding,
        lineEnding: res.line_ending,
        size: res.size,
        mtime: res.mtime,
        writable: res.writable,
        language: detectLanguage(path),
        loading: false,
        error: null,
        staleBanner: false,
      })
      setIndent(detectIndentation(res.content))
      dirtyRef.current = false
      setDirtyLocal(false)
      setDirty(tabId, false)
      setSaveState('saved')
    } catch (e) {
      let size: number | undefined
      let kind: 'too_large' | 'binary' | 'other' = 'other'
      let message = e instanceof Error ? e.message : 'Could not open this file.'
      if (e instanceof ApiError && (e.code === 'too_large' || e.code === 'binary')) {
        kind = e.code
        message = e.message
        try {
          size = (await fsApi.stat(path)).size
        } catch {
          /* best effort */
        }
      }
      setState({
        content: '', etag: null, encoding: '', lineEnding: 'none', size: 0, mtime: '',
        writable: false, language: detectLanguage(path), loading: false,
        error: { kind, message, size }, staleBanner: false,
      })
    }
  }, [path, tabId, setDirty])

  useEffect(() => {
    void load()
  }, [load])

  // Reveal a specific line once the editor is up, when opened from a
  // search content match.
  useEffect(() => {
    if (!state || state.loading || state.error) return
    const line = consumeReveal(path)
    if (line && editorRef.current) {
      editorRef.current.revealLineInCenter(line)
      editorRef.current.setPosition({ lineNumber: line, column: 1 })
      editorRef.current.focus()
    }
  }, [state, path])

  const markDirty = useCallback(
    (isDirty: boolean) => {
      dirtyRef.current = isDirty
      setDirtyLocal(isDirty)
      setDirty(tabId, isDirty)
      if (!savingRef.current) setSaveState(isDirty ? 'unsaved' : 'saved')
    },
    [setDirty, tabId],
  )

  const save = useCallback(
    async (overrideEtag?: string) => {
      if (!state || !state.writable) return
      savingRef.current = true
      setSaveState('saving')
      try {
        const content = editorRef.current?.getValue() ?? state.content
        const res = await editorApi.save({
          path,
          content,
          etag: overrideEtag ?? state.etag,
          encoding: state.encoding || 'utf-8',
        })
        setState((s) => (s ? { ...s, etag: res.etag, mtime: res.mtime, size: res.size, content, staleBanner: false } : s))
        if (editorRef.current) baselineVersionRef.current = editorRef.current.getModel()?.getAlternativeVersionId() ?? 1
        markDirty(false)
        setSaveState('saved')
        toast.success('Saved')
      } catch (e) {
        if (e instanceof ApiError && e.code === 'stale') {
          setState((s) => (s ? { ...s, staleBanner: true } : s))
          setSaveState('unsaved')
        } else {
          setSaveState('error')
          toast.error(e instanceof Error ? e.message : 'Could not save.')
        }
      } finally {
        savingRef.current = false
      }
    },
    [state, path, markDirty],
  )

  // Ctrl/Cmd+S, Ctrl/Cmd+Shift+S (Save As), Alt+Z word wrap toggle.
  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's' && e.shiftKey) {
        e.preventDefault()
        setShowSaveAs(true)
      } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
        e.preventDefault()
        void save()
      } else if (e.altKey && e.key.toLowerCase() === 'z') {
        e.preventDefault()
        usePrefsStore.getState().update({ editor: { ...usePrefsStore.getState().editor, wordWrap: !usePrefsStore.getState().editor.wordWrap } })
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [save])

  // beforeunload if ANY open tab is dirty, not just this one.
  useEffect(() => {
    function onBeforeUnload(e: BeforeUnloadEvent) {
      if (useTabsStore.getState().tabs.some((t) => t.dirty)) {
        e.preventDefault()
      }
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [])

  // Mobile full-screen header's Save button dispatches this instead of a
  // keybinding; only the active tab's EditorPane should react.
  useEffect(() => {
    function onExternalSave() {
      void save()
    }
    window.addEventListener('ferry:save-active-tab', onExternalSave)
    return () => window.removeEventListener('ferry:save-active-tab', onExternalSave)
  }, [save])

  // Autosave: debounced 1.5s, never while stale/read-only.
  useEffect(() => {
    if (!prefs.autosave || !dirty || !state || state.staleBanner || !state.writable) return
    if (autosaveTimerRef.current) clearTimeout(autosaveTimerRef.current)
    autosaveTimerRef.current = setTimeout(() => void save(), AUTOSAVE_DELAY)
    return () => {
      if (autosaveTimerRef.current) clearTimeout(autosaveTimerRef.current)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dirty, cursor.line, prefs.autosave])

  // On window focus: check disk mtime/size. Reload silently if clean,
  // otherwise raise the stale banner.
  useEffect(() => {
    async function onFocus() {
      if (!state || state.loading || state.error) return
      try {
        const stat: Entry = await fsApi.stat(path)
        const changed = stat.mtime !== state.mtime || stat.size !== state.size
        if (!changed) return
        if (dirtyRef.current) {
          setState((s) => (s ? { ...s, staleBanner: true } : s))
        } else if ((await load({ onlyIfClean: true })) !== false) {
          toast(`Reloaded ${path.split('/').pop()} — it changed on disk`)
        }
      } catch {
        /* non-critical */
      }
    }
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
  }, [state, dirty, path, load])

  async function onCompare() {
    if (!state) return
    try {
      const fresh = await editorApi.open(path)
      setShowDiff({ disk: fresh.content, etag: fresh.etag })
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not load the disk version.')
    }
  }

  async function onOverwrite() {
    try {
      const fresh = await editorApi.open(path)
      await save(fresh.etag)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not overwrite.')
    }
  }

  function onConvertIndent(to: IndentInfo) {
    setIndent(to)
    const current = editorRef.current?.getValue() ?? state?.content ?? ''
    const converted = convertIndentation(current, to)
    editorRef.current?.setValue(converted)
    editorRef.current?.getModel()?.updateOptions({ insertSpaces: to.type === 'spaces', tabSize: to.size })
  }

  function onChangeEol(to: 'lf' | 'crlf') {
    const current = editorRef.current?.getValue() ?? state?.content ?? ''
    const converted = normalizeEol(current, to)
    editorRef.current?.setValue(converted)
    setState((s) => (s ? { ...s, lineEnding: to } : s))
    markDirty(true)
  }

  async function trySaveAs(targetPath: string, overwrite: boolean): Promise<SaveAsResult> {
    const content = editorRef.current?.getValue() ?? state?.content ?? ''
    try {
      if (overwrite) {
        const target = await editorApi.open(targetPath)
        await editorApi.save({ path: targetPath, content, etag: target.etag, encoding: state?.encoding || 'utf-8' })
      } else {
        await editorApi.save({ path: targetPath, content, etag: null, encoding: state?.encoding || 'utf-8', create: true })
      }
      return 'ok'
    } catch (e) {
      if (e instanceof ApiError && e.code === 'exists') return 'exists'
      throw e
    }
  }

  if (!state || state.loading) {
    return <div className="p-4 text-[12.5px] text-ink-3">Opening…</div>
  }

  if (state.error) {
    const { kind, message, size } = state.error
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
        <p className="text-[13px] text-ink">
          {kind === 'too_large' && 'This file is too large to edit here.'}
          {kind === 'binary' && "This looks like a binary file, so Ferry won't open it as text."}
          {kind === 'other' && message}
        </p>
        {size !== undefined && <p className="text-[12px] text-ink-3">{formatBytes(size)}</p>}
        <Button variant="primary" onClick={() => { window.location.href = fsApi.downloadUrl([path]) }}>
          Download
        </Button>
      </div>
    )
  }

  const theme = document.documentElement.classList.contains('dark') ? 'ferry-dark' : 'ferry-light'

  return (
    <div className="flex h-full flex-col">
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-rule bg-shelf px-3 py-1.5">
        <span className="truncate text-[12.5px] text-ink-2 font-mono-ferry">{path}</span>
        <div className="flex shrink-0 items-center gap-2">
          <Button size="sm" onClick={() => setShowSaveAs(true)}>Save As…</Button>
          <Button
            size="sm"
            variant="primary"
            disabled={!state.writable || saveState === 'saving'}
            onClick={() => void save()}
            className="h-8 px-4 text-[13px] md:h-6 md:px-3 md:text-[12.5px]"
          >
            Save
          </Button>
        </div>
      </div>
      {state.staleBanner && (
        <div className="flex items-center justify-between border-b border-rule bg-warn/10 px-3 py-1.5 text-[12.5px] text-warn">
          <span>This file changed on disk since you opened it.</span>
          <div className="flex gap-3">
            <button className="underline" onClick={() => void load()}>Reload</button>
            <button className="underline" onClick={() => void onCompare()}>Compare</button>
            <button className="underline" onClick={() => void onOverwrite()}>Overwrite</button>
          </div>
        </div>
      )}
      {state.lineEnding === 'mixed' && (
        <div className="border-b border-rule bg-well px-3 py-1 text-[11.5px] text-ink-2">
          Mixed line endings. Ferry keeps them as they are.
        </div>
      )}
      <div className="relative min-h-0 flex-1">
        <Suspense fallback={<div className="p-4 text-[12.5px] text-ink-3">Loading editor…</div>}>
          <MonacoEditor
            height="100%"
            language={state.language.id}
            value={state.content}
            theme={theme}
            options={{
              readOnly: !state.writable,
              scrollBeyondLastLine: false,
              minimap: { enabled: prefs.minimap && window.innerWidth >= 768 },
              wordWrap: prefs.wordWrap ? 'on' : 'off',
              fontSize: prefs.fontSize,
              tabSize: indent.size,
              insertSpaces: indent.type === 'spaces',
              fontFamily: "'JetBrains Mono Variable', monospace",
              fontLigatures: false,
              cursorSmoothCaretAnimation: 'off',
              renderLineHighlight: 'line',
            }}
            onMount={(editorInstance) => {
              editorRef.current = editorInstance
              const model = editorInstance.getModel()
              baselineVersionRef.current = model?.getAlternativeVersionId() ?? 1
              model?.updateOptions({ insertSpaces: indent.type === 'spaces', tabSize: indent.size })

              editorInstance.onDidChangeCursorPosition((e) => {
                setCursor((c) => ({ ...c, line: e.position.lineNumber, column: e.position.column }))
              })
              editorInstance.onDidChangeCursorSelection((e) => {
                const sel = e.selection
                const model2 = editorInstance.getModel()
                let count = 0
                if (model2 && !sel.isEmpty()) count = model2.getValueLengthInRange(sel)
                setCursor((c) => ({ ...c, selectionCount: count }))
              })
              editorInstance.onDidChangeModelContent(() => {
                const m = editorInstance.getModel()
                const isDirty = (m?.getAlternativeVersionId() ?? 0) !== baselineVersionRef.current
                markDirty(isDirty)
              })
            }}
          />
        </Suspense>
      </div>
      <StatusStrip
        line={cursor.line}
        column={cursor.column}
        selectionCount={cursor.selectionCount}
        indent={indent}
        onConvertIndent={onConvertIndent}
        eol={state.lineEnding}
        onChangeEol={onChangeEol}
        encoding={state.encoding}
        language={state.language}
        onChangeLanguage={(lang) => setState((s) => (s ? { ...s, language: lang } : s))}
        saveState={saveState}
        onRetrySave={() => void save()}
        readOnly={!state.writable}
      />
      {showSaveAs && (
        <SaveAsDialog
          initialPath={path}
          trySave={trySaveAs}
          onDone={(savedPath) => {
            setShowSaveAs(false)
            toast.success(`Saved as ${savedPath}`)
          }}
          onCancel={() => setShowSaveAs(false)}
        />
      )}
      {showDiff && (
        <DiffDialog
          diskContent={showDiff.disk}
          yourContent={editorRef.current?.getValue() ?? state.content}
          language={state.language.id}
          theme={theme}
          onClose={() => setShowDiff(null)}
          onUseDisk={() => {
            editorRef.current?.setValue(showDiff.disk)
            setState((s) => (s ? { ...s, content: showDiff.disk, etag: showDiff.etag, staleBanner: false } : s))
            if (editorRef.current) baselineVersionRef.current = editorRef.current.getModel()?.getAlternativeVersionId() ?? 1
            markDirty(false)
            setShowDiff(null)
          }}
          onKeepMine={() => {
            setShowDiff(null)
            void save(showDiff.etag)
          }}
        />
      )}
    </div>
  )
}
