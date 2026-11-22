import { useEffect, useState } from 'react'
import { api, getToken, setToken } from '../api/client'
import type { Meta } from '../api/types'
import { useLive } from '../hooks/useLive'
import { MODE_LABEL } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { Icon } from '../components/Icons'

export default function Settings() {
  const { services, pushToast, refresh } = useLive()
  const [meta, setMeta] = useState<Meta | null>(null)
  const [token, setTokenValue] = useState(getToken())

  useEffect(() => {
    api.meta().then(setMeta).catch(() => undefined)
  }, [])

  const save = () => {
    setToken(token.trim())
    pushToast(token.trim() ? '令牌已保存到本次会话' : '已清除令牌', 'success')
    window.setTimeout(() => { void refresh() }, 300)
  }

  return (
    <div className="col" style={{ gap: 16 }}>
      <div className="grid" style={{ gridTemplateColumns: '1fr 1fr', alignItems: 'start' }}>
        <Panel>
          <SectionHead title="运行环境" sub="来自服务端启动参数" />
          <dl className="kv">
            <dt>环境</dt><dd>{meta?.env ?? '—'}</dd>
            <dt>采集间隔</dt><dd>{meta ? `${meta.intervalSec}s` : '—'}</dd>
            <dt>服务清单</dt><dd className="mono" style={{ fontSize: 11 }}>{meta?.registry ?? '—'}</dd>
            <dt>数据目录</dt><dd className="mono" style={{ fontSize: 11 }}>{meta?.dataDir ?? '—'}</dd>
            <dt>日志保留</dt><dd>{meta ? `${meta.retention} 天` : '—'}</dd>
            <dt>只读模式</dt><dd>{meta?.readOnly ? '开启（禁止启停与发布）' : '关闭'}</dd>
            <dt>演示数据</dt><dd>{meta?.synthetic ? '允许（demo 服务显示模拟指标）' : '关闭'}</dd>
          </dl>
          <div className="divider" />
          <div className="tiny faint">
            配置文件位于仓库根目录的 .env，示例见 .env.example。服务清单可直接提交到 Git，由你与团队评审变更。
          </div>
        </Panel>

        <Panel>
          <SectionHead title="访问控制" sub="单入口管理台" />
          <div className="col" style={{ gap: 10 }}>
            <div>
              <div className="label" style={{ marginBottom: 5 }}>访问令牌（APP_API_TOKEN）</div>
              <div className="field">
                <Icon name="code" size={14} />
                <input
                  type="password"
                  value={token}
                  onChange={(e) => setTokenValue(e.target.value)}
                  placeholder={meta?.authRequired ? '服务端已开启鉴权，请填写令牌' : '服务端未开启鉴权（可选）'}
                />
              </div>
              <div className="tiny faint" style={{ marginTop: 5 }}>
                令牌仅保存在 sessionStorage，关闭标签页即失效；不会写入 localStorage。
              </div>
            </div>
            <div className="row" style={{ gap: 8 }}>
              <button className="btn primary" onClick={save}>保存并重连</button>
              <button className="btn" onClick={() => { setTokenValue(''); setToken(''); pushToast('已清除令牌', 'info') }}>清除</button>
            </div>
          </div>
        </Panel>
      </div>

      <Panel>
        <SectionHead
          title="服务清单与项目地址"
          sub={`${services.length} 个纳管单元 · 目录与仓库信息`}
          right={<span className="chip outline">registry.json</span>}
        />
        <div style={{ overflowX: 'auto' }}>
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 12 }}>
            <thead>
              <tr style={{ textAlign: 'left', color: 'var(--ink-4)', fontSize: 10.5, textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                <th style={{ padding: '6px 8px', fontWeight: 600 }}>服务</th>
                <th style={{ padding: '6px 8px', fontWeight: 600 }}>纳管方式</th>
                <th style={{ padding: '6px 8px', fontWeight: 600 }}>项目目录</th>
                <th style={{ padding: '6px 8px', fontWeight: 600 }}>仓库 / 分支</th>
                <th style={{ padding: '6px 8px', fontWeight: 600 }}>版本</th>
                <th style={{ padding: '6px 8px', fontWeight: 600 }}>负责人</th>
              </tr>
            </thead>
            <tbody>
              {services.map((s) => (
                <tr key={s.id} style={{ borderTop: '1px solid var(--line)' }}>
                  <td style={{ padding: '8px' }}>
                    <div style={{ fontWeight: 560 }}>{s.name}</div>
                    <div className="mono faint" style={{ fontSize: 10 }}>{s.id}</div>
                  </td>
                  <td style={{ padding: '8px' }}>
                    <span className="chip outline" style={{ height: 18 }}>{MODE_LABEL[s.mode]}</span>
                  </td>
                  <td className="mono" style={{ padding: '8px', fontSize: 10.5, color: 'var(--ink-3)' }}>{s.cwd || '—'}</td>
                  <td className="mono" style={{ padding: '8px', fontSize: 10.5, color: 'var(--ink-3)' }}>
                    {s.repoUrl ? `${s.repoUrl.replace('git@git.pcxx.internal:', '')} (${s.branch})` : '—'}
                  </td>
                  <td className="mono" style={{ padding: '8px' }}>{s.version}</td>
                  <td style={{ padding: '8px', color: 'var(--ink-2)' }}>{s.owner || '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Panel>

      <Panel>
        <SectionHead title="关于" />
        <div className="row" style={{ gap: 16, alignItems: 'flex-start' }}>
          <div className="brand-mark" style={{ width: 42, height: 42, borderRadius: 14, fontSize: 18 }}>L</div>
          <div className="col" style={{ gap: 4 }}>
            <strong style={{ fontSize: 14 }}>LinguaOps · 服务治理台</strong>
            <span className="tiny muted">外语学习宝典研发管理后台的配套运维平台 · v0.1.0</span>
            <span className="tiny faint">
              Go 单二进制（零第三方依赖）+ React 前端；指标 24h 内存环形缓冲 + 按日 JSONL 落盘；
              SSE 推送替代轮询；托管模式通过进程组启停，观测模式只读 PID/端口/日志。
            </span>
          </div>
        </div>
      </Panel>
    </div>
  )
}
