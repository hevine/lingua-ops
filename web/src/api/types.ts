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

// ---- 一键上线 ----
export interface DeployScope {
  code: boolean
  sdk: boolean
  data: boolean
  env: boolean
}

export interface DeploySources {
  repoDir: string
  sdkRoot: string
  dataDir: string
  envFile: string
}

export interface DeployTarget {
  id: string
  name: string
  description?: string
  host: string
  user: string
  appUser: string
  port: number
  appDir: string
  repoUrl?: string
  branch?: string
  domain?: string
  email?: string
  enableTls: boolean
  scope: DeployScope
  sources: DeploySources
  sshKey?: string
}

export interface DeployStep {
  key: string
  label: string
  status: 'pending' | 'running' | 'success' | 'failed' | 'skipped'
  detail?: string
  output?: string
  startedAt?: string
  finishedAt?: string
  durationMs: number
}

export interface DeployJob {
  id: string
  targetId: string
  targetName: string
  version: string
  scope: DeployScope
  dryRun?: boolean
  status: string
  author: string
  note?: string
  steps: DeployStep[]
  startedAt: string
  finishedAt?: string
}

export interface DeployTargetsResponse {
  targets: DeployTarget[]
  dryRun: boolean
}

export interface DeployJobsResponse {
  jobs: DeployJob[]
  active: number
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

// ---- 模型池（治理台是数据权威） ----------------------------------------------

export type LineStatus = 'ready' | 'cooling' | 'exhausted' | 'invalid'
export type PoolModality = 'llm' | 'embedding' | 'tts' | 'asr' | 'image' | 'video' | '3d' | 'omni' | 'reranker'
export type PoolUnit = 'token' | 'char' | 'second' | 'minute' | 'image' | 'request'

export interface PoolProvider {
  id: string
  name: string
  protocol: 'openai' | 'ark' | string
  baseUrl: string
  keyMasked: string
  keyFingerprint: string
  enabled: boolean
  createdAt: string
  updatedAt: string
  hasKey: boolean
}

export interface PoolTestResult {
  ok: boolean
  modality: PoolModality | string
  latencyMs: number
  summary: string
  at: string
}

export interface PoolLine {
  id: string
  label: string
  providerId: string
  baseUrl: string
  model: string
  keyMasked: string
  keyFingerprint: string
  modality: PoolModality | string
  jsonMode: boolean
  timeoutMs: number
  priority: number
  enabled: boolean
  status: LineStatus
  cooldownUntil: string | null
  failCount: number
  successCount: number
  lastError: string
  lastErrorAt: string | null
  lastUsedAt: string | null
  lastTest: PoolTestResult | null
  createdAt: string
  updatedAt: string
  hasKey: boolean
  keySource: 'line' | 'provider' | 'none' | string
  fundingMode?: string
  packStopped: boolean
  urgentExpiryMs: number
  /** 沙箱线路只对沙箱项目可见，生产项目永不调度到它 */
  sandbox?: boolean
  /** 用途隔离的 Key-5 热备线路：低优先级，主力冷却时接管 */
  standby?: boolean
  standbyFor?: string
  /** 调用适配参数：protocol=dashscope 表示走 DashScope 原生 /api/v1 方言 */
  params?: Record<string, string | number | boolean>
}

/** 平台 5 个用途 Key 槽位的当前落位（只有掩码与指纹，无明文） */
export interface PoolKeySlot {
  slot: 'main' | 'omni' | 'generation' | 'voice' | 'standby' | string
  name: string
  purpose: string
  modalities: string[]
  configured: boolean
  source?: 'line' | 'provider' | 'none' | string
  masked?: string
  fingerprint?: string
  lines: number
  standbyLines: number
}

export interface PoolPack {
  id: string
  label: string
  providerId: string
  model: string
  unit: PoolUnit | string
  modality: PoolModality | string
  initialTokens: number
  snapshotAt: string
  expiresAt: string
  note: string
  enabled: boolean
  createdAt: string
  updatedAt: string
  usedTokens: number
  remainingTokens: number
  daysLeft: number
  expired: boolean
  urgent: boolean
  modelStopped: boolean
}

export interface PoolProject {
  id: string
  /** 治理台开关：关闭后该调用方的令牌仍有效，但 dispatch/usage/failure 一律 403 */
  allowDispatch: boolean
  createdAt: string
  /** 沙箱项目只拿沙箱线路，失败不挂生产冷却 */
  sandbox?: boolean
  /** 线路白名单；空数组表示不限制 */
  allowedLineIds?: string[]
}

export interface DispatchCandidate {
  keyId: string
  label: string
  providerId: string
  baseUrl: string
  model: string
  jsonMode: boolean
  timeoutMs: number
}

export interface DispatchResponse {
  lines: DispatchCandidate[]
  stoppedModels: string[]
  leaseId: string
  ttlMs: number
}

/** 资源域水位（二维隔离：vendor:modelType:tier 的并发许可占用） */
export interface PoolResourceGate {
  key: string
  vendor: string
  type: string
  tier: 'fast' | 'slow'
  capacity: number
  inUse: number
}

/** 测通故障域快照（vendor:modelType:modelId） */
export interface PoolProbeGate {
  key: string
  vendor: string
  type: string
  model: string
  capacity: number
  inUse: number
  inflight: string[]
}

export interface PoolGates {
  resources: PoolResourceGate[]
  probes: PoolProbeGate[]
  limits: Record<string, number>
}

export interface PoolStats {
  days: Array<{
    date: string
    promptTokens: number
    completionTokens: number
    totalTokens: number
    calls: number
    okCalls: number
    byProject: Record<string, number>
    byModel: Record<string, number>
    byKind: Record<string, number>
  }>
  summary: PoolStatsSummary
}

export interface PoolStatsSummary {
  totalTokens: number
  promptTokens: number
  completionTokens: number
  sandboxTokens: number
  calls: number
  okCalls: number
  successRate: number
  byProject: Record<string, number>
  byModel: Record<string, number>
  byLine: Record<string, number>
  byProvider: Record<string, number>
  byModality: Record<string, number>
  byTier: Record<string, number>
  byModelKind: Record<string, number>
  byKind: Record<string, number>
  byProjectKind: Record<string, Record<string, number>>
  latency: { avgMs: number; p50Ms: number; p95Ms: number; maxMs: number; samples: number }
}

/** 价格表一行：token 用 in/out 每百万价，其它单位用 perUnit 单价 */
export interface PoolPriceEntry {
  id: string
  model: string
  providerId?: string
  unit: string
  inputPerM: number
  outputPerM: number
  perUnit: number
  currency: string
  effectiveFrom: string
  /** 占位价（还没拿到官方报价）——页面必须标出来 */
  placeholder: boolean
  note?: string
}

/** 三列金额并列：等价成本（默认）/ 额度消耗 / 包外现金 */
export interface CostTotals {
  equivalentCost: number
  cashOut: number
  quotaTokens: number
  quotaUnits: Record<string, number>
  calls: number
  unpricedCalls: number
  placeholderCost: number
}

export interface LangutvCostReport {
  project: string
  aliases: string[]
  days: number
  groupBy: string
  generatedAt: string
  summary: CostTotals
  rows: Array<CostTotals & { key: string; label: string }>
  daysTrend: Array<{ date: string; equivalentCost: number; quotaTokens: number; calls: number }>
  image: Array<{
    model: string
    used: number
    capacity: number
    remaining: number
    dailyAvg: number
    projectedStopDate: string
  }>
  prices: PoolPriceEntry[]
  /** 「模型|单位」没有录入单价的，面板显示「待录入」，不计入合计 */
  missingPrices: string[]
}

/** 视频套餐水位：只读 LanguTV 的 .data/video-quota.json（AFP / Credits 双账本） */
export interface VideoQuotaAccount {
  used: number
  limit: number
  unit: string
}

export interface VideoModelUsage {
  model: string
  calls: number
  seconds: number
}

export interface VideoQuotaReport {
  configured: boolean
  reason?: string
  source?: string
  month?: string
  updatedAt?: string
  seedance: VideoQuotaAccount | null
  qwen: VideoQuotaAccount | null
  calls: number
  seconds: number
  byModel: VideoModelUsage[]
}

export interface PoolTrashEntry {
  kind: string
  id: string
  label: string
  data: unknown
  deletedAt: string
}

export interface PoolAuditRecord {
  at: string
  action: string
  kind: string
  id: string
  label: string
  snapshot?: unknown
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
