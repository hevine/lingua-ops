import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button, EmptyState, Field, Select } from '@waiyubaodian/ui-kit'
import { api, ApiError } from '../api/client'
import type { Release, ReleaseStep } from '../api/types'
import { useLive } from '../hooks/useLive'
import { hm, relative } from '../lib/format'
import { Modal } from '../components/Overlay'
import { Icon, type IconName } from '../components/Icons'

const STATUS: Record<string, { label: string; tone: 'ok' | 'run' | 'warn' | 'crit' | 'idle'; icon: IconName }> = {
  queued: { label: '排队中', tone: 'idle', icon: 'clock' },
  running: { label: '发布中', tone: 'run', icon: 'releases' },
  succeeded: { label: '发布成功', tone: 'ok', icon: 'check' },
  failed: { label: '发布失败', tone: 'crit', icon: 'close' },
  rolled_back: { label: '已回滚', tone: 'warn', icon: 'restart' },
}

type Filter = 'all' | 'active' | 'ok' | 'bad'

export default function Releases() {
  const { services, liveReleases, pushToast } = useLive()
  const [releases, setReleases] = useState<Release[]>([])
  const [creating, setCreating] = useState(false)
  const [expanded, setExpanded] = useState<string | null>(null)
  const [filter, setFilter] = useState<Filter>('all')

  const load = useCallback(async () => {
    try {
      const res = await api.releases(40)
      setReleases(res.releases)
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }, [pushToast])

  useEffect(() => { void load() }, [load])

  // 顶栏「发起发布」通过事件触发，App 不需要知道这个页面内部的弹层状态
  useEffect(() => {
    const open = () => setCreating(true)
    window.addEventListener('lingua:new-release', open)
    return () => window.removeEventListener('lingua:new-release', open)
  }, [])

  const merged = useMemo(() => {
    const list = releases.map((r) => liveReleases[r.id] ?? r)
    const extras = Object.values(liveReleases).filter((r) => !releases.some((x) => x.id === r.id))
    return [...extras, ...list].sort((a, b) => +new Date(b.startedAt) - +new Date(a.startedAt))
  }, [releases, liveReleases])

  const rollback = async (id: string) => {
    try {
      const r = await api.rollback(id)
      setReleases((prev) => prev.map((x) => (x.id === r.id ? r : x)))
      pushToast('回滚指令已执行', 'success')
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  const stats = useMemo(() => {
    const ok = merged.filter((r) => r.status === 'succeeded').length
    const active = merged.filter((r) => r.status === 'running' || r.status === 'queued').length
    const bad = merged.filter((r) => r.status === 'rolled_back' || r.status === 'failed').length
    return { total: merged.length, ok, active, bad }
  }, [merged])

  const visible = useMemo(() => {
    if (filter === 'active') return merged.filter((r) => r.status === 'running' || r.status === 'queued')
    if (filter === 'ok') return merged.filter((r) => r.status === 'succeeded')
    if (filter === 'bad') return merged.filter((r) => r.status === 'failed' || r.status === 'rolled_back')
    return merged
  }, [merged, filter])

  // 近 7 日：按天聚合，柱高按当天最大值归一
  const week = useMemo(() => {
    const days: { key: string; label: string; count: number; now: boolean }[] = []
    const today = new Date()
    for (let i = 6; i >= 0; i--) {
      const d = new Date(today)
      d.setDate(today.getDate() - i)
      const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
      const count = merged.filter((r) => r.startedAt.slice(0, 10) === key).length
      days.push({
        key,
        count,
        label: i === 0 ? '今天' : i === 6 ? `${d.getMonth() + 1}/${String(d.getDate()).padStart(2, '0')}` : String(d.getDate()).padStart(2, '0'),
        now: i === 0,
      })
    }
    return days
  }, [merged])

  const health = useMemo(() => {
    const total = week.reduce((n, d) => n + d.count, 0)
    const max = Math.max(1, ...week.map((d) => d.count))
    const finished = merged.filter((r) => r.status !== 'running' && r.status !== 'queued')
    const ok = merged.filter((r) => r.status === 'succeeded').length
    const rate = finished.length ? (ok / finished.length) * 100 : 0
    const durations = merged
      .filter((r) => r.finishedAt)
      .map((r) => +new Date(r.finishedAt!) - +new Date(r.startedAt))
    const avg = durations.length ? durations.reduce((a, b) => a + b, 0) / durations.length : 0
    return { total, max, rate, avg, rollbacks: merged.filter((r) => r.status === 'rolled_back').length }
  }, [week, merged])

  const envMatrix = useMemo(() => {
    const pick = (env: string) => merged.find((r) => r.env === env && r.status !== 'failed')
    const prod = pick('prod') ?? merged.find((r) => r.status === 'succeeded')
    return [
      { env: 'prod', color: 'var(--green)', rel: prod, note: prod ? `${hm(prod.startedAt)} 上线` : '未发布' },
      { env: 'staging', color: 'var(--cyan)', rel: pick('staging'), note: pick('staging') ? '可发布' : '未接入' },
      { env: 'dev', color: 'var(--ink4)', rel: pick('dev'), note: pick('dev') ? '本地' : '未接入' },
    ]
  }, [merged])

  const rollbacks = useMemo(() => merged.filter((r) => r.status === 'rolled_back').slice(0, 2), [merged])

  return (
    <>
      <div className="col-main">
        <div className="card statbar">
          <div className="stat">
            <div className="lbl">发布记录</div>
            <div className="num">{stats.total}</div>
          </div>
          <div className="stat" style={{ marginLeft: 18 }}>
            <div className="lbl">成功</div>
            <div className="num" style={{ color: 'var(--ok-ink)' }}>{stats.ok}</div>
          </div>
          <div className="stat" style={{ marginLeft: 18 }}>
            <div className="lbl">进行中</div>
            <div className="num" style={{ color: 'var(--blue-ink)' }}>{stats.active}</div>
          </div>
          <div className="stat" style={{ marginLeft: 18 }}>
            <div className="lbl">失败 / 回滚</div>
            <div className="num" style={{ color: 'var(--crit-ink)' }}>{stats.bad}</div>
          </div>
          <div className="spacer" />
          <div className="seg">
            {([
              ['all', '全部', stats.total],
              ['active', '进行中', stats.active],
              ['ok', '成功', stats.ok],
              ['bad', '异常', stats.bad],
            ] as [Filter, string, number][]).map(([key, label, n]) => (
              <button key={key} className={`s ${filter === key ? 'on' : ''}`} onClick={() => setFilter(key)}>
                {label}<span className="n">{n}</span>
              </button>
            ))}
          </div>
        </div>

        {visible.length === 0 && (
          <div className="card">
            <EmptyState title="还没有发布记录" hint="从右上角「发起发布」开始一条交付轨迹" compact />
          </div>
        )}

        {visible.map((r) => {
          const st = STATUS[r.status] ?? { label: r.status, tone: 'idle' as const, icon: 'clock' as IconName }
          const isOpen = expanded === r.id
          return (
            <div key={r.id} className={`rl ${r.status === 'running' || r.status === 'queued' ? 'running' : ''} ${isOpen ? 'open' : ''}`}>
              <div className="row g10">
                <div className={`tile ${st.tone}`}>
                  <Icon name={r.status === 'rolled_back' ? 'restart' : st.icon} size={19} />
                </div>
                <div className="col" style={{ minWidth: 0 }}>
                  <div className="row g8">
                    <span className="nm truncate">{r.serviceName}</span>
                    <span className={`chip ${r.env === 'prod' ? 'blue' : ''}`}>{r.env}</span>
                    <span className="ver">{r.version}</span>
                    {r.prevVersion && <span className="t10 faint mono">从 {r.prevVersion}</span>}
                  </div>
                  <div className="t10 muted truncate" style={{ marginTop: 4 }}>
                    {r.id} · {r.commit || '—'} · {r.author || '—'} · {hm(r.startedAt)} · {relative(r.startedAt)}
                    {r.note ? ` · ${r.note}` : ''}
                  </div>
                </div>
                <div className="spacer" />
                <span className={`pill ${st.tone}`}>
                  <span className="pd" />{st.label}{duration(r) ? ` · ${duration(r)}` : ''}
                </span>
                {r.status === 'succeeded' && (
                  <button className="btn sm" onClick={() => { void rollback(r.id) }}>回滚</button>
                )}
                <button
                  className="btn icon sm"
                  aria-label={isOpen ? '收起' : '展开'}
                  onClick={() => setExpanded(isOpen ? null : r.id)}
                >
                  <Icon name="chevron" size={14} style={{ transform: isOpen ? 'rotate(90deg)' : 'none', transition: 'transform 220ms var(--ease-spring)' }} />
                </button>
              </div>

              <div className="row g10" style={{ marginTop: 12 }}>
                <div className="pipe" style={{ maxWidth: 430 }}>
                  {r.steps.map((s) => (
                    <div key={s.key} className={`seg-b ${segTone(s)}`} title={`${s.label} · ${s.status}`} />
                  ))}
                </div>
                <div className="t10 muted mono" style={{ whiteSpace: 'nowrap' }}>{summary(r)}</div>
                <div className="spacer" />
                <div className="t10 faint" style={{ whiteSpace: 'nowrap' }}>{stepCount(r)}</div>
              </div>

              {isOpen && (
                <>
                  <div className="steps" style={{ marginTop: 12, gridTemplateColumns: `repeat(${Math.min(5, Math.max(1, r.steps.length))}, minmax(0,1fr))` }}>
                    {r.steps.map((s) => (
                      <div key={s.key} className={`step ${s.status === 'failed' ? 'bad' : ''}`}>
                        <div className="sl">
                          <span className={`sdot ${s.status === 'success' ? '' : s.status === 'failed' ? 'bad' : s.status === 'running' ? 'run' : 'off'}`} />
                          <span className="truncate">{s.label}</span>
                          <span className="st">{s.durationMs ? dur(s.durationMs) : '—'}</span>
                        </div>
                        <div className="sd">{s.detail || '—'}</div>
                      </div>
                    ))}
                  </div>
                  <div className="row g10" style={{ marginTop: 11 }}>
                    <div className="note" style={{ flex: 1 }}>
                      变更说明：{r.note || '本次发布未填写变更说明'}
                    </div>
                    <span className="t10 faint">审计已记录</span>
                  </div>
                </>
              )}
            </div>
          )
        })}

        <div className="row" style={{ padding: '2px 6px' }}>
          <span className="t10 faint">已展示最近 {visible.length} 条发布 · 共 {stats.total} 条记录</span>
          <div className="spacer" />
          <span className="t10" style={{ color: 'var(--blue-ink)' }}>按开始时间倒序</span>
        </div>
      </div>

      <div className="col-side">
        <div className="card">
          <div className="rh">
            <h3>近 7 日发布</h3>
            <span className="t10 faint">共 {health.total} 次</span>
          </div>
          <div className="spark">
            {week.map((d) => (
              <i
                key={d.key}
                className={d.now ? 'now' : undefined}
                style={{ height: `${Math.max(6, (d.count / health.max) * 100)}%` }}
                title={`${d.key} · ${d.count} 次`}
              />
            ))}
          </div>
          <div className="sparkx">
            {week.map((d) => <span key={d.key}>{d.label}</span>)}
          </div>
          <div className="row" style={{ marginTop: 14, gap: 0 }}>
            <div className="stat" style={{ paddingLeft: 0, border: 0 }}>
              <div className="lbl">成功率</div>
              <div className="num" style={{ fontSize: 17, color: 'var(--ok-ink)' }}>
                {health.rate.toFixed(1)}<i>%</i>
              </div>
            </div>
            <div className="stat" style={{ marginLeft: 18 }}>
              <div className="lbl">平均耗时</div>
              <div className="num" style={{ fontSize: 17 }}>{health.avg ? dur(health.avg) : '—'}</div>
            </div>
            <div className="stat" style={{ marginLeft: 18 }}>
              <div className="lbl">回滚</div>
              <div className="num" style={{ fontSize: 17, color: 'var(--warn-ink)' }}>{health.rollbacks}</div>
            </div>
          </div>
        </div>

        <div className="card">
          <div className="rh">
            <h3>环境矩阵</h3>
            <span className="t10 faint">当前版本</span>
          </div>
          {envMatrix.map((row) => (
            <div className="envrow" key={row.env}>
              <span className="dot" style={{ width: 6, height: 6, background: row.color }} />
              <span className="t115" style={{ width: 52, color: 'var(--ink2)' }}>{row.env}</span>
              <span className="t105 mono muted">{row.rel?.version ?? '—'}</span>
              <div className="spacer" />
              <span className="t10 faint">{row.note}</span>
            </div>
          ))}
        </div>

        <div className="card">
          <div className="rh">
            <h3>发布纪律</h3>
            <span className="t10 faint">团队约定</span>
          </div>
          <div className="rule">
            <span className="idx">01</span>
            <div><b>灰度必过</b><p>灰度 10% 观察错误率与 P95 延迟，任一超标自动中止。</p></div>
          </div>
          <div className="rule">
            <span className="idx">02</span>
            <div><b>健康校验后置</b><p>全量发布后触发探针与依赖连通性校验，失败自动回滚。</p></div>
          </div>
          <div className="rule">
            <span className="idx">03</span>
            <div><b>版本可追溯</b><p>每次发布绑定 commit、发布人与变更说明，回滚留审计。</p></div>
          </div>
        </div>

        <div className="card">
          <div className="rh">
            <h3>最近回滚</h3>
            <span className="t10 faint">共 {health.rollbacks} 次</span>
          </div>
          {rollbacks.length === 0 && <div className="t10 faint">最近没有回滚记录</div>}
          {rollbacks.map((r) => (
            <div className="envrow" key={r.id} style={{ alignItems: 'flex-start', padding: '6px 0' }}>
              <span className="dot" style={{ width: 6, height: 6, background: 'var(--orange)', boxShadow: '0 0 9px rgba(255,159,10,.7)', marginTop: 5 }} />
              <div style={{ minWidth: 0 }}>
                <div className="row g8">
                  <span className="t105 w600">{r.serviceName}</span>
                  <span className="t10 faint mono">{r.version} → {r.prevVersion ?? '上一版'}</span>
                </div>
                <div className="t10 faint" style={{ marginTop: 2 }}>{hm(r.startedAt)} · {r.note || '回滚记录'}</div>
              </div>
            </div>
          ))}
        </div>
      </div>

      <CreateReleaseModal
        open={creating}
        onClose={() => setCreating(false)}
        services={services}
        onCreated={(r) => {
          setReleases((prev) => [r, ...prev])
          pushToast(`发布已入队：${r.serviceName} ${r.version}`, 'success')
        }}
      />
    </>
  )
}

function segTone(s: ReleaseStep): string {
  if (s.status === 'success') return 'ok'
  if (s.status === 'failed') return 'bad'
  if (s.status === 'running') return 'run'
  return 'off'
}

function dur(ms: number): string {
  if (!ms) return '—'
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`
  const m = Math.floor(ms / 60_000)
  const s = Math.round((ms % 60_000) / 1000)
  return `${m}m${String(s).padStart(2, '0')}s`
}

function duration(r: Release): string {
  if (!r.finishedAt) return ''
  const ms = +new Date(r.finishedAt) - +new Date(r.startedAt)
  return ms > 0 ? dur(ms) : ''
}

function stepCount(r: Release): string {
  const done = r.steps.filter((s) => s.status === 'success').length
  return `${done}/${r.steps.length} 阶段`
}

function summary(r: Release): string {
  const failed = r.steps.find((s) => s.status === 'failed')
  const running = r.steps.find((s) => s.status === 'running')
  if (failed) return `${failed.label}失败 · ${failed.detail ?? '见步骤输出'}`
  if (running) return `当前 ${running.label}`
  if (r.status === 'rolled_back') return `已回滚至 ${r.prevVersion ?? '上一版'}`
  if (r.status === 'succeeded') {
    const last = r.steps[r.steps.length - 1]
    return `${stepCount(r)} · ${last?.detail ?? '健康校验通过'}`
  }
  return stepCount(r)
}

function CreateReleaseModal({
  open, onClose, services, onCreated,
}: {
  open: boolean
  onClose: () => void
  services: { id: string; name: string; version: string }[]
  onCreated: (r: Release) => void
}) {
  const [serviceId, setServiceId] = useState('')
  const [version, setVersion] = useState('')
  const [env, setEnv] = useState('prod')
  const [author, setAuthor] = useState('架构师')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const current = services.find((s) => s.id === serviceId)

  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      const r = await api.createRelease({ serviceId, version, env, author, note })
      onCreated(r)
      onClose()
      setVersion('')
      setNote('')
    } catch (err) {
      setError((err as ApiError).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="发起一次发布"
      footer={
        <>
          <Button onClick={onClose}>取消</Button>
          <Button variant="primary" onClick={submit} disabled={!serviceId || !version} loading={busy}>
            {busy ? '提交中…' : '进入发布流水'}
          </Button>
        </>
      }
    >
      <div className="col" style={{ gap: 12 }}>
        <Select
          label="目标服务"
          size="sm"
          value={serviceId}
          onChange={setServiceId}
          placeholder="选择服务"
          options={services.map((s) => ({ value: s.id, label: s.name, sublabel: `当前 ${s.version}` }))}
          block
          matchWidth
        />
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="目标版本" size="sm" value={version} onChange={setVersion} placeholder="v3.8.3" />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Select
              label="环境"
              size="sm"
              value={env}
              onChange={setEnv}
              options={[{ value: 'dev', label: 'dev' }, { value: 'staging', label: 'staging' }, { value: 'prod', label: 'prod' }]}
              block
              matchWidth
            />
          </div>
        </div>
        <Field label="发布人" size="sm" value={author} onChange={setAuthor} />
        <Field label="变更说明" size="sm" value={note} onChange={setNote} placeholder="本次改动要点" />
        {current && (
          <div className="t10 faint">
            流水线：构建镜像 → 单元测试 → 灰度 10% → 全量发布 → 健康校验。托管服务在全量发布后会真实重启进程。
          </div>
        )}
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
      </div>
    </Modal>
  )
}
