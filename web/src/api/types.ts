export type Kind = 'edge' | 'backend' | 'model' | 'asr' | 'storage' | 'worker'
export type Mode = 'managed' | 'observed' | 'demo'
export type Status = 'running' | 'starting' | 'stopping' | 'stopped' | 'degraded' | 'crashed' | 'unknown'
export type Severity = 'critical' | 'warning' | 'info'

export interface Health {
  state: 'ok' | 'fail' | 'unknown'
  message?: string
  latencyMs?: number
  checkedAt: string
}

export interface Runtime {
  serviceId: string
  status: Status
  pid: number
  startedAt?: string
  uptimeSec: number
  cpu: number
  memBytes: number
  memPercent: number
  threads: number
  restarts: number
  health: Health
  dataSource: 'process' | 'probe' | 'sim' | 'cgroup' | 'cadvisor' | 'procfs' | 'unavailable' | string
  lastError?: string
  updatedAt: string
}

export interface Service {
  id: string
  name: string
  kind: Kind
  group: string
  description: string
  owner: string
  tier: number
  mode: Mode
  cwd: string
  command?: string
  args?: string[]
  env?: Record<string, string>
  port?: number
  healthPath?: string
  healthHost?: string
  container?: string
  logSource?: 'file' | 'stdout' | string
  pid?: number
  logPath?: string
  repoUrl?: string
  branch?: string
  version: string
  prevVersion?: string
  dependsOn: string[]
  tags?: string[]
  autoStart: boolean
  createdAt: string
  updatedAt: string
}

export interface ServiceView extends Service {
  runtime: Runtime
  dependents: string[]
}

export interface Sample {
  t: number
  cpu: number
  mem: number
  memPct: number
  threads: number
  latencyMs?: number
  status: Status
  source?: string
}

export interface Alert {
  id: string
  serviceId: string
  serviceName: string
  rule: string
  severity: Severity
  title: string
  detail: string
  startedAt: string
}

export interface EventItem {
  id: string
  serviceId?: string
  serviceName?: string
  type: string
  severity: Severity
  message: string
  at: string
  meta?: Record<string, unknown>
}

export interface ReleaseStep {
  key: string
  label: string
  status: 'pending' | 'running' | 'success' | 'failed' | 'skipped'
  detail?: string
  startedAt?: string
  finishedAt?: string
  durationMs: number
}

export interface Release {
  id: string
  serviceId: string
  serviceName: string
  version: string
  prevVersion?: string
  env: string
  status: string
  commit: string
  author: string
  note?: string
  startedAt: string
  finishedAt?: string
  steps: ReleaseStep[]
}

export interface Counts {
  total: number
  running: number
  degraded: number
  stopped: number
  crashed: number
  managed: number
  observed: number
  demo: number
}

export interface Resources {
  cpuPercent: number
  load1: number
  memUsedBytes: number
  /** Instance usable memory cap (cgroup limit when containerised). */
  memTotalBytes: number
  diskUsedPercent: number
  /** Cores this instance may use, not the host core count. */
  cpuCores: number
  /** Cgroup memory limit; 0 means unlimited. */
  memLimitBytes?: number
  /** Exact CPU quota (e.g. 0.5); 0 means no quota. */
  cpuQuotaCores?: number
  scope: 'host' | 'container' | 'pod' | string
}

export interface SourceMeta {
  kind: 'cadvisor' | 'cgroup-v2' | 'cgroup-v1' | 'host' | 'unavailable' | string
  scope: 'host' | 'container' | 'pod' | 'unknown' | string
  confidence: 'measured' | 'estimated' | 'stale' | 'none' | string
  stale: boolean
  error?: string
  sampledAt: string
}

export interface Overview {
  generatedAt: string
  counts: Counts
  resources: Resources
  sourceMeta: SourceMeta
  serviceCpu: number
  serviceMem: number
  alerts: Alert[]
  events: EventItem[]
  activeRelease: number
  uptimeSec: number
  host: string
}

export interface Tick {
  at: string
  services: Runtime[]
  counts: Counts
  resources: Resources
  sourceMeta: SourceMeta
  serviceCpu: number
  serviceMem: number
  alerts: Alert[]
  sparks?: Record<string, number[]>
}

export interface GraphNode {
  id: string
  name: string
  kind: Kind
  group: string
  tier: number
  status: Status
  port?: number
  dependents: number
  mode: Mode
}

export interface GraphEdge {
  from: string
  to: string
}

export interface Graph {
  nodes: GraphNode[]
  edges: GraphEdge[]
}

export interface LogLine {
  at: string
  level: string
  source?: string
  message: string
}

export interface ServiceDetail {
  service: ServiceView
  metrics: Sample[]
  alerts: Alert[]
  events: EventItem[]
  releases: Release[]
  logsPreview: LogLine[]
  logSource: string
  impact: Service[]
}

export interface Meta {
  env: string
  registry: string
  dataDir: string
  intervalSec: number
  readOnly: boolean
  synthetic: boolean
  retention: number
  authRequired: boolean
  metricsSource?: string
  hostProvider?: string
  serviceProvider?: string
  cgroupRoot?: string
  cadvisorUrl?: string
  sourceMeta?: SourceMeta
}

export interface BatchOpResult {
  serviceId: string
  serviceName: string
  mode: Mode
  outcome: 'started' | 'stopped' | 'skipped' | 'failed'
  detail?: string
}

export interface BatchResult {
  action: 'start-all' | 'stop-all'
  total: number
  affected: number
  skipped: number
  failed: number
  results: BatchOpResult[]
}

export interface LogsResponse {
  lines: LogLine[]
  source: string
  date: string
  count: number
}
