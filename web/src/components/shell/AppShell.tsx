import { Suspense, lazy, useEffect, useState } from 'react'
import { Panel, PanelGroup, PanelResizeHandle } from 'react-resizable-panels'
import { ChevronLeft, Save } from 'lucide-react'
import { ActivityRail, type RailSection } from './ActivityRail'
import { Sidebar } from './Sidebar'
import { TabBar } from './TabBar'
import { StatusBar } from './StatusBar'
import { MobileBar } from './MobileBar'
import { Fab } from './Fab'
import { MobileSheet } from './MobileSheet'
import { FileBrowser } from '@/components/files/FileBrowser'
import { TerminalPane } from '@/components/terminal/TerminalPane'
import { UploadTray } from '@/components/upload/UploadTray'
import { useBreakpoint } from '@/lib/breakpoint'
import { cn } from '@/lib/utils'

const EditorPane = lazy(() => import('@/components/editor/EditorPane').then((m) => ({ default: m.EditorPane })))
const PreviewPane = lazy(() => import('@/components/files/PreviewPane').then((m) => ({ default: m.PreviewPane })))
const CommandPalette = lazy(() => import('@/components/palette/CommandPalette').then((m) => ({ default: m.CommandPalette })))
const SettingsPanel = lazy(() => import('@/components/settings/SettingsPanel').then((m) => ({ default: m.SettingsPanel })))
const SearchPanel = lazy(() => import('@/components/search/SearchPanel'))

import { useFsStore } from '@/store/fs'
import { useTabsStore, type Tab } from '@/store/tabs'
import { useUiStore } from '@/store/ui'
import { useAuthStore } from '@/store/auth'

export function AppShell() {
  const bp = useBreakpoint()
  const [section, setSection] = useState<RailSection>('explorer')
  const [mobileOverlay, setMobileOverlay] = useState<'bookmarks' | 'recent' | null>(null)
  const path = useFsStore((s) => s.path)
  const disk = useFsStore((s) => s.disk)
  const selection = useFsStore((s) => s.selection)
  const navigate = useFsStore((s) => s.navigate)
  const rootLabel = useAuthStore((s) => s.user?.root_label ?? '/')
  const tabs = useTabsStore((s) => s.tabs)
  const activeId = useTabsStore((s) => s.activeId)
  const setActive = useTabsStore((s) => s.setActive)
  const close = useTabsStore((s) => s.close)
  const terminalOpen = useUiStore((s) => s.terminalOpen)
  const setTerminalOpen = useUiStore((s) => s.setTerminalOpen)
  const setPaletteOpen = useUiStore((s) => s.setPaletteOpen)
  const settingsOpen = useUiStore((s) => s.settingsOpen)
  const setSettingsOpen = useUiStore((s) => s.setSettingsOpen)
  const mobilePanel = useUiStore((s) => s.mobilePanel)
  const setMobilePanel = useUiStore((s) => s.setMobilePanel)
  const sidebarCollapsed = useUiStore((s) => s.sidebarCollapsed)
  const setSidebarCollapsed = useUiStore((s) => s.setSidebarCollapsed)

  const activeTab = tabs.find((t) => t.id === activeId) ?? tabs[0]

  // Terminal open/close animates the resizable-panel's flex only for the
  // 220ms toggle window; drag-resize must never be transitioned.
  const [terminalAnimating, setTerminalAnimating] = useState(false)
  function toggleTerminal(next: boolean) {
    setTerminalAnimating(true)
    setTerminalOpen(next)
    window.setTimeout(() => setTerminalAnimating(false), 240)
  }

  // Tablet sidebar is an overlay: clicking a rail section opens it, clicking
  // the active one again closes it. Desktop sidebar is docked.
  const [tabletSidebarOpen, setTabletSidebarOpen] = useState(false)
  function onRailSection(s: RailSection) {
    if (bp === 'tablet') {
      setTabletSidebarOpen((open) => (s === section ? !open : true))
    }
    setSection(s)
  }

  // Ctrl/Cmd+B toggles the desktop sidebar.
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'b') {
        e.preventDefault()
        setSidebarCollapsed(!sidebarCollapsed)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [sidebarCollapsed, setSidebarCollapsed])

  // '/' or Ctrl/Cmd+Shift+F opens Search (desktop rail section or mobile panel).
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const target = e.target as HTMLElement | null
      const typing = target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)
      const isShortcut = ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === 'f') || (e.key === '/' && !typing)
      if (!isShortcut) return
      e.preventDefault()
      if (bp === 'mobile') {
        setMobilePanel('search')
      } else {
        onRailSection('search')
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bp])

  // <title> tracks the active tab (current folder or file name).
  useEffect(() => {
    const name = activeTab?.kind === 'files' ? (path === '/' ? '/' : (path.split('/').filter(Boolean).pop() ?? '/')) : activeTab?.title
    document.title = name ? `${name} — Ferry` : 'Ferry'
  }, [activeTab, path])

  const mobileOverlayOpen = mobileOverlay !== null
  function closeMobileOverlay() {
    setMobileOverlay(null)
  }

  if (bp === 'mobile') {
    const showFullScreenTab = activeTab && activeTab.kind !== 'files'
    return (
      <div className="relative flex h-screen w-screen flex-col overflow-hidden bg-paper text-ink">
        {!showFullScreenTab && (
          <div className="relative flex-1 overflow-hidden">
            {mobilePanel === 'files' && <FileBrowser />}
            {mobilePanel === 'search' && (
              <div className="h-full" style={{ animation: 'ferry-screen-in 160ms var(--ease-out)' }}>
                <Suspense fallback={null}>
                  <SearchPanel />
                </Suspense>
              </div>
            )}
            {mobilePanel === 'terminal' && <TerminalPane />}
            {mobilePanel === 'files' && <Fab />}
          </div>
        )}
        {showFullScreenTab && (
          <FullScreenTab
            key={activeTab.id}
            tab={activeTab}
            onBack={() => {
              close(activeTab.id)
              setActive('files')
            }}
          />
        )}
        {!showFullScreenTab && <MobileBar />}
        <MobileSheet
          onPanel={(p) => {
            setMobileOverlay(p)
            setMobilePanel('files')
          }}
        />
        {mobileOverlayOpen && (
          <div className="fixed inset-0 z-40 flex flex-col bg-paper" style={{ animation: 'ferry-screen-in 160ms var(--ease-out)' }}>
            <div className="flex h-11 items-center gap-2 border-b border-rule px-2">
              <button aria-label="Back" onClick={closeMobileOverlay} className="flex h-8 w-8 items-center justify-center rounded text-ink hover:bg-well">
                <ChevronLeft size={18} />
              </button>
              <span className="text-[14px] font-medium capitalize text-ink">{mobileOverlay}</span>
            </div>
            <div className="flex-1 overflow-y-auto">
              <Sidebar
                section={mobileOverlay as RailSection}
                currentPath={path}
                rootLabel={rootLabel}
                onNavigate={(p) => {
                  void navigate(p)
                  closeMobileOverlay()
                }}
                disk={disk}
              />
            </div>
          </div>
        )}
        {settingsOpen && (
          <Suspense fallback={null}>
            <SettingsPanel onClose={() => setSettingsOpen(false)} />
          </Suspense>
        )}
        <UploadTray />
      </div>
    )
  }

  return (
    <div className="flex h-screen w-screen flex-col bg-paper text-ink">
      <div className="flex flex-1 overflow-hidden">
        <ActivityRail section={section} onSection={onRailSection} onSettings={() => setSettingsOpen(true)} />

        {bp === 'desktop' && (
          <div className={cn('ferry-sidebar overflow-hidden', sidebarCollapsed ? 'w-0' : 'w-[248px]')}>
            <div className="h-full w-[248px]">
              <Sidebar section={section} currentPath={path} rootLabel={rootLabel} onNavigate={(p) => void navigate(p)} disk={disk} />
            </div>
          </div>
        )}

        {bp === 'tablet' && tabletSidebarOpen && (
          <>
            <button
              aria-label="Close sidebar"
              className="fixed inset-0 z-20 bg-black/10"
              style={{ animation: 'ferry-fade-in 120ms var(--ease-out)' }}
              onClick={() => setTabletSidebarOpen(false)}
            />
            <div className="absolute bottom-0 left-12 top-0 z-30 w-[248px] shadow-[var(--shadow-float)]">
              <Sidebar
                section={section}
                currentPath={path}
                rootLabel={rootLabel}
                onNavigate={(p) => {
                  void navigate(p)
                  setTabletSidebarOpen(false)
                }}
                disk={disk}
              />
            </div>
          </>
        )}

        <div className="flex min-w-0 flex-1 flex-col">
          <TabBar />
          <PanelGroup direction="vertical" className={cn('flex-1', terminalAnimating && 'ferry-terminal-animating')}>
            <Panel minSize={30}>
              <div className="h-full">
                {tabs.map((t) => (
                  <div key={t.id} className={t.id === activeTab?.id ? 'h-full' : 'hidden'}>
                    {t.kind === 'files' && <FileBrowser />}
                    {t.kind === 'editor' && (
                      <Suspense fallback={null}>
                        <EditorPane path={t.path} tabId={t.id} />
                      </Suspense>
                    )}
                    {t.kind === 'preview' && (
                      <Suspense fallback={null}>
                        <PreviewPane path={t.path} />
                      </Suspense>
                    )}
                  </div>
                ))}
              </div>
            </Panel>
            {terminalOpen && (
              <>
                <PanelResizeHandle className="h-px bg-rule hover:bg-signal" />
                <Panel defaultSize={28} minSize={12} maxSize={70} style={{ transition: 'flex 0ms' }}>
                  <TerminalPane />
                </Panel>
              </>
            )}
          </PanelGroup>
        </div>
      </div>
      <StatusBar
        path={path}
        selectionCount={selection.size}
        free={disk?.free ?? null}
        onPalette={() => setPaletteOpen(true)}
        onAbout={() => setSettingsOpen(true)}
        terminalOpen={terminalOpen}
        onToggleTerminal={() => toggleTerminal(!terminalOpen)}
      />
      <Suspense fallback={null}>
        <CommandPalette />
      </Suspense>
      {settingsOpen && (
        <Suspense fallback={null}>
          <SettingsPanel onClose={() => setSettingsOpen(false)} />
        </Suspense>
      )}
      <UploadTray />
    </div>
  )
}

/** Mobile full-screen view for an editor/preview tab: back, filename, save. */
function FullScreenTab({ tab, onBack }: { tab: Tab; onBack: () => void }) {
  return (
    <div className="flex h-full flex-col" style={{ animation: 'ferry-screen-in 160ms var(--ease-out)' }}>
      <div className="flex h-11 shrink-0 items-center gap-2 border-b border-rule px-2">
        <button aria-label="Back to files" onClick={onBack} className="flex h-8 w-8 items-center justify-center rounded text-ink hover:bg-well">
          <ChevronLeft size={18} />
        </button>
        <span className="flex-1 truncate text-[13px] text-ink">
          {tab.title}
          {tab.dirty ? ' •' : ''}
        </span>
        {tab.kind === 'editor' && (
          <button
            aria-label="Save"
            onClick={() => window.dispatchEvent(new CustomEvent('ferry:save-active-tab'))}
            className="flex h-8 w-8 items-center justify-center rounded text-ink hover:bg-well"
          >
            <Save size={16} />
          </button>
        )}
      </div>
      <div className="min-h-0 flex-1">
        {tab.kind === 'editor' && (
          <Suspense fallback={null}>
            <EditorPane path={tab.path} tabId={tab.id} />
          </Suspense>
        )}
        {tab.kind === 'preview' && (
          <Suspense fallback={null}>
            <PreviewPane path={tab.path} />
          </Suspense>
        )}
      </div>
    </div>
  )
}
