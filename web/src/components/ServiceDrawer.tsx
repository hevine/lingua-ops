import { useCallback, useEffect, useMemo, useState } from 'react'
import { api, ApiError } from '../api/client'
import type { Release, Sample, ServiceDetail } from '../api/types'
import { useLive } from '../hooks/useLive'
import { bytes, clock, dateTime, MODE_LABEL, relative, shortUptime, uptime } from '../lib/format'
import { Drawer } from './Overlay'
import { Icon } from './Icons'
import { AreaChart } from './Charts'
import { KindChip, StatusDot, StatusText } from './Status'
import { LogView, SourceBadge } from './LogView'
import { Pipeline } from './Pipeline'
import { useNavigate } from 'react-router-dom'

const TABS = [
  { key: 'overview', label: '概览' },
  { key: 'metrics', label: '指标' },
  { key: 'logs', label: '日志' },
  { key: 'deps', label: '依赖' },
  { key: 'releases', label: '发布' },
] as const

type TabKey = typeof TABS[number]['key']

export function ServiceDrawer({ serviceId, onClose }: { serviceId: string | null; onClose: () => void }) {
  const { services, pushToast, liveReleases } = useLive()
  const [tab, setTab] = useState<TabKey>('overview')
  const [detail, setDetail] = useState<ServiceDetail | null>(null)
  const [range, setRange] = useState('1h')
  const [samples, setSamples] = useState<Sample[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const navigate = useNavigate()

  const live = services.find((s) => s.id === serviceId)

  const load = useCallback(async () => {
    if (!serviceId) return
    try {
      const d = await api.detail(serviceId)
      setDetail(d)
      setError(null)
    } catch (err) {
      setError((err as ApiError).message)
    }
  }, [serviceId])

  useEffect(() => {
    setDetail(null)
    setTab('overview')
    void load()
  }, [load])

  useEffect(() => {
    if (!serviceId) return
    let alive = true
    api.metrics(serviceId, range)
      .then((r) => { if (alive) setSamples(r.samples) })
      .catch(() => undefined)
    return () => { alive = false }
  }, [serviceId, range, detail?.service.runtime.updatedAt])

  const svc = detail?.service ?? live
  const rt = svc?.runtime

  const act = async (action: 'start' | 'stop' | 'restart') => {
    if (!serviceId) return
    setBusy(true)
    try {
      await api.action(serviceId, action)
      const label = action === 'start' ? '启动' : action === 'stop' ? '停止' : '重启'
      pushToast(`${svc?.name ?? serviceId} ${label}指令已下发`, 'success')
      window.setTimeout(() => { void load() }, action === 'restart' ? 2200 : 900)
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    } finally {
      setBusy(false)
    }
  }

  const releases = useMemo(() => {
    const base = detail?.releases ?? []
    const merged = base.map((r) => liveReleases[r.id] ?? r)
    const extras = Object.values(liveReleases).filter((r) => r.serviceId === serviceId && !base.some((b) => b.id === r.id))
    return [...extras, ...merged].sort((a, b) => +new Date(b.startedAt) - +new Date(a.startedAt))
  }, [detail?.releases, liveReleases, serviceId])

  return (
    <Drawer
      open={Boolean(serviceId)}
      onClose={onClose}
      title={
        <>
          <span style={{ fontSize: 17, fontWeight: 660 }}>{svc?.name ?? '加载中…'}</span>
          {svc && <KindChip kind={svc.kind} />}
          {rt && <StatusDot status={rt.status} />}
        </>
      }
      subtitle={svc ? `${svc.id} · ${svc.group} · ${svc.version}` : undefined}
      actions={
        svc && (
          <div className="row" style={{ gap: 6 }}>
            <button className="btn sm" disabled={busy || rt?.status === 'running'} onClick={() => act('start')}>
              <Icon name="play" size={12} />启动
            </button>
            <button className="btn sm" disabled={busy || rt?.status === 'stopped'} onClick={() => act('stop')}>
              <Icon name="stop" size={12} />停止
            </button>
            <button className="btn sm" disabled={busy} onClick={() => act('restart')}>
              <Icon name="restart" size={12} />重启
            </button>
          </div>
        )
      }
    >
      <div className="row" style={{ marginBottom: 16 }}>
        <div className="tabs">
          {TABS.map((t) => (
            <button key={t.key} className={`tab ${tab === t.key ? 'on' : ''}`} onClick={() => setTab(t.key)}>
              {t.label}
            </button>
          ))}
        </div>
        <div className="spacer" />
        <button className="btn sm ghost" onClick={() => { onClose(); navigate(`/logs?svc=${serviceId}`) }}>
          <Icon name="logs" size={13} />完整日志
        </button>
      </div>

      {error && <div className="alert-item critical" style={{ marginBottom: 12 }}><span className="sev" />{error}</div>}

      {!svc ? (
        <div className="empty">正在读取服务详情…</div>
      ) : tab === 'overview' ? (
        <div className="col" style={{ gap: 16 }}>
          <div className="grid" style={{ gridTemplateColumns: 'repeat(4,1fr)', gap: 10 }}>
            <MiniStat label="运行时长" value={uptime(rt?.uptimeSec)} />
            <MiniStat label="CPU" value={`${rt?.cpu.toFixed(1) ?? 0}%`} />
            <MiniStat label="内存" value={bytes(rt?.memBytes)} sub={`${rt?.memPercent.toFixed(0) ?? 0}% 配额`} />
            <MiniStat label="重启" value={String(rt?.restarts ?? 0)} sub={rt?.dataSource === 'sim' ? '演示数据' : '实测'} />
          </div>

          {(detail?.alerts?.length ?? 0) > 0 && (
            <div>
              <div className="label" style={{ marginBottom: 8 }}>当前告警</div>
              {detail!.alerts?.map((a) => (
                <div className={`alert-item ${a.severity}`} key={a.id}>
                  <span className="sev" />
                  <div>
                    <div style={{ fontWeight: 600, fontSize: 12.5 }}>{a.title}</div>
                    <div className="tiny muted" style={{ marginTop: 2 }}>{a.detail}</div>
                  </div>
                </div>
              ))}
            </div>
          )}

          <div>
            <div className="label" style={{ marginBottom: 8 }}>服务档案</div>
            <dl className="kv">
              <dt>服务状态</dt><dd>{rt ? <StatusText status={rt.status} /> : '—'}</dd>
              <dt>运行模式</dt><dd>{MODE_LABEL[svc.mode]}{rt?.pid ? ` · PID ${rt.pid}` : ''}</dd>
              <dt>项目目录</dt><dd className="mono" style={{ fontSize: 11.5 }}>{svc.cwd || '—'}</dd>
              <dt>代码仓库</dt><dd className="mono" style={{ fontSize: 11.5 }}>{svc.repoUrl || '—'} {svc.branch ? `(${svc.branch})` : ''}</dd>
              <dt>监听端口</dt><dd className="mono">{svc.port ? `${svc.port}${svc.healthPath ?? ''}` : '—'}</dd>
              <dt>健康检查</dt><dd>{rt?.health.state === 'ok' ? `通过 · ${rt.health.latencyMs}ms` : rt?.health.state === 'fail' ? rt.health.message : '未探活'}</dd>
              <dt>负责人</dt><dd>{svc.owner || '—'}</dd>
              <dt>版本</dt><dd className="mono">{svc.version}{svc.prevVersion ? ` ← ${svc.prevVersion}` : ''}</dd>
              <dt>启动命令</dt><dd className="mono" style={{ fontSize: 11.5 }}>{svc.command || '（演示实例无需真实命令）'}</dd>
            </dl>
          </div>

          <div>
            <div className="label" style={{ marginBottom: 8 }}>最近事件</div>
            {(detail?.events?.length ?? 0) === 0 ? <div className="empty" style={{ padding: 16 }}>暂无事件</div> : (
              <div className="feed">
                {detail!.events?.slice(0, 6).map((e) => (
                  <div className="feed-item" key={e.id}>
                    <span className={`dot ${e.severity === 'critical' ? 'crashed' : e.severity === 'warning' ? 'degraded' : 'running'}`} style={{ marginTop: 5 }} />
                    <div>
                      <div className="feed-msg">{e.message}</div>
                      <div className="feed-meta">{relative(e.at)} · {e.type}</div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      ) : tab === 'metrics' ? (
        <div className="col" style={{ gap: 18 }}>
          <div className="row">
            <div className="tabs">
              {['30m', '1h', '3h', '6h', '24h'].map((w) => (
                <button key={w} className={`tab ${range === w ? 'on' : ''}`} onClick={() => setRange(w)}>{w}</button>
              ))}
            </div>
            <div className="spacer" />
            <span className="tiny faint">{samples.length} 个采样点</span>
          </div>
          <div>
            <div className="row" style={{ marginBottom: 6 }}>
              <span className="label">CPU 使用率</span>
              <div className="spacer" />
              <span className="tiny muted">均值 {avg(samples.map((s) => s.cpu)).toFixed(1)}% · 峰值 {Math.max(0, ...samples.map((s) => s.cpu)).toFixed(1)}%</span>
            </div>
            <AreaChart samples={samples} metric="cpu" height={170} windowLabel={range} />
          </div>
          <div>
            <div className="row" style={{ marginBottom: 6 }}>
              <span className="label">常驻内存</span>
              <div className="spacer" />
              <span className="tiny muted">当前 {bytes(rt?.memBytes)}</span>
            </div>
            <AreaChart samples={samples} metric="mem" height={170} color="var(--indigo)" windowLabel={range} />
          </div>
        </div>
      ) : tab === 'logs' ? (
        <div className="col" style={{ gap: 12 }}>
          <div className="row">
            <SourceBadge source={detail?.logSource ?? 'synthetic'} />
            <span className="tiny faint">最近 {detail?.logsPreview?.length ?? 0} 行 · {dateTime(new Date())}</span>
            <div className="spacer" />
            <button className="btn sm" onClick={() => { void load() }}><Icon name="refresh" size={12} />刷新</button>
          </div>
          <div className="glass" style={{ padding: 12, borderRadius: 16, background: 'var(--glass-lo)' }}>
            <LogView lines={detail?.logsPreview ?? []} height={400} />
          </div>
        </div>
      ) : tab === 'deps' ? (
        <div className="col" style={{ gap: 18 }}>
          <div>
            <div className="label" style={{ marginBottom: 8 }}>上游依赖（本服务调用）</div>
            {(svc.dependsOn ?? []).length === 0 ? <div className="empty" style={{ padding: 14 }}>无上游依赖，属于基础组件</div> : (
              <div className="col" style={{ gap: 6 }}>
                {(svc.dependsOn ?? []).map((id) => {
                  const dep = services.find((s) => s.id === id)
                  return (
                    <div className="row" key={id} style={{ padding: '8px 12px', borderRadius: 12, background: 'var(--glass-lo)', border: '1px solid var(--line)' }}>
                      <StatusDot status={dep?.runtime.status ?? 'unknown'} />
                      <span style={{ fontSize: 12.5 }}>{dep?.name ?? id}</span>
                      <span className="mono tiny faint">{id}</span>
                      <div className="spacer" />
                      <span className="tiny muted">{dep ? shortUptime(dep.runtime.uptimeSec) : '—'}</span>
                    </div>
                  )
                })}
              </div>
            )}
          </div>
          <div>
            <div className="label" style={{ marginBottom: 8 }}>下游调用方（依赖本服务）</div>
            {(svc.dependents ?? []).length === 0 ? <div className="empty" style={{ padding: 14 }}>没有服务依赖它</div> : (
              <div className="col" style={{ gap: 6 }}>
                {(svc.dependents ?? []).map((id) => {
                  const dep = services.find((s) => s.id === id)
                  return (
                    <div className="row" key={id} style={{ padding: '8px 12px', borderRadius: 12, background: 'var(--glass-lo)', border: '1px solid var(--line)' }}>
                      <StatusDot status={dep?.runtime.status ?? 'unknown'} />
                      <span style={{ fontSize: 12.5 }}>{dep?.name ?? id}</span>
                      <span className="mono tiny faint">{id}</span>
                    </div>
                  )
                })}
              </div>
            )}
          </div>
          <div className="alert-item warning">
            <span className="sev" />
            <div>
              <div style={{ fontWeight: 600, fontSize: 12.5 }}>故障影响面</div>
              <div className="tiny muted" style={{ marginTop: 2 }}>
                {(svc.dependents ?? []).length === 0
                  ? '该服务不可用时不会阻塞其他服务。'
                  : `该服务不可用将直接影响 ${(svc.dependents ?? []).length} 个下游服务：${(svc.dependents ?? []).join('、')}。`}
              </div>
            </div>
          </div>
        </div>
      ) : (
        <div className="col" style={{ gap: 14 }}>
          <div className="row">
            <span className="tiny muted">共 {releases.length} 次发布</span>
            <div className="spacer" />
            <button className="btn sm" onClick={() => { onClose(); navigate('/releases') }}>
              <Icon name="plus" size={12} />发起发布
            </button>
          </div>
          {releases.length === 0 && <div className="empty">该服务还没有发布记录</div>}
          {releases.map((r) => (
            <ReleaseCard key={r.id} release={r} compact />
          ))}
        </div>
      )}
    </Drawer>
  )
}

function MiniStat({ label, value, sub }: { label: string; value: string; sub?: string }) {
  return (
    <div className="glass" style={{ padding: '10px 12px', borderRadius: 14, background: 'var(--glass-lo)' }}>
      <div className="tiny muted">{label}</div>
      <div style={{ fontSize: 15, fontWeight: 640, marginTop: 3, letterSpacing: '-0.02em', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{value}</div>
      {sub && <div className="tiny faint" style={{ marginTop: 1 }}>{sub}</div>}
    </div>
  )
}

function ReleaseCard({ release, compact = false }: { release: Release; compact?: boolean }) {
  const statusMap: Record<string, { label: string; color: string }> = {
    succeeded: { label: '发布成功', color: 'var(--ok)' },
    running: { label: '发布中', color: 'var(--accent)' },
    queued: { label: '排队中', color: 'var(--ink-3)' },
    failed: { label: '发布失败', color: 'var(--crit)' },
    rolled_back: { label: '已回滚', color: 'var(--warn)' },
  }
  const st = statusMap[release.status] ?? { label: release.status, color: 'var(--ink-3)' }
  return (
    <div className="glass" style={{ padding: compact ? 12 : 16, borderRadius: 18, background: 'var(--glass-lo)' }}>
      <div className="row" style={{ gap: 8 }}>
        <span style={{ fontWeight: 620, fontSize: 13 }}>{release.version}</span>
        {release.prevVersion && <span className="tiny faint mono">{release.prevVersion} →</span>}
        <span className="chip outline" style={{ height: 18 }}>{release.env}</span>
        <div className="spacer" />
        <span className="tiny" style={{ color: st.color, fontWeight: 600 }}>{st.label}</span>
      </div>
      <div className="tiny muted" style={{ marginTop: 2 }}>
        {release.commit} · {release.author} · {clock(release.startedAt)}
      </div>
      <div style={{ marginTop: 10 }}>
        <Pipeline steps={release.steps} compact={compact} />
      </div>
    </div>
  )
}

function avg(list: number[]): number {
  if (list.length === 0) return 0
  return list.reduce((a, b) => a + b, 0) / list.length
}
