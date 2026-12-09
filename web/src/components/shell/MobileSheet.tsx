import { Bookmark, History, LogOut, Moon, Settings as SettingsIcon, Sun, Monitor } from 'lucide-react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { cn } from '@/lib/utils'
import { useUiStore } from '@/store/ui'
import { usePrefsStore } from '@/store/prefs'
import { useAuthStore } from '@/store/auth'

/** Bottom sheet opened from MobileBar's "More": bookmarks/recent/settings/theme/sign out. */
export function MobileSheet({
  onPanel,
}: {
  onPanel: (panel: 'bookmarks' | 'recent') => void
}) {
  const open = useUiStore((s) => s.mobileSheetOpen)
  const setOpen = useUiStore((s) => s.setMobileSheetOpen)
  const setSettingsOpen = useUiStore((s) => s.setSettingsOpen)
  const theme = usePrefsStore((s) => s.theme)
  const setTheme = usePrefsStore((s) => s.setTheme)
  const logout = useAuthStore((s) => s.logout)

  return (
    <DialogPrimitive.Root open={open} onOpenChange={setOpen}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="ferry-overlay fixed inset-0 z-50 bg-black/30" />
        <DialogPrimitive.Content
          className="fixed inset-x-0 bottom-0 z-50 rounded-t-lg border-t border-rule bg-paper p-2 shadow-[var(--shadow-float)]"
          style={{
            paddingBottom: 'calc(env(safe-area-inset-bottom) + 8px)',
            animation: 'ferry-sheet-in 200ms var(--ease-out)',
          }}
        >
          <DialogPrimitive.Title className="sr-only">More</DialogPrimitive.Title>
          <div className="mx-auto mb-2 h-1 w-9 rounded-full bg-well" />
          <div className="flex flex-col">
            <SheetRow
              icon={<Bookmark size={16} />}
              label="Bookmarks"
              onClick={() => {
                onPanel('bookmarks')
                setOpen(false)
              }}
            />
            <SheetRow
              icon={<History size={16} />}
              label="Recent"
              onClick={() => {
                onPanel('recent')
                setOpen(false)
              }}
            />
            <SheetRow
              icon={<SettingsIcon size={16} />}
              label="Settings"
              onClick={() => {
                setSettingsOpen(true)
                setOpen(false)
              }}
            />
            <div className="my-1 border-t border-rule" />
            <div className="flex items-center justify-between px-3 py-2.5 text-[13px] text-ink">
              <span>Theme</span>
              <div className="flex gap-1">
                {([
                  ['light', <Sun size={14} key="l" />],
                  ['dark', <Moon size={14} key="d" />],
                  ['system', <Monitor size={14} key="s" />],
                ] as const).map(([t, icon]) => (
                  <button
                    key={t}
                    aria-label={`Theme ${t}`}
                    aria-pressed={theme === t}
                    onClick={() => setTheme(t)}
                    className={cn(
                      'flex h-7 w-7 items-center justify-center rounded',
                      theme === t ? 'bg-well text-ink' : 'text-ink-2',
                    )}
                  >
                    {icon}
                  </button>
                ))}
              </div>
            </div>
            <div className="my-1 border-t border-rule" />
            <SheetRow
              icon={<LogOut size={16} />}
              label="Sign out"
              danger
              onClick={() => {
                setOpen(false)
                void logout()
              }}
            />
          </div>
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}

function SheetRow({ icon, label, onClick, danger }: { icon: React.ReactNode; label: string; onClick: () => void; danger?: boolean }) {
  return (
    <button
      onClick={onClick}
      className={cn(
        'flex items-center gap-3 rounded px-3 py-2.5 text-left text-[13px] active:bg-well',
        danger ? 'text-danger' : 'text-ink',
      )}
    >
      {icon}
      {label}
    </button>
  )
}
