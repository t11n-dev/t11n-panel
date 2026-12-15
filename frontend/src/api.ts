// Thin fetch wrapper: sends the CSRF token on every state-changing request.

let csrf = ''

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message)
  }
}

export async function api<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const method = init.method ?? 'GET'
  const headers: Record<string, string> = {}
  if (init.body !== undefined) headers['Content-Type'] = 'application/json'
  if (method !== 'GET') headers['X-CSRF-Token'] = csrf
  const res = await fetch('/api' + path, {
    method,
    headers,
    credentials: 'same-origin',
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(res.status, (data as { error?: string }).error ?? res.statusText)
  return data as T
}

export interface Me {
  username: string
  csrf: string
}

export async function login(username: string, password: string): Promise<Me> {
  const me = await api<Me>('/auth/login', { method: 'POST', body: { username, password } })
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
  await api('/auth/logout', { method: 'POST' })
  csrf = ''
}

// --- types mirrored from Go ---------------------------------------------

export interface SysInfo {
  hostname: string
  os: string
  platform: string
  platform_version: string
  kernel: string
  arch: string
  cpu_model: string
  cpu_cores: number
  boot_time: number
}

export interface Usage {
  total: number
  used: number
  percent: number
}

export interface SysStats {
  cpu_percent: number
  load: [number, number, number]
  mem: Usage
  swap: Usage
  disk: Usage
  net_rx: number
  net_tx: number
  uptime: number
}

export interface RuntimeInfo {
  name: string
  title: string
  backend: string
  available: boolean
  hint?: string
}

export interface RuntimeVersion {
  version: string
  path?: string
}

export interface Task {
  id: string
  title: string
  status: 'running' | 'success' | 'failed'
  error?: string
}

export function formatBytes(n: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024
    i++
  }
  return `${n.toFixed(i ? 1 : 0)} ${units[i]}`
}

export function formatDuration(sec: number): string {
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : `${m}m`
}
