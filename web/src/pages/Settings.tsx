import { useEffect, useState } from 'react'
import {
  Badge, Button, Field, Meter, Ring, Segmented, Slider, Sparkline, Switch, Tooltip,
} from '@waiyubaodian/ui-kit'
import {
  THEMES, applyMode, applyTheme, resolveMode, resolveTheme, saveTheme, themeById,
  type ColorMode, type ThemeId,
} from '@waiyubaodian/ui-kit/theme'
import { api, getToken, setToken } from '../api/client'
import type { Meta } from '../api/types'
import { useLive } from '../hooks/useLive'
import { MODE_LABEL } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { Icon } from '../components/Icons'

const APPEARANCE_EVENT = 'lingua:appearance'

export default function Settings() {
  const { services, pushToast, refresh } = useLive()
  const [meta, setMeta] = useState<Meta | null>(null)
  const [token, setTokenValue] = useState(getToken())
  const [palette, setPalette] = useState<ThemeId>(() => resolveTheme('en'))
  const [mode, setMode] = useState<ColorMode>(() => resolveMode())
  const [previewWindow, setPreviewWindow] = useState('1h')
  const [previewRate, setPreviewRate] = useState(62)

  useEffect(() => {
    api.meta().then(setMeta).catch(() => undefined)
    const sync = () => {
      setPalette(resolveTheme('en'))
      setMode(resolveMode())
    }
    window.addEventListener(APPEARANCE_EVENT, sync)
    return () => window.removeEventListener(APPEARANCE_EVENT, sync)
  }, [])

  const choosePalette = (id: ThemeId) => {
    saveTheme('en', id)
    applyTheme(id, 'en')
    setPalette(id)
    window.dispatchEvent(new Event(APPEARANCE_EVENT))
  }
  const chooseMode = (dark: boolean) => {
    applyMode(dark ? 'dark' : 'light')
    setMode(dark ? 'dark' : 'light')
    window.dispatchEvent(new Event(APPEARANCE_EVENT))
  }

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
            <Field
              type="password"
              label="访问令牌（APP_API_TOKEN）"
              size="sm"
              leading={<Icon name="code" size={14} />}
              value={token}
              onChange={setTokenValue}
              placeholder={meta?.authRequired ? '服务端已开启鉴权，请填写令牌' : '服务端未开启鉴权（可选）'}
              hint="令牌仅保存在 sessionStorage，关闭标签页即失效；不会写入 localStorage。"
            />
            <div className="row" style={{ gap: 8 }}>
              <Button variant="primary" onClick={save}>保存并重连</Button>
              <Button onClick={() => { setTokenValue(''); setToken(''); pushToast('已清除令牌', 'info') }}>清除</Button>
            </div>
          </div>
        </Panel>
      </div>

      {/* 接入 UI Kit 的自证页：主题由 SDK 主题 API 驱动，控件全部来自组件库 */}
      <Panel>
        <SectionHead
          title="外观与组件库"
          sub="@waiyubaodian/ui-kit v0.2.0 · 令牌驱动的 iOS 27 流光玻璃"
          right={<Badge tone="success" dot>已接入</Badge>}
        />
        <div className="col" style={{ gap: 14 }}>
          <div className="row" style={{ gap: 10, flexWrap: 'wrap' }}>
            <span className="label">主题色</span>
            <div className="row" style={{ gap: 6 }}>
              {THEMES.map((t) => (
                <Tooltip key={t.id} content={`${t.name} · ${t.hint}`}>
                  <button
                    type="button"
                    onClick={() => choosePalette(t.id)}
                    aria-label={t.name}
                    aria-pressed={palette === t.id}
                    style={{
                      width: 22, height: 22, borderRadius: 8, background: t.swatch,
                      border: palette === t.id ? '2px solid var(--ink)' : '1px solid var(--line-strong)',
                      boxShadow: palette === t.id ? '0 0 0 3px var(--accent-wash)' : 'none',
                      transform: palette === t.id ? 'scale(1.08)' : 'none',
                      transition: 'all 220ms var(--ease-out)',
                    }}
                  />
                </Tooltip>
              ))}
            </div>
            <span className="tiny faint">{themeById(palette).name}</span>
            <div className="spacer" />
            <Switch label="深色外观" checked={mode === 'dark'} onChange={chooseMode} />
          </div>

          <div className="divider" />

          <div className="row" style={{ gap: 10, flexWrap: 'wrap', alignItems: 'center' }}>
            <Button size="sm" variant="primary">主按钮</Button>
            <Button size="sm">次按钮</Button>
            <Button size="sm" variant="ghost">幽灵</Button>
            <Button size="sm" variant="danger">危险</Button>
            <Badge tone="success" dot>运行中</Badge>
            <Badge tone="warning" dot>降级</Badge>
            <Badge outline>v0.2.0</Badge>
            <Tooltip content="Tooltip 由组件库统一提供，不依赖定位库">
              <Badge tone="info">悬浮说明</Badge>
            </Tooltip>
          </div>

          <div className="row" style={{ gap: 18, flexWrap: 'wrap', alignItems: 'center' }}>
            <div style={{ width: 148 }}><Meter value={38} label="CPU" /></div>
            <div style={{ width: 148 }}><Meter value={76} label="内存" /></div>
            <div style={{ width: 148 }}><Meter value={94} label="磁盘" /></div>
            <Ring value={62} size={64} label="整机" />
            <Sparkline data={[12, 18, 15, 24, 21, 30, 26, 34, 29, 38]} width={96} height={30} />
            <Segmented
              size="sm"
              value={previewWindow}
              onChange={setPreviewWindow}
              options={[{ value: '1h', label: '1h' }, { value: '6h', label: '6h' }, { value: '24h', label: '24h' }]}
            />
            <div style={{ width: 150 }}>
              <Slider label="示例滑块" value={previewRate} onChange={setPreviewRate} min={0} max={100} step={1} display={`${previewRate}%`} />
            </div>
          </div>
          <div className="tiny faint">以上为组件库外观预览，不与服务端配置联动。</div>
        </div>
      </Panel>

      <Panel>
        <SectionHead
          title="服务清单与项目地址"
          sub={`${services.length} 个纳管单元 · 目录与仓库信息`}
          right={<Badge outline>registry.json</Badge>}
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
                    <Badge size="sm" outline>{MODE_LABEL[s.mode]}</Badge>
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
              Go 单二进制（零第三方依赖）+ React 前端；界面接入 @waiyubaodian/ui-kit 流光玻璃组件库；
              指标 24h 内存环形缓冲 + 按日 JSONL 落盘；SSE 推送替代轮询；托管模式通过进程组启停，观测模式只读 PID/端口/日志。
            </span>
          </div>
        </div>
      </Panel>
    </div>
  )
}
