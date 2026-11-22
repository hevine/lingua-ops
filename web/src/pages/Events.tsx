import { useMemo, useState } from 'react'
import { useLive } from '../hooks/useLive'
import { relative, severityLabel, SEVERITY_COLOR } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { Icon } from '../components/Icons'
import { ServiceDrawer } from '../components/ServiceDrawer'

const FILTERS = [
  { key: 'all', label: '全部' },
  { key: 'critical', label: '严重' },
  { key: 'warning', label: '警告' },
  { key: 'info', label: '提示' },
] as const

export default function Events() {
  const { events, overview } = useLive()
  const [filter, setFilter] = useState<string>('all')
  const [openId, setOpenId] = useState<string | null>(null)

  const alerts = overview?.alerts ?? []
  const filtered = events.filter((e) => filter === 'all' || e.severity === filter)

  const grouped = useMemo(() => {
    const map = new Map<string, typeof filtered>()
    for (const e of filtered) {
      const d = new Date(e.at)
      const key = `${d.getMonth() + 1} 月 ${d.getDate()} 日`
      const list = map.get(key) ?? []
      list.push(e)
      map.set(key, list)
    }
    return [...map.entries()]
  }, [filtered])

  return (
    <div className="grid" style={{ gridTemplateColumns: '1fr 340px', alignItems: 'start', gap: 16 }}>
      <Panel>
        <SectionHead
          title="事件时间线"
          sub={`${filtered.length} 条记录`}
          right={
            <div className="row" style={{ gap: 4 }}>
              {FILTERS.map((f) => (
                <button key={f.key} className={`chip filter ${filter === f.key ? 'on' : ''}`} onClick={() => setFilter(f.key)}>
                  {f.label}
                </button>
              ))}
            </div>
          }
        />

        {grouped.length === 0 && <div className="empty">没有符合条件的事件</div>}

        {grouped.map(([day, list]) => (
          <div key={day} style={{ marginBottom: 18 }}>
            <div className="label" style={{ marginBottom: 8 }}>{day}</div>
            <div className="col" style={{ gap: 2 }}>
              {list.map((e) => (
                <div
                  key={e.id}
                  className="row"
                  style={{ gap: 10, padding: '9px 10px', borderRadius: 12, cursor: e.serviceId ? 'pointer' : 'default' }}
                  onClick={() => e.serviceId && setOpenId(e.serviceId)}
                  onMouseEnter={(ev) => { ev.currentTarget.style.background = 'var(--hover-lift)' }}
                  onMouseLeave={(ev) => { ev.currentTarget.style.background = 'transparent' }}
                >
                  <span style={{ width: 3, height: 26, borderRadius: 3, background: SEVERITY_COLOR[e.severity] ?? 'var(--ink-4)' }} />
                  <div className="col" style={{ gap: 1, minWidth: 0, flex: 1 }}>
                    <span style={{ fontSize: 12.5 }}>{e.message}</span>
                    <span className="tiny faint">{e.serviceName ?? '平台'} · {e.type}</span>
                  </div>
                  <span className="tiny faint" style={{ whiteSpace: 'nowrap' }}>{relative(e.at)}</span>
                </div>
              ))}
            </div>
          </div>
        ))}
      </Panel>

      <div className="col" style={{ gap: 16 }}>
        <Panel>
          <SectionHead title="活跃告警" sub={`${alerts.length} 条`} />
          {alerts.length === 0 ? (
            <div className="col" style={{ alignItems: 'center', gap: 8, padding: '20px 0' }}>
              <div style={{ width: 34, height: 34, borderRadius: 12, background: 'color-mix(in srgb, var(--ok) 14%, transparent)', display: 'grid', placeItems: 'center', color: 'var(--ok)' }}>
                <Icon name="check" size={16} />
              </div>
              <span className="tiny muted">当前没有活跃告警</span>
            </div>
          ) : (
            alerts.map((a) => (
              <div className={`alert-item ${a.severity}`} key={a.id} style={{ cursor: 'pointer' }} onClick={() => setOpenId(a.serviceId)}>
                <span className="sev" />
                <div style={{ minWidth: 0 }}>
                  <div className="row" style={{ gap: 6 }}>
                    <strong style={{ fontSize: 12.5 }}>{a.title}</strong>
                    <div className="spacer" />
                    <span className="tiny faint">{severityLabel(a.severity)}</span>
                  </div>
                  <div className="tiny muted" style={{ marginTop: 1 }}>{a.serviceName} · {a.detail}</div>
                </div>
              </div>
            ))
          )}
        </Panel>

        <Panel>
          <SectionHead title="异常规则" sub="采集器每轮评估" />
          <div className="col" style={{ gap: 8, fontSize: 12 }}>
            <Rule label="健康检查失败" detail="HTTP 探针 1.5s 超时或返回 ≥400" />
            <Rule label="CPU 持续高位" detail="连续 2 次采样 ≥ 85%" />
            <Rule label="内存接近上限" detail="配额占用 ≥ 88%" />
            <Rule label="依赖服务不可用" detail="上游状态为 stopped / crashed" />
            <Rule label="异常重启偏高" detail="累计异常退出 ≥ 3 次" />
            <Rule label="进程异常退出" detail="托管进程非预期结束" />
          </div>
        </Panel>
      </div>

      <ServiceDrawer serviceId={openId} onClose={() => setOpenId(null)} />
    </div>
  )
}

function Rule({ label, detail }: { label: string; detail: string }) {
  return (
    <div className="row" style={{ gap: 8, alignItems: 'flex-start' }}>
      <span className="dot degraded" style={{ marginTop: 6 }} />
      <div>
        <div style={{ fontWeight: 550 }}>{label}</div>
        <div className="tiny faint">{detail}</div>
      </div>
    </div>
  )
}
