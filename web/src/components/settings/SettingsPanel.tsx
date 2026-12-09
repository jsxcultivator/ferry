import { useEffect, useState } from 'react'
import QRCode from 'qrcode'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Switch } from '@/components/ui/switch'
import { Button } from '@/components/ui/button'
import { authApi, systemApi, type SessionInfo, type SystemInfo } from '@/lib/api'
import { usePrefsStore } from '@/store/prefs'
import { useAuthStore } from '@/store/auth'
import { toast } from 'sonner'
import { AccessTab } from './AccessTab'

type Tab = 'theme' | 'view' | 'editor' | 'terminal' | 'account' | 'access' | 'about'

export function SettingsPanel({ onClose }: { onClose: () => void }) {
  const [tab, setTab] = useState<Tab>('theme')
  const isAdmin = useAuthStore((s) => s.user?.is_admin ?? false)
  const tabs: Tab[] = ['theme', 'view', 'editor', 'terminal', 'account', ...(isAdmin ? (['access'] as Tab[]) : []), 'about']
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent title="Settings" className="max-w-lg">
        <div className="flex gap-4">
          <nav className="flex w-28 shrink-0 flex-col gap-0.5">
            {tabs.map((t) => (
              <button
                key={t}
                onClick={() => setTab(t)}
                className={`rounded px-2 py-1 text-left text-[12.5px] capitalize ${tab === t ? 'bg-well text-ink' : 'text-ink-2 hover:bg-well'}`}
              >
                {t}
              </button>
            ))}
          </nav>
          <div className="min-h-[220px] flex-1">
            {tab === 'theme' && <ThemeTab />}
            {tab === 'view' && <ViewTab />}
            {tab === 'editor' && <EditorTab />}
            {tab === 'terminal' && <TerminalTab />}
            {tab === 'account' && <AccountTab />}
            {tab === 'access' && isAdmin && <AccessTab />}
            {tab === 'about' && <AboutTab />}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between py-1.5 text-[12.5px] text-ink-2">
      <span>{label}</span>
      {children}
    </div>
  )
}

function ThemeTab() {
  const theme = usePrefsStore((s) => s.theme)
  const setTheme = usePrefsStore((s) => s.setTheme)
  return (
    <div className="flex flex-col gap-1">
      {(['light', 'dark', 'system'] as const).map((t) => (
        <label key={t} className="flex items-center justify-between py-1.5 text-[12.5px] text-ink">
          <span className="capitalize">{t}</span>
          <input type="radio" name="theme" checked={theme === t} onChange={() => setTheme(t)} />
        </label>
      ))}
    </div>
  )
}

function ViewTab() {
  const view = usePrefsStore((s) => s.view)
  const compact = usePrefsStore((s) => s.compact)
  const showHidden = usePrefsStore((s) => s.showHidden)
  const uploadConcurrency = usePrefsStore((s) => s.uploadConcurrency)
  const update = usePrefsStore((s) => s.update)
  return (
    <div>
      <Row label="Default view">
        <select value={view} onChange={(e) => update({ view: e.target.value as 'list' | 'grid' })} className="h-6 rounded border border-rule bg-paper px-1 text-[12px]">
          <option value="list">List</option>
          <option value="grid">Grid</option>
        </select>
      </Row>
      <Row label="Compact rows"><Switch checked={compact} onCheckedChange={(v) => update({ compact: v })} /></Row>
      <Row label="Show hidden files"><Switch checked={showHidden} onCheckedChange={(v) => update({ showHidden: v })} /></Row>
      <Row label="Upload concurrency">
        <input
          type="number"
          min={1}
          max={8}
          value={uploadConcurrency}
          onChange={(e) => update({ uploadConcurrency: Number(e.target.value) })}
          className="h-6 w-14 rounded border border-rule bg-paper px-1 text-[12px] text-right"
        />
      </Row>
    </div>
  )
}

function EditorTab() {
  const editor = usePrefsStore((s) => s.editor)
  const update = usePrefsStore((s) => s.update)
  return (
    <div>
      <Row label="Font size">
        <input type="number" value={editor.fontSize} onChange={(e) => update({ editor: { ...editor, fontSize: Number(e.target.value) } })} className="h-6 w-14 rounded border border-rule bg-paper px-1 text-[12px] text-right" />
      </Row>
      <Row label="Tab size">
        <input type="number" value={editor.tabSize} onChange={(e) => update({ editor: { ...editor, tabSize: Number(e.target.value) } })} className="h-6 w-14 rounded border border-rule bg-paper px-1 text-[12px] text-right" />
      </Row>
      <Row label="Word wrap"><Switch checked={editor.wordWrap} onCheckedChange={(v) => update({ editor: { ...editor, wordWrap: v } })} /></Row>
      <Row label="Minimap"><Switch checked={editor.minimap} onCheckedChange={(v) => update({ editor: { ...editor, minimap: v } })} /></Row>
      <Row label="Autosave"><Switch checked={editor.autosave} onCheckedChange={(v) => update({ editor: { ...editor, autosave: v } })} /></Row>
    </div>
  )
}

function TerminalTab() {
  const terminal = usePrefsStore((s) => s.terminal)
  const update = usePrefsStore((s) => s.update)
  return (
    <Row label="Font size">
      <input type="number" value={terminal.fontSize} onChange={(e) => update({ terminal: { ...terminal, fontSize: Number(e.target.value) } })} className="h-6 w-14 rounded border border-rule bg-paper px-1 text-[12px] text-right" />
    </Row>
  )
}

function AccountTab() {
  const user = useAuthStore((s) => s.user)
  const [sessions, setSessions] = useState<SessionInfo[]>([])
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [setupUrl, setSetupUrl] = useState<string | null>(null)
  const [qr, setQr] = useState<string | null>(null)
  const [secret, setSecret] = useState('')
  const [totpCode, setTotpCode] = useState('')

  useEffect(() => {
    void authApi.sessions().then((r) => setSessions(r.sessions)).catch(() => {})
  }, [])

  async function changePassword() {
    try {
      await authApi.changePassword(current, next)
      toast.success('Password changed')
      setCurrent('')
      setNext('')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not change password.')
    }
  }

  async function startTotpSetup() {
    const res = await authApi.totpSetup()
    setSetupUrl(res.otpauth_url)
    setSecret(res.secret)
    setQr(await QRCode.toDataURL(res.otpauth_url))
  }

  async function enableTotp() {
    try {
      await authApi.totpEnable(totpCode)
      toast.success('Two-factor authentication enabled')
      setSetupUrl(null)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Invalid code.')
    }
  }

  return (
    <div className="flex flex-col gap-4 text-[12.5px]">
      <div>
        <p className="mb-1 text-ink">Change password</p>
        <input type="password" placeholder="Current password" value={current} onChange={(e) => setCurrent(e.target.value)} className="mb-1 h-7 w-full rounded border border-rule bg-paper px-2" />
        <input type="password" placeholder="New password (min 10 chars)" value={next} onChange={(e) => setNext(e.target.value)} className="mb-2 h-7 w-full rounded border border-rule bg-paper px-2" />
        <Button size="sm" onClick={changePassword}>Update password</Button>
      </div>

      <div>
        <p className="mb-1 text-ink">Two-factor authentication</p>
        {user?.totp_enabled ? (
          <p className="text-ink-2">Enabled.</p>
        ) : setupUrl ? (
          <div className="flex flex-col gap-2">
            {qr && <img src={qr} alt="TOTP QR code" className="h-32 w-32" />}
            <p className="font-mono-ferry text-[11px] text-ink-2 break-all">{secret}</p>
            <input placeholder="6-digit code" value={totpCode} onChange={(e) => setTotpCode(e.target.value)} className="h-7 rounded border border-rule bg-paper px-2" />
            <Button size="sm" variant="primary" onClick={enableTotp}>Enable</Button>
          </div>
        ) : (
          <Button size="sm" onClick={startTotpSetup}>Set up 2FA</Button>
        )}
      </div>

      <div>
        <p className="mb-1 text-ink">Active sessions</p>
        <ul className="flex flex-col gap-1">
          {sessions.map((s) => (
            <li key={s.id} className="flex items-center justify-between rounded border border-rule px-2 py-1">
              <span className="truncate text-ink-2">{s.ip} · {s.user_agent.slice(0, 24)}{s.current ? ' (this session)' : ''}</span>
              {!s.current && (
                <button className="text-danger" onClick={async () => { await authApi.revokeSession(s.id); setSessions((prev) => prev.filter((x) => x.id !== s.id)) }}>
                  Revoke
                </button>
              )}
            </li>
          ))}
        </ul>
      </div>
    </div>
  )
}

function AboutTab() {
  const [info, setInfo] = useState<SystemInfo | null>(null)
  useEffect(() => {
    void systemApi.info().then(setInfo).catch(() => {})
  }, [])
  if (!info) return <p className="text-[12.5px] text-ink-3">Loading…</p>
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-[12.5px]">
      <dt className="text-ink-2">Hostname</dt><dd className="text-ink">{info.hostname}</dd>
      <dt className="text-ink-2">OS</dt><dd className="text-ink">{info.os}</dd>
      <dt className="text-ink-2">Arch</dt><dd className="text-ink">{info.arch}</dd>
      <dt className="text-ink-2">Version</dt><dd className="text-ink">{info.version}</dd>
      <dt className="text-ink-2">Process user</dt><dd className="text-ink">{info.process.user}</dd>
      <dt className="text-ink-2">Root</dt><dd className="text-ink">{info.root_label}</dd>
    </dl>
  )
}
