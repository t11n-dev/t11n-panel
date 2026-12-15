// Fetch wrapper: sends the CSRF token on every state-changing request and
// redirects to the login page when the session expires.

let csrf = ''
let onUnauthorized: () => void = () => {}

export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public data: Record<string, unknown> = {},
  ) {
    super(message)
  }
}

type Method = 'GET' | 'POST' | 'PUT' | 'DELETE'

export async function api<T = unknown>(path: string, init: { method?: Method; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
  const method = init.method ?? 'GET'
  const headers: Record<string, string> = {}
  if (init.body !== undefined) headers['Content-Type'] = 'application/json'
  if (method !== 'GET') headers['X-CSRF-Token'] = csrf
  const res = await fetch('/api' + path, {
    method,
    headers,
    credentials: 'same-origin',
    signal: init.signal,
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
  })
  const data = (await res.json().catch(() => ({}))) as Record<string, unknown>
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/auth/')) onUnauthorized()
    throw new ApiError(res.status, (data.error as string) ?? res.statusText, data)
  }
  return data as T
}

export const get = <T>(path: string, signal?: AbortSignal) => api<T>(path, { signal })
export const post = <T = { ok: boolean }>(path: string, body?: unknown) => api<T>(path, { method: 'POST', body: body ?? {} })
export const put = <T = { ok: boolean }>(path: string, body?: unknown) => api<T>(path, { method: 'PUT', body })
export const del = <T = { ok: boolean }>(path: string) => api<T>(path, { method: 'DELETE' })

export const q = (params: Record<string, string | number | boolean | undefined>) =>
  '?' +
  Object.entries(params)
    .filter(([, v]) => v !== undefined && v !== '')
    .map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`)
    .join('&')

export interface Me {
  username: string
  csrf: string
  totp?: boolean
  sessions?: number
  version?: string
}

export async function login(username: string, password: string, code?: string): Promise<Me> {
  const me = await api<Me>('/auth/login', { method: 'POST', body: { username, password, code } })
  csrf = me.csrf
  return me
}

export async function fetchMe(): Promise<Me | null> {
  try {
    const me = await api<Me>('/auth/me')
    csrf = me.csrf
    return me
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) return null
    throw e
  }
}

export async function logout() {
  await post('/auth/logout')
  csrf = ''
}

/** Upload files with progress (multipart → /api/files/upload). */
export function upload(dir: string, files: File[], overwrite: boolean, onProgress: (pct: number) => void): Promise<void> {
  return new Promise((resolve, reject) => {
    const fd = new FormData()
    for (const f of files) fd.append('file', f, f.name)
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/files/upload' + q({ path: dir, overwrite: overwrite ? 1 : undefined }))
    xhr.setRequestHeader('X-CSRF-Token', csrf)
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(Math.round((e.loaded / e.total) * 100))
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve()
      else {
        let msg = xhr.statusText
        try {
          msg = JSON.parse(xhr.responseText).error ?? msg
        } catch {
          /* not json */
        }
        reject(new ApiError(xhr.status, msg))
      }
    }
    xhr.onerror = () => reject(new ApiError(0, 'network error'))
    xhr.send(fd)
  })
}

/** Download via a hidden link (the session cookie authenticates it). */
export function download(path: string) {
  const a = document.createElement('a')
  a.href = '/api' + path
  a.rel = 'noopener'
  document.body.appendChild(a)
  a.click()
  a.remove()
}

/** Subscribe to an SSE endpoint; returns a close function. */
export function stream(path: string, onLine: (line: string) => void, onDone?: (data: unknown) => void): () => void {
  const es = new EventSource('/api' + path)
  es.addEventListener('log', (ev) => onLine(JSON.parse((ev as MessageEvent).data)))
  es.addEventListener('done', (ev) => {
    es.close()
    onDone?.(JSON.parse((ev as MessageEvent).data || 'null'))
  })
  es.onerror = () => {
    if (es.readyState === EventSource.CLOSED) onDone?.(null)
  }
  return () => es.close()
}

// --- formatting ----------------------------------------------------------

export function formatBytes(n: number | undefined, digits = 1): string {
  if (!n || n < 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024
    i++
  }
  return `${n.toFixed(i ? digits : 0)} ${units[i]}`
}

export function formatDuration(sec: number): string {
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : `${m}m`
}

export function timeAgo(ts: number | string | undefined, lang = 'en'): string {
  if (!ts) return '—'
  const t = typeof ts === 'number' ? ts * 1000 : Date.parse(ts)
  if (!t || Number.isNaN(t)) return '—'
  const s = Math.round((Date.now() - t) / 1000)
  const rtf = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' })
  if (Math.abs(s) < 60) return rtf.format(-s, 'second')
  if (Math.abs(s) < 3600) return rtf.format(-Math.round(s / 60), 'minute')
  if (Math.abs(s) < 86400) return rtf.format(-Math.round(s / 3600), 'hour')
  return rtf.format(-Math.round(s / 86400), 'day')
}

export function formatDate(ts: number | string | undefined): string {
  if (!ts) return '—'
  const d = typeof ts === 'number' ? new Date(ts * 1000) : new Date(ts)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString()
}

export async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const ta = document.createElement('textarea')
    ta.value = text
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    ta.remove()
  }
}

/** True when tag a (e.g. v0.3.1) is newer than b. */
export function newerVersion(a: string | undefined, b: string | undefined): boolean {
  const p = (v?: string) => (v ?? '').replace(/^v/, '').split(/[.-]/).slice(0, 3).map((x) => parseInt(x, 10) || 0)
  if (!a || !b || !/^v?\d/.test(b)) return false
  const [x, y] = [p(a), p(b)]
  for (let i = 0; i < 3; i++) if (x[i]! !== y[i]!) return x[i]! > y[i]!
  return false
}

export const toMs = (ts: number | string | undefined) => (typeof ts === 'number' ? ts * 1000 : ts ? Date.parse(ts) : NaN)
