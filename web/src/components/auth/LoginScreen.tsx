import { useState } from 'react'
import { authApi, ApiError } from '@/lib/api'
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

  async function finishLogin() {
    const me = await authApi.me()
    setFromMe(me)
  }

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError(null)
    setRetryAfter(null)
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
        } else {
          setError(e.message)
        }
      } else {
        setError('Something went wrong.')
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex h-screen w-screen items-center justify-center bg-paper px-4">
      <form onSubmit={onSubmit} className="w-full max-w-[320px]">
        <h1 className="mb-1 text-[20px] font-semibold tracking-[-0.01em] text-ink">Ferry</h1>
        <p className="mb-6 text-[12.5px] text-ink-2">Sign in to manage your server's files.</p>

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
                required
              />
            </label>
          </div>
        ) : (
          <label className="flex flex-col gap-1">
            <span className="text-[12.5px] text-ink-2">6-digit code from your authenticator app</span>
            <input
              autoFocus
              inputMode="numeric"
              maxLength={6}
              className="font-mono-ferry h-8 rounded border border-rule bg-paper px-2 text-[14px] tracking-widest text-ink outline-none focus-visible:border-signal"
              value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
              required
            />
          </label>
        )}

        {error && (
          <p className="mt-3 text-[12.5px] text-danger" role="alert">
            {error}
          </p>
        )}

        <Button
          type="submit"
          variant="primary"
          className="mt-4 h-8 w-full justify-center"
          disabled={busy || !!retryAfter}
        >
          {challenge ? 'Verify' : 'Sign in'}
        </Button>
      </form>
    </div>
  )
}
