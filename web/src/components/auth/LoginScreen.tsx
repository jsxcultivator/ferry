import { useEffect, useRef, useState } from 'react'
import { authApi, healthApi, ApiError } from '@/lib/api'
import { useAuthStore } from '@/store/auth'
import { Button } from '@/components/ui/button'

export function LoginScreen() {
  const setFromMe = useAuthStore((s) => s.setFromMe)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [challenge, setChallenge] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [retryAfter, setRetryAfter] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [version, setVersion] = useState<string | null>(null)
  const codeRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    document.title = 'Ferry'
    void healthApi
      .check()
      .then((h) => setVersion(h.version))
      .catch(() => setVersion(null))
  }, [])

  // Retry-After countdown ticks down to 0, then unlocks the form again.
  useEffect(() => {
    if (!retryAfter) return
    if (retryAfter <= 0) {
      setRetryAfter(null)
      setError(null)
      return
    }
    const id = window.setTimeout(() => setRetryAfter((v) => (v ? v - 1 : null)), 1000)
    return () => window.clearTimeout(id)
  }, [retryAfter])

  async function finishLogin() {
    const me = await authApi.me()
    setFromMe(me)
  }

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError(null)
    setBusy(true)
    try {
      if (challenge) {
        await authApi.totp(challenge, code)
        await finishLogin()
        return
      }
      const res = await authApi.login(username, password)
      if ('totp_required' in res) {
        setChallenge(res.challenge)
      } else {
        await finishLogin()
      }
    } catch (e) {
      if (e instanceof ApiError) {
        if (e.code === 'rate_limited') {
          setRetryAfter(e.retryAfter ?? 60)
          setError(`Too many attempts. Try again in ${e.retryAfter ?? 60}s.`)
        } else if (e.code === 'unauthorized') {
          setError('That username or password is wrong.')
        } else {
          setError(e.message)
        }
      } else {
        setError("Ferry can't reach the server. Check your connection and try again.")
      }
    } finally {
      setBusy(false)
    }
  }

  // Accept pasted 6-digit codes (e.g. from a password manager) in one go.
  function onCodePaste(e: React.ClipboardEvent<HTMLInputElement>) {
    const text = e.clipboardData.getData('text').replace(/\D/g, '').slice(0, 6)
    if (text) {
      e.preventDefault()
      setCode(text)
    }
  }

  const disabled = busy || !!retryAfter

  return (
    <div className="flex min-h-screen w-screen items-center bg-paper px-6 py-16 sm:px-16">
      <div className="w-full max-w-[340px]">
        <div className="mb-3 flex items-center gap-2">
          <svg width="20" height="20" viewBox="0 0 32 32" aria-hidden className="shrink-0">
            <rect width="32" height="32" rx="6" fill="var(--ink)" />
            <path d="M7 20.5c2-1.4 4-1.4 6 0s4 1.4 6 0 4-1.4 6 0" fill="none" stroke="var(--on-ink)" strokeWidth="1.6" strokeLinecap="round" />
            <path
              d="M11 20V9.6c0-.5.42-.9.93-.83l9.2 1.3a1 1 0 0 1 .39 1.84l-6.8 4.3"
              fill="none"
              stroke="var(--on-ink)"
              strokeWidth="1.6"
              strokeLinejoin="round"
              strokeLinecap="round"
            />
          </svg>
          <span className="text-[20px] font-semibold tracking-[-0.01em] text-ink">Ferry</span>
        </div>
        <p className="mb-8 text-[13px] leading-[1.45] text-ink-2">Sign in to manage the files on this server.</p>

        <form onSubmit={onSubmit} aria-label={challenge ? 'Two-factor verification' : 'Sign in'}>
          {!challenge ? (
            <div className="flex flex-col gap-3">
              <label className="flex flex-col gap-1">
                <span className="text-[12.5px] text-ink-2">Username</span>
                <input
                  autoFocus
                  className="h-8 rounded border border-rule bg-paper px-2 text-[13px] text-ink outline-none focus-visible:border-signal"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  autoComplete="username"
                  disabled={disabled}
                  required
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="text-[12.5px] text-ink-2">Password</span>
                <input
                  type="password"
                  className="h-8 rounded border border-rule bg-paper px-2 text-[13px] text-ink outline-none focus-visible:border-signal"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  autoComplete="current-password"
                  disabled={disabled}
                  required
                />
              </label>
            </div>
          ) : (
            <label className="flex flex-col gap-1">
              <span className="text-[12.5px] text-ink-2">6-digit code from your authenticator app</span>
              <input
                ref={codeRef}
                autoFocus
                inputMode="numeric"
                maxLength={6}
                autoComplete="one-time-code"
                className="font-mono-ferry h-8 rounded border border-rule bg-paper px-2 text-[14px] tracking-widest text-ink outline-none focus-visible:border-signal"
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                onPaste={onCodePaste}
                disabled={disabled}
                required
              />
            </label>
          )}

          {error && (
            <p className="mt-3 text-[12.5px] text-danger" role="alert">
              {error}
              {retryAfter ? ` (${retryAfter}s)` : ''}
            </p>
          )}

          <Button type="submit" variant="primary" className="mt-4 h-8 w-full justify-center" disabled={disabled}>
            {challenge ? 'Verify' : 'Sign in'}
          </Button>

          {challenge && (
            <button
              type="button"
              onClick={() => {
                setChallenge(null)
                setCode('')
                setError(null)
              }}
              className="mt-2 w-full text-center text-[12.5px] text-ink-2 hover:text-ink"
            >
              Back
            </button>
          )}
        </form>

        <p className="font-mono-ferry mt-10 text-[11.5px] text-ink-3">ferry {version ?? '…'}</p>
      </div>
    </div>
  )
}
