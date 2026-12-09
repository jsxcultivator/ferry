import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { ApiError, setCsrfToken, setUnauthorizedHandler, authApi } from './api'

const originalFetch = global.fetch

describe('ApiError', () => {
  it('carries code, message and status', () => {
    const err = new ApiError('not_found', 'Not found', 404)
    expect(err.code).toBe('not_found')
    expect(err.message).toBe('Not found')
    expect(err.status).toBe(404)
  })
  it('carries conflict details', () => {
    const err = new ApiError('exists', 'Exists', 409, { conflicts: ['a.txt', 'b.txt'] })
    expect(err.conflicts).toEqual(['a.txt', 'b.txt'])
  })
})

describe('request error mapping', () => {
  beforeEach(() => {
    setCsrfToken('test-csrf')
  })
  afterEach(() => {
    global.fetch = originalFetch
    setUnauthorizedHandler(null)
  })

  it('throws a typed ApiError for a non-2xx JSON error response', async () => {
    global.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: { code: 'rate_limited', message: 'Too many attempts' } }), {
        status: 429,
        headers: { 'content-type': 'application/json', 'Retry-After': '30' },
      }),
    ) as unknown as typeof fetch

    await expect(authApi.login('a', 'b')).rejects.toMatchObject({
      code: 'rate_limited',
      message: 'Too many attempts',
      retryAfter: 30,
    })
  })

  it('calls the unauthorized handler on a 401', async () => {
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    global.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: { code: 'unauthorized', message: 'nope' } }), {
        status: 401,
        headers: { 'content-type': 'application/json' },
      }),
    ) as unknown as typeof fetch

    await expect(authApi.me()).rejects.toBeInstanceOf(ApiError)
    expect(handler).toHaveBeenCalled()
  })

  it('maps network failures to a network ApiError', async () => {
    global.fetch = vi.fn().mockRejectedValue(new TypeError('fetch failed')) as unknown as typeof fetch
    await expect(authApi.me()).rejects.toMatchObject({ code: 'network' })
  })

  it('sends the CSRF header on non-GET requests', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    global.fetch = fetchMock as unknown as typeof fetch
    await authApi.logout()
    const [, init] = fetchMock.mock.calls[0]
    expect((init.headers as Record<string, string>)['X-Ferry-CSRF']).toBe('test-csrf')
  })
})
