// Typed REST client for the Ferry API (docs/API.md). One function per
// endpoint, unified error shape, automatic CSRF header on non-GET/HEAD.

export type ErrorCode =
  | 'bad_request' | 'unauthorized' | 'totp_required' | 'forbidden' | 'csrf' | 'not_found'
  | 'conflict' | 'exists' | 'stale' | 'too_large' | 'rate_limited' | 'unsupported'
  | 'permission_denied' | 'outside_root' | 'not_a_directory' | 'is_a_directory'
  | 'not_empty' | 'binary' | 'disabled' | 'internal' | 'network'
  | 'domain_invalid' | 'domain_dns_missing' | 'domain_dns_mismatch' | 'domain_port_in_use'

export class ApiError extends Error {
  code: ErrorCode
  status: number
  retryAfter?: number
  conflicts?: string[]
  currentEtag?: string
  offset?: number
  overridable?: boolean

  constructor(code: ErrorCode, message: string, status: number, extra?: Record<string, unknown>) {
    super(message)
    this.code = code
    this.status = status
    if (extra) {
      this.retryAfter = extra.retryAfter as number | undefined
      this.conflicts = extra.conflicts as string[] | undefined
      this.currentEtag = extra.current_etag as string | undefined
      this.offset = extra.offset as number | undefined
      this.overridable = extra.overridable as boolean | undefined
    }
  }
}

let csrfToken = ''
export function setCsrfToken(token: string) {
  csrfToken = token
}
export function getCsrfToken() {
  return csrfToken
}

export type UnauthorizedHandler = () => void
let onUnauthorized: UnauthorizedHandler | null = null
export function setUnauthorizedHandler(fn: UnauthorizedHandler | null) {
  onUnauthorized = fn
}

interface RequestOptions {
  method?: string
  body?: unknown
  rawBody?: BodyInit
  query?: Record<string, string | number | boolean | string[] | undefined>
  signal?: AbortSignal
  headers?: Record<string, string>
}

function buildQuery(query?: RequestOptions['query']): string {
  if (!query) return ''
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined) continue
    if (Array.isArray(value)) {
      for (const v of value) params.append(key, String(v))
    } else {
      params.append(key, String(value))
    }
  }
  const s = params.toString()
  return s ? `?${s}` : ''
}

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const method = opts.method ?? 'GET'
  const headers: Record<string, string> = { ...opts.headers }
  let body: BodyInit | undefined
  if (opts.rawBody !== undefined) {
    body = opts.rawBody
  } else if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(opts.body)
  }
  if (method !== 'GET' && method !== 'HEAD' && csrfToken) {
    headers['X-Ferry-CSRF'] = csrfToken
  }

  let res: Response
  try {
    res = await fetch(`/api${path}${buildQuery(opts.query)}`, {
      method,
      headers,
      body,
      credentials: 'same-origin',
      signal: opts.signal,
    })
  } catch {
    throw new ApiError('network', 'Could not reach the server. Check your connection.', 0)
  }

  if (res.status === 204) {
    return undefined as T
  }

  const isJson = res.headers.get('content-type')?.includes('application/json')
  const payload = isJson ? await res.json().catch(() => null) : null

  if (!res.ok) {
    const err = payload?.error
    const code: ErrorCode = err?.code ?? 'internal'
    const message: string = err?.message ?? res.statusText ?? 'Something went wrong.'
    if (code === 'unauthorized' && onUnauthorized) onUnauthorized()
    const retryAfter = res.headers.get('Retry-After')
    throw new ApiError(code, message, res.status, {
      retryAfter: retryAfter ? Number(retryAfter) : undefined,
      conflicts: err?.conflicts,
      current_etag: err?.current_etag,
      offset: err?.offset,
      overridable: err?.overridable,
    })
  }

  return (payload ?? undefined) as T
}

// ---- Types -----------------------------------------------------------

export interface Entry {
  name: string
  path: string
  type: 'file' | 'dir' | 'symlink' | 'other'
  size: number
  mtime: string
  mode: string
  mode_str: string
  uid: number
  gid: number
  owner: string
  group: string
  hidden: boolean
  link_target: string
  link_type: string
  readable: boolean
  writable: boolean
  child_count?: number
}

export interface User {
  id: string
  username: string
  is_admin: boolean
  can_terminal: boolean
  read_only: boolean
  totp_enabled: boolean
  root_label: string
}

export interface MeResponse {
  user: User
  csrf: string
  capabilities: { terminal: boolean; chown: boolean }
  server: { version: string; hostname: string }
}

export interface LoginSuccess {
  user: User
  csrf: string
}
export interface LoginTotpRequired {
  totp_required: true
  challenge: string
}
export type LoginResult = LoginSuccess | LoginTotpRequired

export interface SessionInfo {
  id: string
  created_at: string
  last_seen_at: string
  expires_at: string
  ip: string
  user_agent: string
  current: boolean
}

export interface ListResponse {
  path: string
  entries: Entry[]
  total: number
  offset: number
  limit: number
  parent: string | null
  truncated?: boolean
}

export type ConflictMode = 'fail' | 'skip' | 'rename' | 'overwrite'

export interface OpResult {
  source: string
  dest: string | null
  status: 'ok' | 'skipped' | 'error'
  error: { code: ErrorCode; message: string } | null
}

export interface EditorOpenResponse {
  path: string
  content: string
  encoding: 'utf-8' | 'utf-8-bom' | 'latin-1'
  line_ending: 'lf' | 'crlf' | 'mixed' | 'none'
  etag: string
  size: number
  mtime: string
  writable: boolean
}

export interface EditorSaveResponse {
  etag: string
  mtime: string
  size: number
}

export interface Bookmark {
  id: string
  path: string
  label: string
  created_at: string
}

export interface RecentItem {
  path: string
  kind: 'file' | 'dir'
  opened_at: string
}

export interface TerminalSession {
  id: string
  shell: string
  title: string
  cwd_label: string
  created_at: string
  attached: boolean
  exited: boolean
}

export interface SystemInfo {
  hostname: string
  os: string
  kernel: string
  arch: string
  version: string
  go_version: string
  started_at: string
  process: { uid: number; gid: number; user: string; groups: string[] }
  root_label: string
  disk: { total: number; free: number; used: number }
}

// ---- Auth --------------------------------------------------------------

export const authApi = {
  login: (username: string, password: string) =>
    request<LoginResult>('/auth/login', { method: 'POST', body: { username, password } }),
  totp: (challenge: string, code: string) =>
    request<LoginSuccess>('/auth/totp', { method: 'POST', body: { challenge, code } }),
  logout: () => request<void>('/auth/logout', { method: 'POST' }),
  me: () => request<MeResponse>('/auth/me'),
  sessions: () => request<{ sessions: SessionInfo[] }>('/auth/sessions'),
  revokeSession: (id: string) => request<void>(`/auth/sessions/${id}`, { method: 'DELETE' }),
  changePassword: (current: string, next: string) =>
    request<void>('/auth/password', { method: 'POST', body: { current, new: next } }),
  totpSetup: () => request<{ secret: string; otpauth_url: string }>('/auth/totp/setup', { method: 'POST' }),
  totpEnable: (code: string) => request<void>('/auth/totp/enable', { method: 'POST', body: { code } }),
  totpDisable: (password: string, code: string) =>
    request<void>('/auth/totp/disable', { method: 'POST', body: { password, code } }),
}

// ---- Filesystem ----------------------------------------------------------

export const fsApi = {
  list: (params: { path: string; hidden?: boolean; sort?: string; order?: string; offset?: number; limit?: number }) =>
    request<ListResponse>('/fs/list', { query: { ...params, hidden: params.hidden ? 1 : 0 } }),
  stat: (path: string) => request<Entry>('/fs/stat', { query: { path } }),
  search: (params: { path: string; q: string; hidden?: boolean; limit?: number; content?: boolean }, signal?: AbortSignal) =>
    request<{ results: (Entry & { match?: { line: number; text: string } })[]; truncated: boolean; scanned: number; elapsed_ms: number }>(
      '/fs/search',
      { query: { ...params, hidden: params.hidden ? 1 : 0, content: params.content ? 1 : 0 }, signal },
    ),
  mkdir: (path: string) => request<Entry>('/fs/mkdir', { method: 'POST', body: { path } }),
  touch: (path: string) => request<Entry>('/fs/touch', { method: 'POST', body: { path } }),
  rename: (path: string, name: string) => request<Entry>('/fs/rename', { method: 'POST', body: { path, name } }),
  copy: (sources: string[], dest: string, conflict: ConflictMode = 'fail') =>
    request<{ results: OpResult[] }>('/fs/copy', { method: 'POST', body: { sources, dest, conflict } }),
  move: (sources: string[], dest: string, conflict: ConflictMode = 'fail') =>
    request<{ results: OpResult[] }>('/fs/move', { method: 'POST', body: { sources, dest, conflict } }),
  delete: (paths: string[]) => request<{ results: OpResult[] }>('/fs/delete', { method: 'POST', body: { paths } }),
  chmod: (path: string, mode: string, recursive = false) =>
    request<Entry>('/fs/chmod', { method: 'POST', body: { path, mode, recursive } }),
  chown: (path: string, owner: string, group: string, recursive = false) =>
    request<Entry>('/fs/chown', { method: 'POST', body: { path, owner, group, recursive } }),
  downloadUrl: (paths: string[]) => `/api/fs/download${buildQuery({ path: paths })}`,
  rawUrl: (path: string) => `/api/fs/raw${buildQuery({ path })}`,
  extract: (path: string, dest: string | null, conflict: ConflictMode = 'fail') =>
    request<{ dest: string; files: number; bytes: number }>('/fs/extract', { method: 'POST', body: { path, dest, conflict } }),
  compress: (paths: string[], dest: string, format: 'zip' | 'tar.gz') =>
    request<Entry>('/fs/compress', { method: 'POST', body: { paths, dest, format } }),
  disk: (path: string) => request<{ total: number; free: number; used: number; fs_path_label: string }>('/fs/disk', { query: { path } }),
}

// ---- Editor ----------------------------------------------------------

export const editorApi = {
  open: (path: string) => request<EditorOpenResponse>('/editor/open', { query: { path } }),
  save: (params: { path: string; content: string; etag: string | null; encoding: string; create?: boolean }) =>
    request<EditorSaveResponse>('/editor/save', { method: 'PUT', body: params }),
}

// ---- Uploads ----------------------------------------------------------

export const uploadApi = {
  create: (params: { dir: string; name: string; size: number; conflict: ConflictMode; mtime?: string }) =>
    request<{ id: string; name: string; chunk_size: number; offset: number }>('/uploads', { method: 'POST', body: params }),
  putChunk: (id: string, offset: number, chunk: Blob, signal?: AbortSignal) =>
    request<{ offset: number }>(`/uploads/${id}`, { method: 'PUT', query: { offset }, rawBody: chunk, signal }),
  status: (id: string) => request<{ id: string; offset: number; size: number }>(`/uploads/${id}`),
  complete: (id: string) => request<Entry>(`/uploads/${id}/complete`, { method: 'POST' }),
  cancel: (id: string) => request<void>(`/uploads/${id}`, { method: 'DELETE' }),
}

// ---- Terminal ----------------------------------------------------------

export const terminalApi = {
  shells: () => request<{ shells: string[]; default: string }>('/terminals/shells'),
  list: () => request<{ sessions: TerminalSession[] }>('/terminals'),
  create: (params: { shell?: string; cwd?: string; cols: number; rows: number }) =>
    request<TerminalSession>('/terminals', { method: 'POST', body: params }),
  close: (id: string) => request<void>(`/terminals/${id}`, { method: 'DELETE' }),
  wsUrl: (id: string) => {
    const proto = window.location.protocol === 'https:' ? 'wss' : 'ws'
    return `${proto}://${window.location.host}/api/terminals/${id}/ws`
  },
}

// ---- Prefs, bookmarks, recent -----------------------------------------

export interface Prefs {
  theme?: 'light' | 'dark' | 'system'
  view?: 'list' | 'grid'
  showHidden?: boolean
  compact?: boolean
  sort?: string
  order?: string
  uploadConcurrency?: number
  editor?: { fontSize?: number; wordWrap?: boolean; minimap?: boolean; autosave?: boolean; theme?: string; tabSize?: number }
  terminal?: { fontSize?: number }
}

export const prefsApi = {
  get: () => request<{ prefs: Prefs }>('/prefs'),
  set: (prefs: Prefs) => request<void>('/prefs', { method: 'PUT', body: { prefs } }),
}

export const bookmarksApi = {
  list: () => request<{ bookmarks: Bookmark[] }>('/bookmarks'),
  add: (path: string, label?: string) => request<Bookmark>('/bookmarks', { method: 'POST', body: { path, label } }),
  remove: (id: string) => request<void>(`/bookmarks/${id}`, { method: 'DELETE' }),
  rename: (id: string, label: string) => request<void>(`/bookmarks/${id}`, { method: 'PATCH', body: { label } }),
}

export const recentApi = {
  list: (limit = 30) => request<{ recent: RecentItem[] }>('/recent', { query: { limit } }),
  record: (path: string, kind: 'file' | 'dir') => request<void>('/recent', { method: 'POST', body: { path, kind } }),
  clear: () => request<void>('/recent', { method: 'DELETE' }),
}

export const systemApi = {
  info: () => request<SystemInfo>('/system'),
}

// ---- Access (admin) ----------------------------------------------------

export type DomainState = '' | 'issuing' | 'active' | 'error'

export interface AccessStatus {
  mode: 'off' | 'self-signed' | 'files'
  addr: string
  urls: string[]
  public_ips: string[]
  fingerprint?: string
  domain: {
    name: string
    state: DomainState
    error?: string
    warning?: string
    not_after?: string
    url?: string
  }
}

export const accessApi = {
  status: () => request<AccessStatus>('/access'),
  setDomain: (domain: string, force = false) =>
    request<AccessStatus>('/access/domain', { method: 'PUT', body: { domain, force } }),
  clearDomain: () => request<AccessStatus>('/access/domain', { method: 'DELETE' }),
}

// ---- Health (unauthenticated) ------------------------------------------

export const healthApi = {
  check: async (): Promise<{ status: string; version: string }> => {
    const res = await fetch('/healthz', { credentials: 'same-origin' })
    if (!res.ok) throw new Error('unreachable')
    return res.json()
  },
}
