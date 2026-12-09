import { Suspense, lazy, useState } from 'react'
import { Panel, PanelGroup, PanelResizeHandle } from 'react-resizable-panels'
import { ActivityRail, type RailSection } from './ActivityRail'
import { Sidebar } from './Sidebar'
import { TabBar } from './TabBar'
import { StatusBar } from './StatusBar'
import { FileBrowser } from '@/components/files/FileBrowser'
import { TerminalPane } from '@/components/terminal/TerminalPane'
import { UploadTray } from '@/components/upload/UploadTray'

const EditorPane = lazy(() => import('@/components/editor/EditorPane').then((m) => ({ default: m.EditorPane })))
const PreviewPane = lazy(() => import('@/components/files/PreviewPane').then((m) => ({ default: m.PreviewPane })))
const CommandPalette = lazy(() => import('@/components/palette/CommandPalette').then((m) => ({ default: m.CommandPalette })))
const SettingsPanel = lazy(() => import('@/components/settings/SettingsPanel').then((m) => ({ default: m.SettingsPanel })))

import { useFsStore } from '@/store/fs'
import { useTabsStore } from '@/store/tabs'
import { useUiStore } from '@/store/ui'
import { useAuthStore } from '@/store/auth'

export function AppShell() {
  const [section, setSection] = useState<RailSection>('explorer')
  const [settingsOpen, setSettingsOpen] = useState(false)
  const path = useFsStore((s) => s.path)
  const disk = useFsStore((s) => s.disk)
  const selection = useFsStore((s) => s.selection)
  const navigate = useFsStore((s) => s.navigate)
  const rootLabel = useAuthStore((s) => s.user?.root_label ?? '/')
  const tabs = useTabsStore((s) => s.tabs)
  const activeId = useTabsStore((s) => s.activeId)
  const terminalOpen = useUiStore((s) => s.terminalOpen)
  const setPaletteOpen = useUiStore((s) => s.setPaletteOpen)

  const activeTab = tabs.find((t) => t.id === activeId) ?? tabs[0]

  return (
    <div className="flex h-screen w-screen flex-col bg-paper text-ink">
      <div className="flex flex-1 overflow-hidden">
        <ActivityRail section={section} onSection={setSection} onSettings={() => setSettingsOpen(true)} />
        <Sidebar section={section} currentPath={path} rootLabel={rootLabel} onNavigate={(p) => void navigate(p)} disk={disk} />
        <div className="flex min-w-0 flex-1 flex-col">
          <TabBar />
          <PanelGroup direction="vertical" className="flex-1">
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
      <StatusBar path={path} selectionCount={selection.size} free={disk?.free ?? null} onPalette={() => setPaletteOpen(true)} />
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
