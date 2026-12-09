import { useCallback, useEffect, useRef, useState } from 'react'
import { Check, Copy, ExternalLink, Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { accessApi, ApiError, type AccessStatus } from '@/lib/api'

// Settings > Access: where Ferry can be reached, and an optional custom
// domain with an automatic Let's Encrypt certificate. Admin only (the
// server enforces this too).
export function AccessTab() {
  const [status, setStatus] = useState<AccessStatus | null>(null)
  const [loadError, setLoadError] = useState('')
  const [input, setInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [formError, setFormError] = useState<{ message: string; overridable: boolean } | null>(null)

  const load = useCallback(async () => {
    try {
      setStatus(await accessApi.status())
      setLoadError('')
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : 'Could not load access settings.')
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  // Poll only while a certificate is being fetched; stop as soon as it
  // settles (no background polling otherwise).
  const issuing = status?.domain.state === 'issuing'
  useEffect(() => {
    if (!issuing) return
    const id = window.setInterval(() => void load(), 3000)
    return () => window.clearInterval(id)
  }, [issuing, load])

  async function submit(domain: string, force = false) {
    setBusy(true)
    setFormError(null)
    try {
      setStatus(await accessApi.setDomain(domain, force))
      setInput('')
    } catch (e) {
      if (e instanceof ApiError) setFormError({ message: e.message, overridable: !!e.overridable })
      else setFormError({ message: 'Could not save the domain.', overridable: false })
    } finally {
      setBusy(false)
    }
  }

  async function remove() {
    // Removing the domain closes port 443 for it. If this page was opened
    // through the domain, move to the IP address instead of going dead.
    const viaDomain = status != null && window.location.hostname === status.domain.name
    const fallback = status?.urls[0]
    if (viaDomain && !window.confirm(`You're using Ferry through ${status?.domain.name}. After removing it, Ferry will open at ${fallback ?? 'its IP address'} instead (your browser will show a certificate warning there once).`)) {
      return
    }
    setBusy(true)
    try {
      const next = await accessApi.clearDomain()
      if (viaDomain && fallback) {
        window.location.href = fallback
        return
      }
      setStatus(next)
      setFormError(null)
      toast.success('Custom domain removed')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Could not remove the domain.')
    } finally {
      setBusy(false)
    }
  }

  if (loadError) return <p className="text-[12.5px] text-danger">{loadError}</p>
  if (!status) return <p className="text-[12.5px] text-ink-3">Loading…</p>

  const ip = status.public_ips[0] ?? 'this server’s IP address'
  const d = status.domain

  return (
    <div className="flex flex-col gap-5 text-[12.5px]">
      <section>
        <h3 className="mb-1.5 text-ink">Open Ferry at</h3>
        {status.urls.length === 0 ? (
          <p className="text-ink-2">No address detected.</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {status.urls.map((u) => (
              <UrlRow key={u} url={u} />
            ))}
            {d.state === 'active' && d.url && <UrlRow url={d.url} />}
          </ul>
        )}
        {status.mode === 'off' && (
          <p className="mt-1.5 text-ink-2">
            Ferry only listens on this server itself. To reach it from the internet, re-run the installer with{' '}
            <code className="font-mono-ferry text-[11.5px] text-ink">--public</code>.
          </p>
        )}
        {status.mode === 'self-signed' && (
          <details className="mt-1.5 text-ink-2">
            <summary className="cursor-pointer select-none hover:text-ink">Why does my browser show a warning?</summary>
            <p className="mt-1">
              Ferry made its own certificate, so the connection is encrypted, but your browser can’t check who issued it.
              It warns you once per browser. To be sure it’s your server, compare the certificate’s SHA-256 fingerprint with:
            </p>
            <p className="mt-1 break-all font-mono-ferry text-[10.5px] leading-snug text-ink">{status.fingerprint}</p>
            <p className="mt-1">Add a domain below to get a certificate browsers trust, with no warning.</p>
          </details>
        )}
      </section>

      <section>
        <h3 className="mb-1.5 text-ink">Custom domain</h3>

        {d.name === '' && (
          <>
            <p className="mb-2 text-ink-2">
              First, at your DNS provider, add an <b className="font-medium text-ink">A record</b> for the domain pointing to{' '}
              <code className="font-mono-ferry text-[11.5px] text-ink">{ip}</code>. Ferry then gets a free certificate from
              Let’s Encrypt and serves the domain on port 443. The IP address keeps working.
            </p>
            <form
              className="flex gap-1.5"
              onSubmit={(e) => {
                e.preventDefault()
                if (input.trim()) void submit(input)
              }}
            >
              <input
                value={input}
                onChange={(e) => {
                  setInput(e.target.value)
                  setFormError(null)
                }}
                placeholder="files.example.com"
                spellCheck={false}
                autoCapitalize="off"
                className="h-7 min-w-0 flex-1 rounded border border-rule bg-paper px-2 font-mono-ferry text-[12px]"
              />
              <Button size="md" variant="primary" type="submit" disabled={busy || !input.trim()} className="h-7">
                {busy ? <Loader2 size={13} className="animate-spin" /> : 'Use domain'}
              </Button>
            </form>
          </>
        )}

        {d.name !== '' && (
          <div className="rounded border border-rule px-2.5 py-2">
            <div className="flex items-center justify-between gap-2">
              <span className="truncate font-mono-ferry text-[12px] text-ink">{d.name}</span>
              <StateChip state={d.state} />
            </div>
            {d.state === 'issuing' && (
              <p className="mt-1.5 text-ink-2">Getting a certificate from Let’s Encrypt. This usually takes under a minute.</p>
            )}
            {d.state === 'active' && (
              <p className="mt-1.5 text-ink-2">
                Live at{' '}
                <a href={d.url} target="_blank" rel="noreferrer" className="text-ink underline underline-offset-2">
                  {d.url}
                </a>
                .{d.not_after && <> The certificate renews by itself (current one valid until {new Date(d.not_after).toLocaleDateString()}).</>}
              </p>
            )}
            {d.state === 'error' && d.error && <p className="mt-1.5 text-danger">{d.error}</p>}
            {d.warning && d.state !== 'error' && <p className="mt-1.5 text-ink-3">{d.warning}</p>}
            <div className="mt-2 flex gap-1.5">
              {d.state === 'error' && (
                <Button size="sm" onClick={() => void submit(d.name, true)} disabled={busy}>
                  Retry
                </Button>
              )}
              <Button size="sm" variant="danger" className={d.state === 'error' ? '' : '-ml-2'} onClick={() => void remove()} disabled={busy}>
                Remove domain
              </Button>
            </div>
          </div>
        )}

        {formError && (
          <div className="mt-2 rounded border border-rule px-2.5 py-2 text-ink">
            <p>{formError.message}</p>
            {formError.overridable && (
              <Button size="sm" className="mt-2" onClick={() => void submit(input, true)} disabled={busy}>
                Use it anyway
              </Button>
            )}
          </div>
        )}
      </section>
    </div>
  )
}

function UrlRow({ url }: { url: string }) {
  const [copied, setCopied] = useState(false)
  const timer = useRef<number>(undefined)
  useEffect(() => () => window.clearTimeout(timer.current), [])
  return (
    <li className="flex items-center gap-1 rounded border border-rule pl-2">
      <span className="min-w-0 flex-1 truncate font-mono-ferry text-[12px] text-ink">{url}</span>
      <button
        aria-label={`Copy ${url}`}
        className="grid h-7 w-7 place-items-center text-ink-2 hover:text-ink"
        onClick={() => {
          void navigator.clipboard?.writeText(url)
          setCopied(true)
          window.clearTimeout(timer.current)
          timer.current = window.setTimeout(() => setCopied(false), 1200)
        }}
      >
        {copied ? <Check size={13} /> : <Copy size={13} />}
      </button>
      <a aria-label={`Open ${url}`} href={url} target="_blank" rel="noreferrer" className="grid h-7 w-7 place-items-center text-ink-2 hover:text-ink">
        <ExternalLink size={13} />
      </a>
    </li>
  )
}

function StateChip({ state }: { state: AccessStatus['domain']['state'] }) {
  const map = {
    issuing: { label: 'Getting certificate', dot: 'bg-warn', spin: true },
    active: { label: 'Live', dot: 'bg-ok', spin: false },
    error: { label: 'Needs attention', dot: 'bg-danger', spin: false },
    '': { label: '', dot: '', spin: false },
  }[state]
  if (!map.label) return null
  return (
    <span className="flex shrink-0 items-center gap-1.5 text-[11.5px] text-ink-2">
      {map.spin ? <Loader2 size={11} className="animate-spin" /> : <span className={`h-1.5 w-1.5 rounded-full ${map.dot}`} />}
      {map.label}
    </span>
  )
}
