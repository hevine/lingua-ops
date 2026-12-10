import React, {
  createContext, useCallback, useContext, useEffect, useMemo, useRef, useState,
} from 'react'
import { api, ApiError, streamUrl } from '../api/client'
import type { DeployJob, EventItem, Overview, Release, Runtime, ServiceView, Tick } from '../api/types'

interface Toast {
  id: number
  text: string
  kind: 'success' | 'error' | 'info'
}

interface LiveState {
  services: ServiceView[]
  overview: Overview | null
  events: EventItem[]
  connected: boolean
  loading: boolean
  error: string | null
  lastTickAt: number | null
  cpuHistory: Record<string, number[]>
  memHistory: Record<string, number[]>
  liveReleases: Record<string, Release>
  liveDeploys: Record<string, DeployJob>
  toasts: Toast[]
  pushToast: (text: string, kind?: Toast['kind']) => void
  refresh: () => Promise<void>
  serviceById: (id: string) => ServiceView | undefined
}

const LiveContext = createContext<LiveState | null>(null)
const HISTORY = 80

export function LiveProvider({ children }: { children: React.ReactNode }) {
  const [services, setServices] = useState<ServiceView[]>([])
  const [overview, setOverview] = useState<Overview | null>(null)
  const [events, setEvents] = useState<EventItem[]>([])
  const [connected, setConnected] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [lastTickAt, setLastTickAt] = useState<number | null>(null)
  const [cpuHistory, setCpuHistory] = useState<Record<string, number[]>>({})
  const [memHistory, setMemHistory] = useState<Record<string, number[]>>({})
  const [liveReleases, setLiveReleases] = useState<Record<string, Release>>({})
  const [liveDeploys, setLiveDeploys] = useState<Record<string, DeployJob>>({})
  const [toasts, setToasts] = useState<Toast[]>([])
  const toastSeq = useRef(0)

  const pushToast = useCallback((text: string, kind: Toast['kind'] = 'info') => {
    const id = ++toastSeq.current
    setToasts((prev) => [...prev, { id, text, kind }])
    window.setTimeout(() => setToasts((prev) => prev.filter((t) => t.id !== id)), 4200)
  }, [])

  const load = useCallback(async () => {
    try {
      const [ov, svc, ev] = await Promise.all([api.overview(), api.services(), api.events(60)])
      setOverview(ov)
      setServices(svc.services ?? [])
      setEvents(ev.events ?? [])
      setError(null)
    } catch (err) {
      const e = err as ApiError
      setError(e.status === 403 ? '需要访问令牌，请到「设置」填写' : e.message)
      if (e.status === 403) setLoading(false)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  // One SSE connection keeps every view in sync with the collector tick.
  useEffect(() => {
    let source: EventSource | null = null
    let retry: number | undefined
    let disposed = false

    const connect = () => {
      if (disposed) return
      source = new EventSource(streamUrl())

      source.addEventListener('open', () => setConnected(true))

      source.addEventListener('tick', (evt) => {
        const tick = unwrap<Tick>(evt as unknown as { data: string })
        const byId = new Map<string, Runtime>(tick.services.map((r) => [r.serviceId, r]))
        setServices((prev) => prev.map((s) => {
          const rt = byId.get(s.id)
          return rt ? { ...s, runtime: rt } : s
        }))
        setOverview((prev) => prev ? {
          ...prev,
          counts: tick.counts,
          resources: tick.resources,
          sourceMeta: tick.sourceMeta ?? prev.sourceMeta,
          serviceCpu: tick.serviceCpu,
          serviceMem: tick.serviceMem,
          alerts: tick.alerts ?? [],
          generatedAt: tick.at,
        } : prev)
        setLastTickAt(Date.now())
        setCpuHistory((prev) => {
          let base = prev
          if (tick.sparks && Object.keys(tick.sparks).length > 0) {
            base = { ...prev }
            for (const [id, series] of Object.entries(tick.sparks)) {
              if (!base[id] || base[id].length < 2) base[id] = series.slice(-HISTORY)
            }
          }
          return appendHistory(base, tick.services, (r) => r.cpu)
        })
        setMemHistory((prev) => appendHistory(prev, tick.services, (r) => r.memBytes))
      })

      source.addEventListener('event', (evt) => {
        const e = unwrap<EventItem>(evt as unknown as { data: string })
        setEvents((prev) => [e, ...prev].slice(0, 200))
      })

      source.addEventListener('service', (evt) => {
        const s = unwrap<ServiceView>(evt as unknown as { data: string })
        setServices((prev) => prev.map((item) => (item.id === s.id ? { ...item, ...s } : item)))
      })

      source.addEventListener('release', (evt) => {
        const r = unwrap<Release>(evt as unknown as { data: string })
        setLiveReleases((prev) => ({ ...prev, [r.id]: r }))
      })

      source.addEventListener('deploy', (evt) => {
        const j = unwrap<DeployJob>(evt as unknown as { data: string })
        setLiveDeploys((prev) => ({ ...prev, [j.id]: j }))
      })

      source.addEventListener('error', () => {
        setConnected(false)
        source?.close()
        if (!disposed) retry = window.setTimeout(connect, 3500)
      })
    }

    connect()
    return () => {
      disposed = true
      window.clearTimeout(retry)
      source?.close()
    }
  }, [])

  const serviceById = useCallback((id: string) => services.find((s) => s.id === id), [services])

  const value = useMemo<LiveState>(() => ({
    services, overview, events, connected, loading, error, lastTickAt,
    cpuHistory, memHistory, liveReleases, liveDeploys, toasts, pushToast, refresh: load, serviceById,
  }), [services, overview, events, connected, loading, error, lastTickAt, cpuHistory, memHistory, liveReleases, liveDeploys, toasts, pushToast, load, serviceById])

  return <LiveContext.Provider value={value}>{children}</LiveContext.Provider>
}

/** SSE frames are enveloped as {type, data}; tolerate raw payloads too. */
function unwrap<T>(evt: { data: string }): T {
  const raw = JSON.parse(evt.data) as { data?: T } | T
  if (raw && typeof raw === 'object' && 'data' in (raw as Record<string, unknown>)) {
    return (raw as { data: T }).data
  }
  return raw as T
}

export function useLive(): LiveState {
  const ctx = useContext(LiveContext)
  if (!ctx) throw new Error('useLive must be used inside LiveProvider')
  return ctx
}

function appendHistory(
  prev: Record<string, number[]>,
  runtimes: Runtime[],
  pick: (r: Runtime) => number,
): Record<string, number[]> {
  const next: Record<string, number[]> = { ...prev }
  for (const r of runtimes) {
    const arr = next[r.serviceId] ? [...next[r.serviceId]] : []
    arr.push(pick(r))
    if (arr.length > HISTORY) arr.splice(0, arr.length - HISTORY)
    next[r.serviceId] = arr
  }
  return next
}
