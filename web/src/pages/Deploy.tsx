import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { api, ApiError } from '../api/client'
import type { DeployJob, DeployScope, DeployTarget } from '../api/types'
import { useLive } from '../hooks/useLive'
import { hm, relative } from '../lib/format'
import { Icon, type IconName } from '../components/Icons'

const SCOPE_ITEMS: { key: keyof DeployScope; label: string; hint: string }[] = [
  { key: 'code', label: '代码', hint: '前端构建 + 后端源码同步' },
  { key: 'sdk', label: 'SDK', hint: '三个本地 SDK 含 dist 构建' },
  { key: 'data', label: '数据', hint: 'SQLite 一致性快照 + 密钥文件' },
  { key: 'env', label: '配置', hint: '.env 生产参数下发' },
]

const emptyScope = (): DeployScope => ({ code: false, sdk: false, data: false, env: false })

const STATUS: Record<string, { label: string; tone: 'ok' | 'run' | 'warn' | 'crit' | 'idle'; icon: IconName }> = {
  queued: { label: '排队中', tone: 'idle', icon: 'clock' },
  running: { label: '上线中', tone: 'run', icon: 'deploy' },
  succeeded: { label: '上线成功', tone: 'ok', icon: 'check' },
  failed: { label: '上线失败', tone: 'crit', icon: 'close' },
}

export default function Deploy() {
  const { liveDeploys, pushToast } = useLive()
  const [targets, setTargets] = useState<DeployTarget[]>([])
  const [jobs, setJobs] = useState<DeployJob[]>([])
  const [dryRun, setDryRun] = useState(false)
  const [scopes, setScopes] = useState<Record<string, DeployScope>>({})
  const [versions, setVersions] = useState<Record<string, string>>({})
  const [launching, setLaunching] = useState<string | null>(null)
  const [expanded, setExpanded] = useState<string | null>(null)
  const heroRef = useRef<HTMLDivElement | null>(null)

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

  // 顶栏「部署目标」把焦点带回目标卡
  useEffect(() => {
    const focus = () => heroRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    window.addEventListener('lingua:focus-target', focus)
    return () => window.removeEventListener('lingua:focus-target', focus)
  }, [])

  const merged = useMemo(() => {
    const list = jobs.map((j) => liveDeploys[j.id] ?? j)
    const extras = Object.values(liveDeploys).filter((j) => !jobs.some((x) => x.id === j.id))
    return [...extras, ...list].sort((a, b) => +new Date(b.startedAt) - +new Date(a.startedAt))
  }, [jobs, liveDeploys])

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

  // 目标健康：从最近一次带输出的预检 / 环境准备阶段里读真实数据，解析不到就显示未采集
  const health = useMemo(() => {
    const job = merged.find((j) => j.steps?.some((s) => s.key === 'preflight' && s.output))
    const pre = job?.steps.find((s) => s.key === 'preflight')?.output ?? ''
    const boot = job?.steps.find((s) => s.key === 'bootstrap-env')?.output ?? ''
    const kernel = /Linux\s+([\d][\w.\-]*)/.exec(pre)?.[1]
    const fs = /([\d.]+)([GT])\s+([\d.]+)([GT])\s+([\d.]+)([GT])\s+(\d+)%/.exec(pre)
    const node = /node=v?([\d.]+)/.exec(boot)?.[1]
    const npm = /npm=([\d.]+)/.exec(boot)?.[1]
    return {
      at: job?.startedAt,
      kernel,
      node,
      npm,
      diskUsed: fs ? `${fs[3]}${fs[4]}` : undefined,
      diskSize: fs ? `${fs[1]}${fs[2]}` : undefined,
      diskPct: fs ? Number(fs[7]) : undefined,
    }
  }, [merged])

  const lastOk = useMemo(() => merged.find((j) => j.status === 'succeeded'), [merged])
  const lastOkMs = lastOk?.finishedAt ? +new Date(lastOk.finishedAt) - +new Date(lastOk.startedAt) : 0
  const lastVerify = lastOk?.steps.find((s) => s.key === 'verify')?.output?.trim()

  return (
    <>
      <div className="col-main">
        {dryRun && (
          <div className="card soft">
            <div className="row g10">
              <span className="chip orange">演练模式</span>
              <span className="t10 muted">APP_DEPLOY_DRY_RUN=true —— 只记录将要执行的命令，不会连接服务器。首次接入请先用演练核对命令序列。</span>
            </div>
          </div>
        )}

        {targets.length === 0 && (
          <div className="card">
            <div className="t10 muted" style={{ padding: '14px 2px' }}>
              还没有部署目标：复制 config/deploy-targets.example.json 并填写后刷新
            </div>
          </div>
        )}

        {targets.map((t) => {
          const scope = scopes[t.id] ?? t.scope
          const reached = /试用至\s*(\d{4}-\d{2}-\d{2})/.exec(t.name)?.[1]
          return (
            <div className="card target hero" key={t.id} ref={heroRef}>
              <div className="row g10">
                <div className="tile run">
                  <Icon name="server" size={19} />
                </div>
                <div className="col" style={{ minWidth: 0 }}>
                  <div className="row g8">
                    <span className="t145 w650 truncate">{t.name.replace(/（试用至[^）]*）/, '')}</span>
                    <span className="chip">{t.id}</span>
                    {t.enableTls && <span className="chip green">HTTPS</span>}
                    <span className="chip orange">生产</span>
                  </div>
                  <div className="t105 muted mono truncate" style={{ marginTop: 5 }}>
                    {t.user}@{t.host}:{t.port} · {t.appDir} · {t.branch ?? 'main'}
                  </div>
                </div>
                <div className="spacer" />
                <span className={`pill ${lastOk ? 'ok' : 'idle'}`}>
                  <span className="pd" />{lastOk ? 'SSH 已连通 · 预检通过' : '尚未验证'}
                </span>
                <button className="btn icon" aria-label="目标配置" onClick={() => { void load() }}>
                  <Icon name="more" size={15} />
                </button>
              </div>

              <div className="hero-kv">
                <div>
                  <div className="k">试用到期</div>
                  <div className="v">{reached ?? '—'}</div>
                </div>
                <div>
                  <div className="k">访问域名</div>
                  <div className="v">{t.domain ?? '—'}</div>
                </div>
                <div>
                  <div className="k">运行环境</div>
                  <div className="v">
                    {health.kernel ? `Linux ${health.kernel.split('.').slice(0, 2).join('.')}` : 'Linux —'}
                    {health.node ? ` · Node ${health.node.split('.').slice(0, 2).join('.')}` : ''}
                  </div>
                </div>
                <div>
                  <div className="k">磁盘占用</div>
                  <div className="v">
                    {health.diskPct !== undefined ? `${health.diskUsed} / ${health.diskSize} · ${health.diskPct}%` : '未采集'}
                  </div>
                </div>
              </div>

              <div className="scope">
                {SCOPE_ITEMS.map((item) => (
                  <button
                    key={item.key}
                    className={`sc ${scope[item.key] ? 'on' : ''}`}
                    onClick={() => toggleScope(t.id, item.key)}
                    title={item.hint}
                    aria-pressed={scope[item.key]}
                  >
                    <span className="bx"><Icon name="check" size={10} /></span>
                    {item.label}
                  </button>
                ))}
                <span className="t10 faint" style={{ marginLeft: 4 }}>首次上线全选；日常更新只选「代码」</span>
              </div>

              <div className="launch">
                <div className="ifield" style={{ width: 180 }}>
                  <Icon name="branch" size={14} />
                  <input
                    placeholder="版本号（可选）"
                    value={versions[t.id] ?? ''}
                    onChange={(e) => setVersions((prev) => ({ ...prev, [t.id]: e.target.value }))}
                    aria-label="版本号"
                  />
                </div>
                <div className="row g8">
                  <span
                    className={`switch ${dryRun ? '' : 'on'}`}
                    aria-disabled="true"
                    title="由服务端 APP_DEPLOY_DRY_RUN 控制，前端不代改"
                  >
                    <i />
                  </span>
                  <span className="t10" style={{ color: dryRun ? 'var(--ink4)' : 'var(--blue-ink)' }}>
                    {dryRun ? '演练' : '真实上线'}
                  </span>
                </div>
                <div className="spacer" />
                <span className="t10 faint">8 个阶段 · 预计 3m10s</span>
                <button
                  className="btn primary"
                  style={{ height: 36, padding: '0 18px' }}
                  disabled={launching === t.id}
                  onClick={() => { void launch(t) }}
                >
                  <Icon name="releases" size={15} />
                  {launching === t.id ? '启动中…' : dryRun ? '演练上线' : '一键上线'}
                </button>
              </div>
            </div>
          )
        })}

        <div className="row" style={{ padding: '2px 4px 0' }}>
          <h3 className="t125 w650">上线记录</h3>
          <span className="t10 faint" style={{ marginLeft: 8 }}>每一步的真实命令输出可展开查看</span>
          <div className="spacer" />
          <span className="t10 faint">近 {merged.length} 条</span>
        </div>

        {merged.length === 0 && (
          <div className="card">
            <div className="t10 muted" style={{ padding: '14px 2px' }}>还没有上线记录：选择目标并点击「一键上线」</div>
          </div>
        )}

        {merged.map((j) => {
          const st = STATUS[j.status] ?? { label: j.status, tone: 'idle' as const, icon: 'clock' as IconName }
          const isOpen = expanded === j.id
          const scopeText = SCOPE_ITEMS.filter((item) => j.scope[item.key]).map((item) => item.label).join(' + ')
          const scopeChip = SCOPE_ITEMS.every((item) => j.scope[item.key]) ? '四件套' : scopeText || '未选范围'
          const failedAt = j.steps.findIndex((s) => s.status === 'failed')
          const skipped = failedAt >= 0 ? j.steps.slice(failedAt + 1) : []
          const failed = failedAt >= 0 ? j.steps[failedAt] : undefined
          const ms = j.finishedAt ? +new Date(j.finishedAt) - +new Date(j.startedAt) : 0
          return (
            <div key={j.id} className={`rl ${isOpen ? 'open' : ''} ${j.status === 'running' ? 'running' : ''}`}>
              <div className="row g10">
                <div className={`tile ${st.tone}`}>
                  <Icon name={st.icon} size={18} />
                </div>
                <div className="col" style={{ minWidth: 0 }}>
                  <div className="row g8">
                    <span className="nm truncate">{scopeChip === '四件套' ? '全量上线' : `${scopeChip} 上线`}</span>
                    <span className="ver">{j.version || j.id.slice(-6)}</span>
                    <span className={`chip ${failed ? 'red' : ''}`}>{failed ? `停在「${failed.label}」` : scopeChip}</span>
                  </div>
                  <div className="t10 muted truncate" style={{ marginTop: 4 }}>
                    {j.id} · {j.author || '—'} · {hm(j.startedAt)}（{relative(j.startedAt)}）
                    {ms > 0 ? ` · 用时 ${dur(ms)}` : ''}
                    {j.dryRun ? ' · 演练' : ''}
                  </div>
                </div>
                <div className="spacer" />
                <span className={`pill ${st.tone}`}>
                  <span className="pd" />{st.label}{ms > 0 && st.tone !== 'run' ? ` · ${dur(ms)}` : ''}
                </span>
                <button className="btn sm ghost" onClick={() => setExpanded(isOpen ? null : j.id)}>
                  {isOpen ? '收起' : '详情'}
                </button>
              </div>

              <div className="row g10" style={{ marginTop: 11 }}>
                <div className="pipe" style={{ maxWidth: 470 }}>
                  {j.steps.map((s) => (
                    <div
                      key={s.key}
                      className={`seg-b ${s.status === 'success' ? 'ok' : s.status === 'failed' ? 'bad' : s.status === 'running' ? 'run' : 'off'}`}
                      title={`${s.label} · ${s.status}`}
                    />
                  ))}
                </div>
                <div className="t10 faint">
                  {j.steps.filter((s) => s.status === 'success').length}/{j.steps.length} 阶段
                  {failed ? ` · ${failed.label}失败` : j.status === 'succeeded' ? ' · 健康检查通过' : ''}
                </div>
              </div>

              {isOpen && (
                <>
                  <div
                    className="steps"
                    style={{ marginTop: 12, gridTemplateColumns: `repeat(${Math.min(4, Math.max(1, j.steps.length))}, minmax(0,1fr))` }}
                  >
                    {j.steps.slice(0, failedAt >= 0 ? failedAt + 1 : j.steps.length).map((s) => (
                      <div key={s.key} className={`step ${s.status === 'failed' ? 'bad' : ''}`}>
                        <div className="sl">
                          <span className={`sdot ${s.status === 'success' ? '' : s.status === 'failed' ? 'bad' : s.status === 'running' ? 'run' : 'off'}`} />
                          <span className="truncate">{s.label}</span>
                          <span className="st">{s.durationMs ? dur(s.durationMs) : '—'}</span>
                        </div>
                        <div className="sd">{s.detail && s.detail.trim() !== s.label.trim() ? s.detail : firstLine(s.output) || '—'}</div>
                      </div>
                    ))}
                  </div>

                  {skipped.length > 0 && (
                    <div className="skip" style={{ marginTop: 8 }}>
                      <span className="sdot off" />
                      <span>后续 {skipped.length} 个阶段未执行：{skipped.map((s) => s.label).join(' / ')}</span>
                    </div>
                  )}

                  {failed?.output && (
                    <div className="termp" style={{ marginTop: 9 }}>
                      <div><span className="p">$</span> {failed.label}</div>
                      {failed.output.split('\n').slice(0, 8).map((line, i) => (
                        <div key={i} className={/fatal|error|✗|失败/i.test(line) ? 'e' : 'd'}>{line || ' '}</div>
                      ))}
                      <div style={{ marginTop: 2 }}>
                        <span className="e">✗ {failed.label}失败</span>
                        <span className="d"> · 后续阶段已停止 · 命令输出全部保留</span>
                      </div>
                    </div>
                  )}

                  {j.note && <div className="note" style={{ marginTop: 10 }}>变更说明：{j.note}</div>}
                </>
              )}
            </div>
          )
        })}

        <div className="row" style={{ padding: '2px 6px' }}>
          <span className="t10 faint">
            {merged.length
              ? `最近 ${merged.length} 条上线记录 · 失败停在「${merged.find((j) => j.status === 'failed')?.steps.find((s) => s.status === 'failed')?.label ?? '—'}」`
              : '还没有上线记录'}
          </span>
          <div className="spacer" />
          <span className="t10" style={{ color: 'var(--blue-ink)' }}>按开始时间倒序</span>
        </div>
      </div>

      <div className="col-side">
        <div className="card">
          <div className="rh">
            <h3>目标健康</h3>
            <span className="t10 faint">{health.at ? `${hm(health.at)} 采集` : '未采集'}</span>
          </div>
          <div className="row" style={{ justifyContent: 'space-between', padding: '2px 2px 0' }}>
            <div className="col" style={{ alignItems: 'center', gap: 7 }}>
              <div className="ring" style={{ ['--c']: 'var(--cyan)', ['--p']: health.diskPct ?? 0 } as CSSProperties}>
                <b>{health.diskPct !== undefined ? <>{health.diskPct}<i>%</i></> : '—'}</b>
              </div>
              <span className="t10 faint">磁盘</span>
            </div>
            <div className="col" style={{ alignItems: 'center', gap: 7, opacity: 0.45 }}>
              <div className="ring" style={{ ['--c']: 'var(--green)', ['--p']: 0 } as CSSProperties}>
                <b>—</b>
              </div>
              <span className="t10 faint">内存</span>
            </div>
            <div className="col" style={{ alignItems: 'center', gap: 7, opacity: 0.45 }}>
              <div className="ring" style={{ ['--c']: 'var(--orange)', ['--p']: 0 } as CSSProperties}>
                <b>—</b>
              </div>
              <span className="t10 faint">CPU</span>
            </div>
          </div>
          <div style={{ marginTop: 13, borderTop: '1px solid var(--hair)', paddingTop: 9 }}>
            <div className="envrow" style={{ border: 0, padding: '4px 0' }}>
              <span className="t10 faint" style={{ width: 64 }}>内核</span>
              <span className="t10 mono muted truncate">{health.kernel ? `Linux ${health.kernel}` : '未采集'}</span>
            </div>
            <div className="envrow" style={{ border: 0, padding: '4px 0' }}>
              <span className="t10 faint" style={{ width: 64 }}>运行时</span>
              <span className="t10 mono muted truncate">
                {health.node ? `Node ${health.node}` : 'Node —'}{health.npm ? ` / npm ${health.npm.split('.').slice(0, 2).join('.')}` : ''}
              </span>
            </div>
            <div className="envrow" style={{ border: 0, padding: '4px 0' }}>
              <span className="t10 faint" style={{ width: 64 }}>应用目录</span>
              <span className="t10 mono muted truncate">{targets[0]?.appDir ?? '—'}</span>
            </div>
          </div>
        </div>

        <div className="card">
          <div className="rh">
            <h3>上线纪律</h3>
            <span className="t10 faint">可重复 · 可审计</span>
          </div>
          <div className="rule">
            <span className="idx">01</span>
            <div><b>四件套首次全选</b><p>SQLite 在线一致性快照，避免只拷 app.db 丢失 WAL。</p></div>
          </div>
          <div className="rule">
            <span className="idx">02</span>
            <div><b>SDK 逐个校验</b><p>dist 不入库，阶段内构建并校验 dist/*.cjs 产物存在。</p></div>
          </div>
          <div className="rule">
            <span className="idx">03</span>
            <div><b>单目标单任务</b><p>同一目标同时只允许一个进行中的上线任务。</p></div>
          </div>
          <div className="rule">
            <span className="idx">04</span>
            <div><b>先演练再执行</b><p>改配置后先跑演练，核对命令序列再真实下发。</p></div>
          </div>
        </div>

        <div className="card tint-green">
          <div className="rh">
            <h3>最近一次成功</h3>
            <span className="t10" style={{ color: 'var(--ok-ink)' }}>{lastOk?.finishedAt ? hm(lastOk.finishedAt) : '—'}</span>
          </div>
          {lastOk ? (
            <>
              <div className="row g8">
                <span className="pill ok"><span className="pd" />{dur(lastOkMs)}</span>
                <span className="t10 muted">
                  {lastOk.steps.filter((s) => s.status === 'success').length}/{lastOk.steps.length} 阶段通过
                </span>
              </div>
              <div className="t10 faint" style={{ marginTop: 9, lineHeight: 1.55 }}>
                健康检查 · {lastVerify ? (/("status"\s*:\s*"?ready"?)/i.test(lastVerify) ? '探针返回 ready' : lastVerify.slice(0, 40)) : '探针通过'}<br />
                事件已写入审计 deploy.succeeded
              </div>
            </>
          ) : (
            <div className="t10 faint">还没有成功的上线记录</div>
          )}
        </div>
      </div>
    </>
  )
}

function dur(ms: number): string {
  if (!ms) return '—'
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`
  const m = Math.floor(ms / 60_000)
  const s = Math.round((ms % 60_000) / 1000)
  return `${m}m${String(s).padStart(2, '0')}s`
}

function firstLine(text?: string): string {
  if (!text) return ''
  const line = text.split('\n').find((l) => l.trim())
  return line ? line.slice(0, 60) : ''
}
