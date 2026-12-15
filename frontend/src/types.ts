export interface EnvVar { key: string; value: string }
export interface AppSpec {
  name: string
  runtime: string
  version: string
  command: string
  port: number
  env: EnvVar[]
  memory_mb: number
  cpu_percent: number
  repo: string
  branch: string
  build: string
}
export interface AppStatus { name: string; state: string; sub: string; pid: number; memory: number; cpu_nanos: number; since: string; restarts: number; current: string }
export interface AppItem { id: number; spec: AppSpec; created_at: string; updated_at: string; status?: AppStatus; webhook?: string }
export interface Release { name: string; current: boolean; created: string; commit: string }
export interface Deploy { id: number; app: string; trigger: string; status: string; task_id: string; log?: string; started_at: string; finished_at?: string }
export interface SiteSpec {
  name: string
  domains: string[]
  type: 'proxy' | 'static' | 'php'
  upstream: string
  root: string
  php_version: string
  ssl: boolean
  force_https: boolean
  max_body_mb: number
}
export interface SiteItem { id: number; spec: SiteSpec; created_at: string; updated_at: string; cert?: { domains: string[]; email: string; not_after: string }; dir?: string }
export interface RtVersion { version: string; path: string }

export const emptyApp = (): AppSpec => ({
  name: '', runtime: 'node', version: '', command: '', port: 3000, env: [], memory_mb: 0, cpu_percent: 0,
  repo: '', branch: 'main', build: '',
})
