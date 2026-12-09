import { useEffect } from 'react'
import { useAuthStore } from '@/store/auth'
import { usePrefsStore } from '@/store/prefs'
import { LoginScreen } from '@/components/auth/LoginScreen'
import { AppShell } from '@/components/shell/AppShell'
import { TooltipProvider } from '@/components/ui/tooltip'

export default function App() {
  const status = useAuthStore((s) => s.status)
  const restore = useAuthStore((s) => s.restore)
  const loadPrefs = usePrefsStore((s) => s.load)

  useEffect(() => {
    void restore()
  }, [restore])

  useEffect(() => {
    if (status === 'authed') void loadPrefs()
  }, [status, loadPrefs])

  return (
    <TooltipProvider delayDuration={400} skipDelayDuration={300}>
      {status === 'loading' && (
        <div className="flex h-screen w-screen items-center justify-center bg-paper text-ink-3 text-[12.5px]">
          Loading Ferry…
        </div>
      )}
      {status === 'anon' && <LoginScreen />}
      {status === 'authed' && <AppShell />}
    </TooltipProvider>
  )
}
