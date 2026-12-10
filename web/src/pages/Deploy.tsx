import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button } from '@waiyubaodian/ui-kit'
import { api, ApiError } from '../api/client'
import type { DeployJob, DeployScope, DeployTarget } from '../api/types'
import { useLive } from '../hooks/useLive'
import { dateTime, relative } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { Pipeline } from '../components/Pipeline'
import { Icon } from '../components/Icons'

const STATUS: Record<string, { label: string; color: string }> = {
  queued: { label: '排队中', color: 'var(--ink-3)' },
  running: { label: '上线中', color: 'var(--accent)' },
  succeeded: { label: '上线成功', color: 'var(--ok)' },
  failed: { label: '上线失败', color: 'var(--crit)' },
}

const SCOPE_ITEMS: { key: keyof DeployScope; label: string; hint: string }[] = [
  { key: 'code', label: '代码', hint: '前端构建 + 后端源码同步' },
  { key: 'sdk', label: 'SDK', hint: '三个本地 SDK 含 dist 构建' },
  { key: 'data', label: '数据', hint: 'SQLite 一致性快照 + 密钥文件' },
  { key: 'env', label: '配置', hint: '.env 生产参数下发' },
]

const emptyScope = (): DeployScope => ({ code: false, sdk: false, data: false, env: false })

export default function Deploy() {
  const { liveDeploys, pushToast } = useLive()
  const [targets, setTargets] = useState<DeployTarget[]>([])
  const [jobs, setJobs] = useState<DeployJob[]>([])
  const [dryRun, setDryRun] = useState(false)
  const [scopes, setScopes] = useState<Record<string, DeployScope>>({})
  const [versions, setVersions] = useState<Record<string, string>>({})
  const [launching, setLaunching] = useState<string | null>(null)
  const [expanded, setExpanded] = useState<string | null>(null)

  const load = useCallback(async () => {
    try {
      const [t, j] = await Promise.all([api.deployTargets(), api.deployJobs(40)])
      setTargets(t.targets ?? [])
      setJobs(j.jobs ?? [])
      setDryRun(Boolean(t.dryRun))
      setScopes((prev) => {
        const next = { ...prev }
        for (const target of t.targets ?? []) {
          if (!next[target.id]) next[target.id] = { ...target.scope }
        }
        return next
      })
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }, [pushToast])

  useEffect(() => { void load() }, [load])

  const merged = useMemo(() => {
    const list = jobs.map((j) => liveDeploys[j.id] ?? j)
    const extras = Object.values(liveDeploys).filter((j) => !jobs.some((x) => x.id === j.id))
    return [...extras, ...list].sort((a, b) => +new Date(b.startedAt) - +new Date(a.startedAt))
  }, [jobs, liveDeploys])

  const stats = useMemo(() => ({
    total: merged.length,
    ok: merged.filter((j) => j.status === 'succeeded').length,
    active: merged.filter((j) => j.status === 'running' || j.status === 'queued').length,
    failed: merged.filter((j) => j.status === 'failed').length,
  }), [merged])

  const toggleScope = (targetId: string, key: keyof DeployScope) => {
    setScopes((prev) => ({
      ...prev,
      [targetId]: { ...(prev[targetId] ?? emptyScope()), [key]: !(prev[targetId]?.[key] ?? false) },
    }))
  }

  const launch = async (target: DeployTarget) => {
    const scope = scopes[target.id] ?? target.scope
    if (!SCOPE_ITEMS.some((item) => scope[item.key])) {
      pushToast('至少勾选一项：代码 / SDK / 数据 / 配置', 'error')
      return
    }
    setLaunching(target.id)
    try {
      const job = await api.runDeploy({
        targetId: target.id,
        scope,
        version: versions[target.id]?.trim() || undefined,
      })
      setJobs((prev) => [job, ...prev])
      setExpanded(job.id)
      pushToast(`${target.name} 上线任务已启动`, 'success')
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    } finally {
      setLaunching(null)
    }
  }

  return (
    <div className="col" style={{ gap: 16 }}>
      <Panel tight>
        <div className="row" style={{ gap: 18 }}>
          <Stat label="上线记录" value={stats.total} />
          <Stat label="成功" value={stats.ok} color="var(--ok)" />
          <Stat label="进行中" value={stats.active} color="var(--accent)" />
          <Stat label="失败" value={stats.failed} color="var(--crit)" />
          <div className="spacer" />
          <Button size="sm" leading={<Icon name="refresh" size={13} />} onClick={() => { void load() }}>刷新</Button>
        </div>
      </Panel>

      {dryRun && (
        <Panel>
          <div className="row" style={{ gap: 10 }}>
            <span className="chip outline" style={{ color: 'var(--warn)' }}>演练模式</span>
            <span className="tiny muted">APP_DEPLOY_DRY_RUN=true —— 只会记录将要执行的命令，不会连接服务器。首次接入请先用演练核对命令序列。</span>
          </div>
        </Panel>
      )}

      <SectionHead title="部署目标" sub="配置来自 config/deploy-targets.json；私钥只在服务端 .env 中按路径引用" />
      {targets.length === 0 && (
        <Panel><EmptyHint text="还没有部署目标：复制 config/deploy-targets.example.json 并填写后刷新" /></Panel>
      )}

      {targets.map((t) => {
        const scope = scopes[t.id] ?? t.scope
        return (
          <Panel key={t.id} lift>
            <div className="row" style={{ gap: 10 }}>
              <div style={{ width: 36, height: 36, borderRadius: 12, display: 'grid', placeItems: 'center', background: 'var(--glass-lo)', color: 'var(--accent)' }}>
                <Icon name="server" size={17} />
              </div>
              <div className="col" style={{ gap: 2 }}>
                <div className="row" style={{ gap: 8 }}>
                  <strong style={{ fontSize: 13.5 }}>{t.name}</strong>
                  <span className="chip outline" style={{ height: 18 }}>{t.id}</span>
                  {t.enableTls && <span className="chip outline" style={{ height: 18 }}>HTTPS</span>}
                </div>
                <div className="tiny muted mono">
                  {t.user}@{t.host}:{t.port} · {t.appDir} · {t.branch ?? 'main'}
                </div>
              </div>
              <div className="spacer" />
              <input
                className="input"
                style={{ width: 150 }}
                placeholder="版本号（可选）"
                value={versions[t.id] ?? ''}
                onChange={(e) => setVersions((prev) => ({ ...prev, [t.id]: e.target.value }))}
              />
              <Button
                size="sm"
                variant="primary"
                disabled={launching === t.id}
                leading={<Icon name="releases" size={13} />}
                onClick={() => { void launch(t) }}
              >
                {launching === t.id ? '启动中…' : dryRun ? '演练上线' : '一键上线'}
              </Button>
            </div>

            {t.description && <div className="tiny muted" style={{ marginTop: 10 }}>{t.description}</div>}

            <div className="row" style={{ gap: 8, marginTop: 12, flexWrap: 'wrap' }}>
              {SCOPE_ITEMS.map((item) => (
                <label
                  key={item.key}
                  className="chip outline"
                  style={{ height: 26, cursor: 'pointer', opacity: scope[item.key] ? 1 : 0.55 }}
                  title={item.hint}
                >
                  <input
                    type="checkbox"
                    checked={scope[item.key]}
                    onChange={() => toggleScope(t.id, item.key)}
                    style={{ marginRight: 6, accentColor: 'var(--accent)' }}
                  />
                  {item.label}
                </label>
              ))}
              <span className="tiny faint" style={{ marginLeft: 4 }}>
                首次上线全选；日常更新只选「代码」
              </span>
            </div>
          </Panel>
        )
      })}

      <SectionHead title="上线记录" sub="每一步的真实命令输出可在展开后查看，失败原因随记录持久化" />
      {merged.length === 0 && (
        <Panel><EmptyHint text="还没有上线记录：选择目标并点击「一键上线」" /></Panel>
      )}

      {merged.map((j) => {
        const st = STATUS[j.status] ?? { label: j.status, color: 'var(--ink-3)' }
        const isOpen = expanded === j.id
        const scopeText = SCOPE_ITEMS.filter((item) => j.scope[item.key]).map((item) => item.label).join(' + ')
        return (
          <Panel key={j.id} lift>
            <div className="row" style={{ gap: 10 }}>
              <div style={{ width: 36, height: 36, borderRadius: 12, display: 'grid', placeItems: 'center', background: 'var(--glass-lo)', color: st.color }}>
                <Icon name="releases" size={17} />
              </div>
              <div className="col" style={{ gap: 2 }}>
                <div className="row" style={{ gap: 8 }}>
                  <strong style={{ fontSize: 13.5 }}>{j.targetName}</strong>
                  <span className="mono" style={{ fontSize: 12 }}>{j.version}</span>
                  {j.dryRun && <span className="chip outline" style={{ height: 18 }}>演练</span>}
                </div>
                <div className="tiny muted">
                  {j.id} · {scopeText} · {j.author} · {dateTime(j.startedAt)}（{relative(j.startedAt)}）
                </div>
              </div>
              <div className="spacer" />
              <span style={{ fontSize: 12, fontWeight: 600, color: st.color }}>{st.label}</span>
              <button className="btn sm ghost" onClick={() => setExpanded(isOpen ? null : j.id)}>
                {isOpen ? '收起' : '详情'}
              </button>
            </div>

            <div style={{ marginTop: 14 }}>
              <Pipeline steps={j.steps} />
            </div>

            {isOpen && (
              <div className="col" style={{ gap: 8, marginTop: 14 }}>
                {j.steps.map((s) => (
                  <div key={s.key} className="col" style={{ gap: 4, padding: '8px 10px', borderRadius: 10, background: 'var(--glass-lo)' }}>
                    <div className="row" style={{ gap: 10 }}>
                      <span className={`dot ${s.status === 'success' ? 'running' : s.status === 'failed' ? 'crashed' : s.status === 'running' ? 'starting' : 'stopped'}`} />
                      <span style={{ width: 110, fontSize: 12 }}>{s.label}</span>
                      <span className="tiny muted" style={{ flex: 1 }}>{s.detail ?? '—'}</span>
                      <span className="tiny faint mono">{s.durationMs ? `${(s.durationMs / 1000).toFixed(1)}s` : '—'}</span>
                    </div>
                    {s.output && (
                      <pre className="mono tiny" style={{ margin: 0, whiteSpace: 'pre-wrap', maxHeight: 180, overflow: 'auto', color: 'var(--ink-3)' }}>
                        {s.output}
                      </pre>
                    )}
                  </div>
                ))}
                {j.note && <div className="tiny muted" style={{ marginTop: 4 }}>变更说明：{j.note}</div>}
              </div>
            )}
          </Panel>
        )
      })}

      <Panel>
        <SectionHead title="上线纪律" sub="把一次性部署变成可重复、可审计的流水线" />
        <div className="tiny muted" style={{ lineHeight: 1.9 }}>
          ① 首次上线勾选代码 / SDK / 数据 / 配置四项，执行器会先做 SQLite 在线一致性快照，避免只拷 app.db 丢失 WAL。<br />
          ② 三个 SDK 的 dist 不入库，阶段里会逐个构建并校验 dist/*.cjs 产物存在。<br />
          ③ 日常更新只勾「代码」，调用仓库自带 deploy.sh；全量则调用 bootstrap-aliyun-hk.sh。<br />
          ④ 任何阶段失败都会保留已执行命令的输出并停止后续步骤；目标上同时只允许一个进行中的任务。<br />
          ⑤ 演练模式下不产生任何远程变更，建议每次改配置后先演练一次。
        </div>
      </Panel>
    </div>
  )
}

function Stat({ label, value, color }: { label: string; value: number; color?: string }) {
  return (
    <div className="col" style={{ gap: 2 }}>
      <span className="tiny muted">{label}</span>
      <strong style={{ fontSize: 18, color: color ?? 'var(--ink)' }}>{value}</strong>
    </div>
  )
}

function EmptyHint({ text }: { text: string }) {
  return <div className="tiny muted" style={{ padding: '14px 2px' }}>{text}</div>
}
