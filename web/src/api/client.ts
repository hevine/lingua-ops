import type {
  Alert, BatchResult, DeployJob, DeployJobsResponse, DeployScope, DeployTargetsResponse,
  DispatchResponse, EventItem, Graph, LogsResponse, Meta, Overview, PoolLine,
  PoolPack, PoolProject, PoolProvider, PoolStats, PoolAuditRecord, PoolTestResult, PoolTrashEntry,
  PoolGates, PoolPriceEntry, PoolKeySlot, LangutvCostReport, VideoQuotaReport,
  Release, Sample, ServiceDetail, ServiceView,
} from './types'

const BASE = (import.meta.env.VITE_API_BASE as string | undefined) ?? ''
const TOKEN_KEY = 'lingua.ops.token'

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export function getToken(): string {
  return sessionStorage.getItem(TOKEN_KEY) ?? ''
}

export function setToken(token: string) {
  if (token) sessionStorage.setItem(TOKEN_KEY, token)
  else sessionStorage.removeItem(TOKEN_KEY)
}

interface Envelope<T> {
  data?: T
  error?: { code: string; message: string }
}

async function request<T>(path: string, init: RequestInit = {}, attempt = 0, timeoutMs = 15000): Promise<T> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeoutMs)
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body) headers.set('Content-Type', 'application/json')
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)

  try {
    const res = await fetch(`${BASE}${path}`, { ...init, headers, signal: controller.signal })
    const text = await res.text()
    const payload: Envelope<T> = text ? JSON.parse(text) : {}

    if (!res.ok) {
      // 4xx is a contract problem: retrying would only repeat the mistake.
      if (res.status >= 500 && attempt < 3) {
        await delay(280 * 2 ** attempt)
        return request<T>(path, init, attempt + 1, timeoutMs)
      }
      throw new ApiError(res.status, payload.error?.code ?? 'request_failed', payload.error?.message ?? `请求失败（${res.status}）`)
    }
    return (payload.data ?? ({} as T)) as T
  } catch (err) {
    if (err instanceof ApiError) throw err
    if (attempt < 2 && !(err instanceof DOMException && err.name === 'AbortError')) {
      await delay(280 * 2 ** attempt)
      return request<T>(path, init, attempt + 1, timeoutMs)
    }
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw new ApiError(0, 'timeout', `请求超时（${Math.round(timeoutMs / 1000)}s），请检查服务是否在运行`)
    }
    throw new ApiError(0, 'offline', '无法连接服务台，请确认服务端已启动')
  } finally {
    clearTimeout(timer)
  }
}

const delay = (ms: number) => new Promise((r) => setTimeout(r, ms))

export const api = {
  overview: () => request<Overview>('/api/overview'),
  meta: () => request<Meta>('/api/meta'),
  services: () => request<{ services: ServiceView[]; total: number }>('/api/services'),
  service: (id: string) => request<ServiceView>(`/api/services/${id}`),
  detail: (id: string) => request<ServiceDetail>(`/api/services/${id}/detail`),
  metrics: (id: string, window: string) =>
    request<{ samples: Sample[]; window: string; raw: number }>(`/api/services/${id}/metrics?window=${window}`),
  logs: (id: string, params: { date?: string; level?: string; q?: string; limit?: number }) => {
    const qs = new URLSearchParams()
    if (params.date) qs.set('date', params.date)
    if (params.level) qs.set('level', params.level)
    if (params.q) qs.set('q', params.q)
    qs.set('limit', String(params.limit ?? 300))
    return request<LogsResponse>(`/api/services/${id}/logs?${qs.toString()}`)
  },
  graph: () => request<Graph>('/api/graph'),
  events: (limit = 80) => request<{ events: EventItem[] }>(`/api/events?limit=${limit}`),
  alerts: () => request<{ alerts: Alert[] }>('/api/alerts'),
  releases: (limit = 40) => request<{ releases: Release[] }>(`/api/releases?limit=${limit}`),
  createRelease: (body: { serviceId: string; version: string; env?: string; author?: string; note?: string }) =>
    request<Release>('/api/releases', { method: 'POST', body: JSON.stringify(body) }),
  rollback: (id: string) => request<Release>(`/api/releases/${id}/rollback`, { method: 'POST' }),
  // ---- 一键上线 ----
  deployTargets: () => request<DeployTargetsResponse>('/api/deploy/targets'),
  deployJobs: (limit = 40) => request<DeployJobsResponse>(`/api/deploy/jobs?limit=${limit}`),
  deployJob: (id: string) => request<DeployJob>(`/api/deploy/jobs/${id}`),
  runDeploy: (body: { targetId: string; scope: DeployScope; version?: string; author?: string; note?: string }) =>
    request<DeployJob>('/api/deploy/run', { method: 'POST', body: JSON.stringify(body) }),
  action: (id: string, action: 'start' | 'stop' | 'restart') =>
    request<ServiceView>(`/api/services/${id}/${action}`, { method: 'POST' }),
  batch: (action: 'start-all' | 'stop-all') =>
    request<BatchResult>(`/api/services/${action}`, { method: 'POST' }),
  createService: (body: Partial<ServiceView>) =>
    request<ServiceView>('/api/services', { method: 'POST', body: JSON.stringify(body) }),
  patchService: (id: string, body: Record<string, unknown>) =>
    request<ServiceView>(`/api/services/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteService: (id: string) => request<{ deleted: boolean }>(`/api/services/${id}`, { method: 'DELETE' }),
  // ---- 模型池（面板编辑入口；dispatch/usage/failure 走项目令牌，不经面板） ----
  poolProviders: () => request<{ providers: PoolProvider[] }>('/api/pool/providers'),
  poolAddProvider: (body: Record<string, unknown>) =>
    request<PoolProvider>('/api/pool/providers', { method: 'POST', body: JSON.stringify(body) }),
  poolPatchProvider: (id: string, body: Record<string, unknown>) =>
    request<PoolProvider>(`/api/pool/providers/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  poolSetProviderKey: (id: string, apiKey: string) =>
    request<PoolProvider>(`/api/pool/providers/${id}/key`, { method: 'PUT', body: JSON.stringify({ apiKey }) }),
  poolKeySlots: (id: string) =>
    request<{ slots: PoolKeySlot[] }>(`/api/pool/providers/${id}/key-slots`),
  poolApplyKeySlots: (id: string, slots: Record<string, string>, withStandby: boolean) =>
    request<{ slots: PoolKeySlot[] }>(`/api/pool/providers/${id}/key-slots`, {
      method: 'PUT', body: JSON.stringify({ slots, withStandby }),
    }),
  poolDeleteProvider: (id: string) => request<{ deleted: boolean }>(`/api/pool/providers/${id}`, { method: 'DELETE' }),
  poolTestLine: (id: string, generate = false) =>
    // 探针服务端分级超时：连接 5s + 首字节 30s + 总时长 120s，前端必须比服务端更宽容，
    // 否则慢模型（思考模型/海外链）还没返回就被前端 15s 中断，误报「请求超时」。
    request<PoolTestResult>(`/api/pool/lines/${id}/test`, { method: 'POST', body: JSON.stringify({ generate }) }, 0, 135000),
  poolLines: () => request<{ lines: PoolLine[] }>('/api/pool/lines'),
  poolAddLine: (body: Record<string, unknown>) =>
    request<PoolLine>('/api/pool/lines', { method: 'POST', body: JSON.stringify(body) }),
  poolPatchLine: (id: string, body: Record<string, unknown>) =>
    request<PoolLine>(`/api/pool/lines/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  poolDeleteLine: (id: string) => request<{ deleted: boolean }>(`/api/pool/lines/${id}`, { method: 'DELETE' }),
  poolResetLine: (id: string) => request<PoolLine>(`/api/pool/lines/${id}/reset`, { method: 'POST' }),
  poolReorderLines: (ids: string[]) =>
    request<{ lines: PoolLine[] }>('/api/pool/lines/reorder', { method: 'POST', body: JSON.stringify({ ids }) }),
  poolPacks: () => request<{ packs: PoolPack[] }>('/api/pool/packs'),
  poolAddPack: (body: Record<string, unknown>) =>
    request<PoolPack>('/api/pool/packs', { method: 'POST', body: JSON.stringify(body) }),
  poolPatchPack: (id: string, body: Record<string, unknown>) =>
    request<PoolPack>(`/api/pool/packs/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  poolDeletePack: (id: string) => request<{ deleted: boolean }>(`/api/pool/packs/${id}`, { method: 'DELETE' }),
  poolProjects: () => request<{ projects: PoolProject[] }>('/api/pool/projects'),
  poolAddProject: (id: string) =>
    request<{ id: string; token: string }>('/api/pool/projects', { method: 'POST', body: JSON.stringify({ id }) }),
  poolPatchProject: (id: string, body: Record<string, unknown>) =>
    request<{ id: string; updated: boolean }>(`/api/pool/projects/${id}`, {
      method: 'PATCH', body: JSON.stringify(body),
    }),
  poolDeleteProject: (id: string) => request<{ deleted: boolean }>(`/api/pool/projects/${id}`, { method: 'DELETE' }),
  poolStats: (days = 14) => request<PoolStats>(`/api/pool/stats?days=${days}`),
  /** 资源域并发水位（vendor:modelType:tier 只读快照） */
  poolGates: () => request<PoolGates>('/api/pool/gates'),
  // ---- LanguTV 成本管理（价格表 + 成本聚合） ----
  poolPrices: () => request<{ prices: PoolPriceEntry[] }>('/api/pool/prices'),
  poolSavePrices: (prices: PoolPriceEntry[]) =>
    request<{ prices: PoolPriceEntry[] }>('/api/pool/prices', { method: 'PUT', body: JSON.stringify({ prices }) }),
  poolCost: (days = 30, groupBy = 'node', project = 'langutv') =>
    request<LangutvCostReport>(`/api/pool/cost?days=${days}&groupBy=${groupBy}&project=${encodeURIComponent(project)}`),
  /** 视频套餐水位（LanguTV 月度账本，读盘，轮询即可做到实时） */
  poolVideoQuota: () => request<VideoQuotaReport>('/api/pool/video-quota'),
  // entries 可能是 null：Go 的 nil slice 会序列化成 null，调用方必须自己收敛成 []
  poolTrash: () => request<{ entries: PoolTrashEntry[] | null; readOnly: boolean }>('/api/pool/trash'),
  poolRestore: (kind: string, id: string) =>
    request<{ restored: boolean }>(`/api/pool/trash/${kind}/${id}/restore`, { method: 'POST' }),
  poolPurge: (kind: string, id: string) =>
    request<{ purged: boolean }>(`/api/pool/trash/${kind}/${id}`, { method: 'DELETE' }),
  poolAudit: (limit = 100) => request<{ records: PoolAuditRecord[] }>(`/api/pool/audit?limit=${limit}`),
  poolDispatchProbe: (projectToken: string, project: string, profile = 'balanced') => {
    const qs = new URLSearchParams({ project, profile })
    return request<DispatchResponse>(`/api/pool/dispatch?${qs.toString()}`, {
      headers: { Authorization: `Bearer ${projectToken}` },
    })
  },
}

export function streamUrl(): string {
  const token = getToken()
  const qs = token ? `?token=${encodeURIComponent(token)}` : ''
  return `${BASE}/api/stream${qs}`
}
