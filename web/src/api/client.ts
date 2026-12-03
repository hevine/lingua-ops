import type {
  Alert, BatchResult, EventItem, Graph, LogsResponse, Meta, Overview, Release, Sample,
  ServiceDetail, ServiceView,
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

async function request<T>(path: string, init: RequestInit = {}, attempt = 0): Promise<T> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 15000)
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
        return request<T>(path, init, attempt + 1)
      }
      throw new ApiError(res.status, payload.error?.code ?? 'request_failed', payload.error?.message ?? `请求失败（${res.status}）`)
    }
    return (payload.data ?? ({} as T)) as T
  } catch (err) {
    if (err instanceof ApiError) throw err
    if (attempt < 2 && !(err instanceof DOMException && err.name === 'AbortError')) {
      await delay(280 * 2 ** attempt)
      return request<T>(path, init, attempt + 1)
    }
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw new ApiError(0, 'timeout', '请求超时，请检查服务是否在运行')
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
  action: (id: string, action: 'start' | 'stop' | 'restart') =>
    request<ServiceView>(`/api/services/${id}/${action}`, { method: 'POST' }),
  batch: (action: 'start-all' | 'stop-all') =>
    request<BatchResult>(`/api/services/${action}`, { method: 'POST' }),
  createService: (body: Partial<ServiceView>) =>
    request<ServiceView>('/api/services', { method: 'POST', body: JSON.stringify(body) }),
  patchService: (id: string, body: Record<string, unknown>) =>
    request<ServiceView>(`/api/services/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteService: (id: string) => request<{ deleted: boolean }>(`/api/services/${id}`, { method: 'DELETE' }),
}

export function streamUrl(): string {
  const token = getToken()
  const qs = token ? `?token=${encodeURIComponent(token)}` : ''
  return `${BASE}/api/stream${qs}`
}
