import { useEffect, useMemo, useState } from 'react'
import { StatCard } from '@waiyubaodian/ui-kit'
import { api } from '../api/client'
import type { Graph } from '../api/types'
import { useLive } from '../hooks/useLive'
import { bytes, KIND_COLOR, pct, relative } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { Ring, Sparkline } from '../components/Charts'
import { ServiceTable } from '../components/ServiceTable'
import { Topology } from '../components/Topology'
import { ServiceDrawer } from '../components/ServiceDrawer'
import { Icon } from '../components/Icons'
import { useNavigate } from 'react-router-dom'

export default function Overview() {
  const { overview, services, events, cpuHistory } = useLive()
  const [graph, setGraph] = useState<Graph | null>(null)
  const [openId, setOpenId] = useState<string | null>(null)
  const navigate = useNavigate()

  useEffect(() => {
    api.graph().then(setGraph).catch(() => undefined)
  }, [])

  const counts = overview?.counts
  const res = overview?.resources
  const alerts = overview?.alerts ?? []
  const critical = alerts.filter((a) => a.severity === 'critical').length
  const warning = alerts.filter((a) => a.severity === 'warning').length

  const topServices = useMemo(
    () => [...services].sort((a, b) => b.runtime.cpu - a.runtime.cpu).slice(0, 6),
    [services],
  )

  const cpuSeries = useMemo(() => {
    const keys = Object.keys(cpuHistory)
    if (keys.length === 0) return []
    const len = Math.max(...keys.map((k) => cpuHistory[k].length))
    const out: number[] = []
    for (let i = 0; i < len; i++) {
      let sum = 0
      let n = 0
      for (const k of keys) {
        const arr = cpuHistory[k]
        const v = arr[arr.length - len + i]
        if (v !== undefined) { sum += v; n++ }
      }
      out.push(n ? sum / n : 0)
    }
    return out
  }, [cpuHistory])

  const meta = overview?.sourceMeta
  const scope = res?.scope ?? 'host'
  const isHostScope = scope === 'host'
  const unavailable = meta?.confidence === 'none'
  const memLimit = res?.memLimitBytes ?? 0
  // The ring and the "share of budget" figures must use the instance cap, not
  // the physical RAM of the machine the container happens to run on.
  const memCap = memLimit > 0 ? memLimit : (res?.memTotalBytes ?? 0)
  const memPct = res && memCap > 0 ? (res.memUsedBytes / memCap) * 100 : -1
  const hostCpu = res?.cpuPercent ?? 0
  const cores = Math.max(1, res?.cpuCores ?? 1)
  const svcCpu = overview?.serviceCpu ?? 0
  // Per-service CPU is still ps-style (100% == one full core), so the fleet
  // total has to be divided by the instance's usable cores before it can be
  // compared with the instance CPU reading.
  const svcCpuShare = svcCpu / cores
  const svcMem = overview?.serviceMem ?? 0
  const svcMemPct = memLimit > 0 ? (svcMem / memLimit) * 100 : -1
  const svcMemShare = memLimit > 0 ? svcMemPct : isHostScope && memCap > 0 ? (svcMem / memCap) * 100 : 0
  const svcMemDetail = memLimit > 0
    ? `占实例配额 ${pct(svcMemPct)}`
    : isHostScope
      ? `占宿主内存 ${pct(memCap > 0 ? (svcMem / memCap) * 100 : 0)}`
      : '实例未设置内存配额'

  return (
    <div className="col" style={{ gap: 16 }}>
      <div className="kpis">
        <StatCard
          className="kpi"
          label={<><Icon name="server" size={13} />纳管服务</>}
          value={counts?.total ?? services.length}
          unit="个"
          foot={<>
            <span>托管 {counts?.managed ?? 0}</span><span className="faint">·</span>
            <span>观测 {counts?.observed ?? 0}</span><span className="faint">·</span>
            <span>演示 {counts?.demo ?? 0}</span>
          </>}
          sparkline={<Sparkline data={cpuSeries} width={82} height={26} color="var(--accent)" />}
        />

        <StatCard
          className="kpi"
          label={<><Icon name="activity" size={13} />运行中</>}
          value={<span style={{ color: 'var(--ok)' }}>{counts?.running ?? 0}</span>}
          unit={`/ ${counts?.total ?? services.length}`}
          foot={<>
            {counts?.degraded ? <span style={{ color: 'var(--warn)' }}>降级 {counts.degraded}</span> : <span>全部健康</span>}
            <span className="faint">·</span><span>异常 {counts?.crashed ?? 0}</span>
          </>}
        />

        <StatCard
          className="kpi"
          label={<><Icon name="alert" size={13} />活跃告警</>}
          value={<span style={{ color: critical > 0 ? 'var(--crit)' : warning > 0 ? 'var(--warn)' : 'var(--ink)' }}>{alerts.length}</span>}
          unit="条"
          foot={<>
            <span style={{ color: 'var(--crit)' }}>严重 {critical}</span><span className="faint">·</span>
            <span style={{ color: 'var(--warn)' }}>警告 {warning}</span>
          </>}
        />

        <StatCard
          className="kpi"
          label={<><Icon name="memory" size={13} />服务内存合计</>}
          value={bytes(overview?.serviceMem ?? 0)}
          foot={<>
            <span>{isHostScope ? '宿主机已用' : '实例已用'} {memPct >= 0 ? pct(memPct) : '—'}</span><span className="faint">·</span>
            <span>{memCap > 0 ? bytes(memCap) : '无内存配额'}</span>
          </>}
        />
      </div>

      <div className="grid" style={{ gridTemplateColumns: '1.4fr 1fr', alignItems: 'start' }}>
        <div className="col" style={{ gap: 16 }}>
          <Panel>
            <SectionHead
              title="资源与容量"
              sub={`${cores} 核 · 每 5s 采集`}
              right={<div className="row" style={{ gap: 6 }}>
                {meta && (
                  <span
                    className="chip outline"
                    title={meta.error || '指标数据源与置信度'}
                    style={unavailable ? { color: 'var(--crit)' } : meta.stale ? { color: 'var(--warn)' } : undefined}
                  >
                    {sourceLabel(meta.kind)} · {confidenceLabel(meta.confidence)}
                  </span>
                )}
                <span className="chip outline">{overview?.host}</span>
              </div>}
            />
            {unavailable && (
              <div className="alert-item critical" style={{ marginBottom: 10 }}>
                <span className="sev" />
                <div className="tiny">资源指标不可用：{meta?.error || '采集源未就绪'}</div>
              </div>
            )}
            <div className="rings">
              <Ring value={hostCpu} label={`${isHostScope ? '宿主' : '实例'} CPU`} sub={unavailable ? '—' : pct(hostCpu)} color="var(--accent)" />
              <Ring
                value={memPct >= 0 ? memPct : 0}
                label="内存"
                sub={memPct >= 0 ? pct(memPct) : '无限制'}
                color="var(--indigo)"
              />
              <Ring value={res?.diskUsedPercent ?? 0} label="磁盘" sub={unavailable ? '—' : pct(res?.diskUsedPercent ?? 0)} color="var(--teal)" />
              {/* Load average is host-wide even inside a container, so it is only
                  meaningful when the console is actually sampling the host. */}
              {isHostScope && (
                <Ring value={Math.min(100, ((res?.load1 ?? 0) / cores) * 100)} label="系统负载" sub={(res?.load1 ?? 0).toFixed(1)} color="var(--warn)" />
              )}
            </div>
            <div className="divider" />
            <div className="col" style={{ gap: 10 }}>
              <MetricRow
                label="服务 CPU" value={`${svcCpuShare.toFixed(1)}% ${isHostScope ? '整机' : '实例'}`}
                detail={`≈${(svcCpu / 100).toFixed(1)} 核 · ${isHostScope ? '宿主' : '实例'} ${hostCpu.toFixed(0)}%`}
                ratio={svcCpuShare} color="var(--accent)"
              />
              <MetricRow
                label="服务内存" value={bytes(overview?.serviceMem ?? 0)}
                detail={svcMemDetail}
                ratio={svcMemShare}
                color="var(--indigo)"
              />
              <MetricRow
                label="进行中发布" value={`${overview?.activeRelease ?? 0} 个`}
                detail="流水线进度见发布流水"
                ratio={0} color="var(--teal)" hideBar
              />
            </div>
          </Panel>

          <Panel>
            <SectionHead
              title="告警"
              sub={`${alerts.length} 条活跃`}
              right={<button className="btn sm ghost" onClick={() => navigate('/events')}>全部 <Icon name="arrow" size={12} /></button>}
            />
            {alerts.length === 0 ? (
              <div className="col" style={{ alignItems: 'center', gap: 6, padding: '14px 0 6px' }}>
                <div style={{ width: 38, height: 38, borderRadius: 14, background: 'color-mix(in srgb, var(--ok) 14%, transparent)', display: 'grid', placeItems: 'center', color: 'var(--ok)' }}>
                  <Icon name="check" size={18} />
                </div>
                <div className="tiny muted">所有服务都在 SLO 之内</div>
              </div>
            ) : (
              <div style={{ maxHeight: 260, overflow: 'auto' }}>
                {alerts.slice(0, 8).map((a) => (
                  <div className={`alert-item ${a.severity}`} key={a.id} onClick={() => setOpenId(a.serviceId)} style={{ cursor: 'pointer' }}>
                    <span className="sev" />
                    <div style={{ minWidth: 0 }}>
                      <div className="row" style={{ gap: 6 }}>
                        <strong style={{ fontSize: 12.5 }}>{a.title}</strong>
                        <div className="spacer" />
                        <span className="tiny faint">{relative(a.startedAt)}</span>
                      </div>
                      <div className="tiny muted truncate" style={{ marginTop: 1 }}>{a.serviceName} · {a.detail}</div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Panel>
        </div>

        <Panel>
          <SectionHead title="活动流" sub="最近 12 条" right={<button className="btn sm ghost" onClick={() => navigate('/events')}>全部</button>} />
          <div className="feed" style={{ maxHeight: 470 }}>
            {events.slice(0, 12).map((e) => (
              <div className="feed-item" key={e.id}>
                <span className={`dot ${e.severity === 'critical' ? 'crashed' : e.severity === 'warning' ? 'degraded' : 'running'}`} style={{ marginTop: 5 }} />
                <div style={{ minWidth: 0 }}>
                  <div className="feed-msg">{e.message}</div>
                  <div className="feed-meta">{e.serviceName ?? '平台'} · {relative(e.at)} · {e.type}</div>
                </div>
              </div>
            ))}
            {events.length === 0 && <div className="empty">暂无事件</div>}
          </div>
        </Panel>
      </div>

      <Panel>
        <SectionHead
          title="资源占用 Top 6"
          sub="按 CPU 排序"
          right={<button className="btn sm ghost" onClick={() => navigate('/services')}>全部服务 <Icon name="arrow" size={12} /></button>}
        />
        <ServiceTable items={topServices} onOpen={setOpenId} />
      </Panel>

      <Panel>
        <SectionHead
          title="依赖拓扑"
          sub="箭头指向被调用方，点击节点查看服务详情"
          right={<button className="btn sm ghost" onClick={() => navigate('/topology')}>展开拓扑 <Icon name="arrow" size={12} /></button>}
        />
        <Topology graph={graph} onSelect={setOpenId} height={340} />
        <div className="row" style={{ gap: 14, marginTop: 10, flexWrap: 'wrap' }}>
          {Object.entries(KIND_COLOR).map(([k, c]) => (
            <span key={k} className="tiny muted row" style={{ gap: 5 }}>
              <i style={{ width: 8, height: 8, borderRadius: 3, background: c }} />
              {({ edge: '接入层', backend: '业务服务', model: '模型推理', asr: '语音识别', storage: '数据中间件', worker: '异步任务' } as Record<string, string>)[k]}
            </span>
          ))}
          <div className="spacer" />
          <span className="tiny faint">共 {graph?.nodes.length ?? 0} 个节点 · {graph?.edges.length ?? 0} 条依赖边</span>
        </div>
      </Panel>

      <ServiceDrawer serviceId={openId} onClose={() => setOpenId(null)} />
    </div>
  )
}

function sourceLabel(kind: string): string {
  switch (kind) {
    case 'cadvisor': return 'cAdvisor'
    case 'cgroup-v2': return 'cgroup v2'
    case 'cgroup-v1': return 'cgroup v1'
    case 'host': return '本机'
    case 'unavailable': return '指标不可用'
    default: return kind
  }
}

function confidenceLabel(confidence: string): string {
  switch (confidence) {
    case 'measured': return '实测'
    case 'estimated': return '估算'
    case 'stale': return '已过期'
    case 'none': return '不可用'
    default: return confidence
  }
}

function MetricRow({
  label, value, detail, ratio, color, hideBar = false,
}: {
  label: string
  value: string
  detail: string
  ratio: number
  color: string
  hideBar?: boolean
}) {
  return (
    <div className="row" style={{ gap: 10 }}>
      <div style={{ width: 124, minWidth: 0 }}>
        <div style={{ fontSize: 12, fontWeight: 560 }}>{label}</div>
        <div className="tiny faint" style={{ whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{detail}</div>
      </div>
      {!hideBar && (
        <div className="bar" style={{ flex: 1 }}>
          <i style={{ width: `${Math.min(100, Math.max(2, ratio))}%`, background: `linear-gradient(90deg, color-mix(in srgb, ${color} 45%, transparent), ${color})` }} />
        </div>
      )}
      {hideBar && <div className="spacer" />}
      <span className="num" style={{ fontSize: 12.5, fontWeight: 600, minWidth: 70, textAlign: 'right' }}>{value}</span>
    </div>
  )
}
