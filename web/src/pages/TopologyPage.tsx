import { useMemo, useState } from 'react'
import { useLive } from '../hooks/useLive'
import type { Graph } from '../api/types'
import { Panel, SectionHead } from '../components/Glass'
import { Topology } from '../components/Topology'
import { ServiceDrawer } from '../components/ServiceDrawer'
import { StatusDot } from '../components/Status'
import { Icon } from '../components/Icons'

export default function TopologyPage() {
  const { services } = useLive()
  const [selected, setSelected] = useState<string | null>(null)
  const [openId, setOpenId] = useState<string | null>(null)

  // Built from live services so node colours follow the collector tick without
  // an extra request.
  const graph = useMemo<Graph>(() => ({
    nodes: services.map((s) => ({
      id: s.id, name: s.name, kind: s.kind, group: s.group, tier: s.tier,
      status: s.runtime.status, port: s.port, dependents: (s.dependents ?? []).length, mode: s.mode,
    })),
    edges: services.flatMap((s) => (s.dependsOn ?? []).map((d) => ({ from: s.id, to: d }))),
  }), [services])

  const hubs = useMemo(
    () => [...services].sort((a, b) => (b.dependents?.length ?? 0) - (a.dependents?.length ?? 0)).slice(0, 6),
    [services],
  )

  const impact = useMemo(() => {
    if (!selected) return []
    const set = new Set<string>()
    const walk = (id: string) => {
      for (const s of services) {
        if ((s.dependsOn ?? []).includes(id) && !set.has(s.id)) {
          set.add(s.id)
          walk(s.id)
        }
      }
    }
    walk(selected)
    return services.filter((s) => set.has(s.id))
  }, [selected, services])

  const selectedSvc = services.find((s) => s.id === selected)
  const cycles = useMemo(() => detectCycles(services), [services])

  return (
    <div className="col" style={{ gap: 16 }}>
      <Panel>
          <SectionHead
            title="服务依赖拓扑"
            sub="箭头指向被调用方 · 悬停高亮一跳关系 · 点击查看详情"
            right={
              <div className="row" style={{ gap: 6 }}>
                <span className="chip outline">{graph.nodes.length} 节点</span>
                <span className="chip outline">{graph.edges.length} 边</span>
              </div>
            }
          />
          <Topology graph={graph} selected={selected} onSelect={(id) => setSelected(id)} />
          <div className="row" style={{ gap: 14, marginTop: 8, flexWrap: 'wrap' }}>
            <Legend color="var(--k-edge)" label="接入层" />
            <Legend color="var(--k-backend)" label="业务服务" />
            <Legend color="var(--k-asr)" label="语音识别" />
            <Legend color="var(--k-model)" label="模型推理" />
            <Legend color="var(--k-worker)" label="异步任务" />
            <Legend color="var(--k-storage)" label="数据与中间件" />
          </div>
      </Panel>

      <div className="grid" style={{ gridTemplateColumns: '1.3fr 1fr 1fr', alignItems: 'start' }}>
          <Panel>
            <SectionHead title="选中节点" sub="点击拓扑中的服务" />
            {!selectedSvc ? (
              <div className="empty">在上方拓扑中选择一个服务</div>
            ) : (
              <div className="col" style={{ gap: 12 }}>
                <div className="row" style={{ gap: 8 }}>
                  <StatusDot status={selectedSvc.runtime.status} />
                  <strong style={{ fontSize: 14 }}>{selectedSvc.name}</strong>
                  <span className="mono tiny faint">{selectedSvc.id}</span>
                </div>
                <div className="tiny muted">{selectedSvc.description}</div>
                <dl className="kv">
                  <dt>层级</dt><dd>L{selectedSvc.tier} · {selectedSvc.group}</dd>
                  <dt>依赖</dt><dd>{(selectedSvc.dependsOn ?? []).length ? (selectedSvc.dependsOn ?? []).join('、') : '无'}</dd>
                  <dt>调用方</dt><dd>{(selectedSvc.dependents ?? []).length ? (selectedSvc.dependents ?? []).join('、') : '无'}</dd>
                  <dt>项目目录</dt><dd className="mono" style={{ fontSize: 11 }}>{selectedSvc.cwd}</dd>
                </dl>
                <div className={`alert-item ${impact.length > 2 ? 'critical' : impact.length > 0 ? 'warning' : 'info'}`}>
                  <span className="sev" />
                  <div>
                    <div style={{ fontSize: 12.5, fontWeight: 600 }}>
                      故障影响面：{impact.length} 个下游服务
                    </div>
                    <div className="tiny muted" style={{ marginTop: 2 }}>
                      {impact.length === 0 ? '该服务是叶子依赖，故障不会级联。' : impact.map((s) => s.name).join('、')}
                    </div>
                  </div>
                </div>
                <button className="btn" onClick={() => setOpenId(selectedSvc.id)}>
                  <Icon name="arrow" size={13} />打开服务详情
                </button>
              </div>
            )}
          </Panel>

          <Panel>
            <SectionHead title="关键枢纽" sub="被最多服务依赖" />
            <div className="col" style={{ gap: 4 }}>
              {hubs.map((s) => (
                <button
                  key={s.id}
                  className="row"
                  onClick={() => setSelected(s.id)}
                  style={{
                    gap: 8, padding: '7px 10px', borderRadius: 11, border: '1px solid transparent',
                    background: selected === s.id ? 'var(--glass-hi)' : 'transparent', textAlign: 'left',
                  }}
                >
                  <StatusDot status={s.runtime.status} />
                  <span style={{ fontSize: 12.5 }}>{s.name}</span>
                  <span className="mono tiny faint">{s.id}</span>
                  <div className="spacer" />
                  <span className="chip" style={{ height: 19 }}>{s.dependents?.length ?? 0} 依赖</span>
                </button>
              ))}
            </div>
          </Panel>

          <Panel>
            <SectionHead title="依赖健康" />
            <div className="col" style={{ gap: 8 }}>
              <div className="row" style={{ justifyContent: 'space-between' }}>
                <span className="tiny muted">循环依赖</span>
                <span className="chip" style={{ color: cycles.length ? 'var(--crit)' : 'var(--ok)' }}>
                  {cycles.length ? `${cycles.length} 处` : '未发现'}
                </span>
              </div>
              <div className="row" style={{ justifyContent: 'space-between' }}>
                <span className="tiny muted">叶子依赖（无上游）</span>
                <span className="chip">{services.filter((s) => (s.dependsOn ?? []).length === 0).length} 个</span>
              </div>
              <div className="row" style={{ justifyContent: 'space-between' }}>
                <span className="tiny muted">入口服务（无调用方）</span>
                <span className="chip">{services.filter((s) => (s.dependents ?? []).length === 0).length} 个</span>
              </div>
            </div>
          </Panel>
      </div>

      <ServiceDrawer serviceId={openId} onClose={() => setOpenId(null)} />
    </div>
  )
}

function Legend({ color, label }: { color: string; label: string }) {
  return (
    <span className="tiny muted row" style={{ gap: 5 }}>
      <i style={{ width: 8, height: 8, borderRadius: 3, background: color }} />
      {label}
    </span>
  )
}

function detectCycles(services: { id: string; dependsOn: string[] }[]): string[][] {
  const state = new Map<string, number>()
  const found: string[][] = []
  const visit = (id: string, path: string[]) => {
    const s = state.get(id) ?? 0
    if (s === 1) { found.push([...path, id]); return }
    if (s === 2) return
    state.set(id, 1)
    const node = services.find((x) => x.id === id)
    for (const dep of node?.dependsOn ?? []) visit(dep, [...path, id])
    state.set(id, 2)
  }
  for (const s of services) visit(s.id, [])
  return found
}
