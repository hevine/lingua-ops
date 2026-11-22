import { useCallback, useEffect, useMemo, useState } from 'react'
import { api, ApiError } from '../api/client'
import type { Release } from '../api/types'
import { useLive } from '../hooks/useLive'
import { dateTime, relative } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { Pipeline } from '../components/Pipeline'
import { Modal } from '../components/Overlay'
import { Icon } from '../components/Icons'

const STATUS: Record<string, { label: string; color: string }> = {
  queued: { label: '排队中', color: 'var(--ink-3)' },
  running: { label: '发布中', color: 'var(--accent)' },
  succeeded: { label: '发布成功', color: 'var(--ok)' },
  failed: { label: '发布失败', color: 'var(--crit)' },
  rolled_back: { label: '已回滚', color: 'var(--warn)' },
}

export default function Releases() {
  const { services, liveReleases, pushToast } = useLive()
  const [releases, setReleases] = useState<Release[]>([])
  const [creating, setCreating] = useState(false)
  const [expanded, setExpanded] = useState<string | null>(null)

  const load = useCallback(async () => {
    try {
      const res = await api.releases(40)
      setReleases(res.releases)
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }, [pushToast])

  useEffect(() => { void load() }, [load])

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

  const stats = useMemo(() => ({
    total: merged.length,
    ok: merged.filter((r) => r.status === 'succeeded').length,
    active: merged.filter((r) => r.status === 'running' || r.status === 'queued').length,
    failed: merged.filter((r) => r.status === 'rolled_back' || r.status === 'failed').length,
  }), [merged])

  return (
    <div className="col" style={{ gap: 16 }}>
      <Panel tight>
        <div className="row" style={{ gap: 18 }}>
          <Stat label="发布记录" value={stats.total} />
          <Stat label="成功" value={stats.ok} color="var(--ok)" />
          <Stat label="进行中" value={stats.active} color="var(--accent)" />
          <Stat label="失败/回滚" value={stats.failed} color="var(--warn)" />
          <div className="spacer" />
          <button className="btn" onClick={() => { void load() }}><Icon name="refresh" size={13} />刷新</button>
          <button className="btn primary" onClick={() => setCreating(true)}><Icon name="plus" size={13} />发起发布</button>
        </div>
      </Panel>

      {merged.length === 0 && <Panel><div className="empty">还没有发布记录</div></Panel>}

      {merged.map((r) => {
        const st = STATUS[r.status] ?? { label: r.status, color: 'var(--ink-3)' }
        const isOpen = expanded === r.id
        return (
          <Panel key={r.id} lift>
            <div className="row" style={{ gap: 10 }}>
              <div style={{ width: 36, height: 36, borderRadius: 12, display: 'grid', placeItems: 'center', background: 'var(--glass-lo)', color: st.color }}>
                <Icon name="releases" size={17} />
              </div>
              <div className="col" style={{ gap: 2 }}>
                <div className="row" style={{ gap: 8 }}>
                  <strong style={{ fontSize: 13.5 }}>{r.serviceName}</strong>
                  <span className="chip outline" style={{ height: 18 }}>{r.env}</span>
                  <span className="mono" style={{ fontSize: 12 }}>{r.version}</span>
                  {r.prevVersion && <span className="tiny muted mono">从 {r.prevVersion}</span>}
                </div>
                <div className="tiny muted">
                  {r.id} · {r.commit} · {r.author} · {dateTime(r.startedAt)}（{relative(r.startedAt)}）
                </div>
              </div>
              <div className="spacer" />
              <span style={{ fontSize: 12, fontWeight: 600, color: st.color }}>{st.label}</span>
              {r.status === 'succeeded' && (
                <button className="btn sm" onClick={() => rollback(r.id)}>回滚</button>
              )}
              <button className="btn sm ghost" onClick={() => setExpanded(isOpen ? null : r.id)}>
                {isOpen ? '收起' : '步骤'}
              </button>
            </div>

            <div style={{ marginTop: 14 }}>
              <Pipeline steps={r.steps} />
            </div>

            {isOpen && (
              <div className="col" style={{ gap: 6, marginTop: 14 }}>
                {r.steps.map((s) => (
                  <div key={s.key} className="row" style={{ gap: 10, padding: '7px 10px', borderRadius: 10, background: 'var(--glass-lo)' }}>
                    <span className={`dot ${s.status === 'success' ? 'running' : s.status === 'failed' ? 'crashed' : s.status === 'running' ? 'starting' : 'stopped'}`} />
                    <span style={{ width: 88, fontSize: 12 }}>{s.label}</span>
                    <span className="tiny muted" style={{ flex: 1 }}>{s.detail ?? '—'}</span>
                    <span className="tiny faint mono">{s.durationMs ? `${(s.durationMs / 1000).toFixed(1)}s` : '—'}</span>
                  </div>
                ))}
                {r.note && <div className="tiny muted" style={{ marginTop: 4 }}>变更说明：{r.note}</div>}
              </div>
            )}
          </Panel>
        )
      })}

      <Panel>
        <SectionHead title="发布纪律" sub="外语学习宝典团队约定" />
        <div className="grid" style={{ gridTemplateColumns: 'repeat(3,1fr)', gap: 12 }}>
          <Discipline index="01" title="灰度必过" detail="灰度 10% 观察错误率与 P95 延迟，任一超标自动中止，不允许跳过。" />
          <Discipline index="02" title="健康校验后置" detail="全量发布完成即触发探针与依赖连通性校验，失败自动回滚到上一版本。" />
          <Discipline index="03" title="版本可追溯" detail="每次发布绑定 commit、发布人与变更说明，回滚同样留下审计记录。" />
        </div>
      </Panel>

      <CreateReleaseModal open={creating} onClose={() => setCreating(false)} services={services} onCreated={(r) => {
        setReleases((prev) => [r, ...prev])
        pushToast(`发布已入队：${r.serviceName} ${r.version}`, 'success')
      }} />
    </div>
  )
}

function Discipline({ index, title, detail }: { index: string; title: string; detail: string }) {
  return (
    <div className="glass" style={{ padding: '14px 16px', borderRadius: 18, background: 'var(--glass-lo)' }}>
      <div className="row" style={{ gap: 8 }}>
        <span className="mono" style={{ fontSize: 11, color: 'var(--accent)', fontWeight: 700 }}>{index}</span>
        <strong style={{ fontSize: 12.5 }}>{title}</strong>
      </div>
      <div className="tiny muted" style={{ marginTop: 6, lineHeight: 1.55 }}>{detail}</div>
    </div>
  )
}

function Stat({ label, value, color }: { label: string; value: number; color?: string }) {
  return (
    <div className="col" style={{ gap: 1 }}>
      <span className="tiny muted">{label}</span>
      <span className="num" style={{ fontSize: 19, fontWeight: 650, color }}>{value}</span>
    </div>
  )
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
          <button className="btn" onClick={onClose}>取消</button>
          <button className="btn primary" onClick={submit} disabled={busy || !serviceId || !version}>
            {busy ? '提交中…' : '进入发布流水'}
          </button>
        </>
      }
    >
      <div className="col" style={{ gap: 12 }}>
        <div>
          <div className="label" style={{ marginBottom: 5 }}>目标服务</div>
          <select className="field" value={serviceId} onChange={(e) => setServiceId(e.target.value)}>
            <option value="">选择服务</option>
            {services.map((s) => (
              <option key={s.id} value={s.id}>{s.name}（当前 {s.version}）</option>
            ))}
          </select>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>目标版本</div>
            <div className="field"><input value={version} onChange={(e) => setVersion(e.target.value)} placeholder="v3.8.3" /></div>
          </div>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>环境</div>
            <select className="field" value={env} onChange={(e) => setEnv(e.target.value)}>
              <option value="dev">dev</option>
              <option value="staging">staging</option>
              <option value="prod">prod</option>
            </select>
          </div>
        </div>
        <div>
          <div className="label" style={{ marginBottom: 5 }}>发布人</div>
          <div className="field"><input value={author} onChange={(e) => setAuthor(e.target.value)} /></div>
        </div>
        <div>
          <div className="label" style={{ marginBottom: 5 }}>变更说明</div>
          <div className="field"><input value={note} onChange={(e) => setNote(e.target.value)} placeholder="本次改动要点" /></div>
        </div>
        {current && (
          <div className="tiny muted">
            流水线：构建镜像 → 单元测试 → 灰度 10% → 全量发布 → 健康校验。托管服务在全量发布后会真实重启进程。
          </div>
        )}
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
      </div>
    </Modal>
  )
}
