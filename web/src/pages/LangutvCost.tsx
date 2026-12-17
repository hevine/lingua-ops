import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, LineChart, type BarSeriesOption, type LineSeriesOption } from 'echarts/charts'
import {
  GridComponent, LegendComponent, TooltipComponent,
  type GridComponentOption, type LegendComponentOption, type TooltipComponentOption,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { ComposeOption } from 'echarts/core'
import { Button, Select } from '@waiyubaodian/ui-kit'
import { api, ApiError } from '../api/client'
import type { LangutvCostReport, VideoQuotaAccount, VideoQuotaReport } from '../api/types'
import { useLive } from '../hooks/useLive'
import { Icon } from '../components/Icons'
import { Panel, SectionHead } from '../components/Glass'

/**
 * LanguTV 成本管理（C-002 / 方案 §8）：消费 /api/pool/cost 的聚合口径。
 *
 * 金额永远三列并列（决策 D-005）：等价成本（默认，按官方按量单价折算）/
 * 额度消耗（资源包内扣的量）/ 包外现金（只有包打空才可能不为 0）。
 * 未录入单价的调用不进合计，单独计数并在页面上标「待录入」。
 */

echarts.use([
  LineChart, BarChart, GridComponent, TooltipComponent, LegendComponent, CanvasRenderer,
])

type EChartsOption = ComposeOption<
  | LineSeriesOption | BarSeriesOption
  | GridComponentOption | TooltipComponentOption | LegendComponentOption
>

const RANGES = [
  { value: '7', label: '近 7 天' },
  { value: '14', label: '近 14 天' },
  { value: '30', label: '近 30 天' },
]

const GROUPS = [
  { value: 'node', label: '按节点' },
  { value: 'lang', label: '按语种' },
  { value: 'model', label: '按模型' },
  { value: 'modality', label: '按类型' },
]

const yuan = (value: number) => `¥${value.toFixed(2)}`
const fmt = (n: number) => n.toLocaleString('en-US')

/** 明细行与单价行用同一套栅格，靠 inline style 就够，不必往全局 CSS 里加新类 */
const detailRow: CSSProperties = {
  display: 'grid', gridTemplateColumns: '1.4fr 1fr 1.8fr 0.8fr 0.8fr', gap: 8,
  padding: '8px 4px', fontSize: 12, borderBottom: '1px solid var(--line, #e8eef5)',
}
const priceRow: CSSProperties = {
  display: 'grid', gridTemplateColumns: '1.4fr 0.8fr 1fr 1fr 1.2fr 1fr 0.8fr', gap: 8,
  padding: '8px 4px', fontSize: 12, borderBottom: '1px solid var(--line, #e8eef5)',
}

function cssVar(name: string, fallback: string): string {
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  return value || fallback
}

function Chart({ option, height = 260 }: { option?: EChartsOption; height?: number }) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!ref.current || !option) return
    const chart = echarts.init(ref.current, undefined, { renderer: 'canvas' })
    chart.setOption(option)
    const observer = new ResizeObserver(() => chart.resize())
    observer.observe(ref.current)
    return () => { observer.disconnect(); chart.dispose() }
  }, [option, height])
  return <div ref={ref} style={{ width: '100%', height }} />
}

/** 额度消耗的自然语言写法：token 按 k/M，图像按张，字符按字 */
function quotaText(summary: LangutvCostReport['summary']): string {
  const parts: string[] = []
  if (summary.quotaTokens > 0) parts.push(summary.quotaTokens >= 1_000_000
    ? `${(summary.quotaTokens / 1_000_000).toFixed(2)}M tokens`
    : `${fmt(summary.quotaTokens)} tokens`)
  // video-token 只出现在历史记录里（新上报已改 unit=second），仍给它一个可读标签
  const units: Record<string, string> = { image: '张', char: '字符', second: '秒', minute: '分钟', 'video-token': '视频 token' }
  for (const [unit, amount] of Object.entries(summary.quotaUnits ?? {})) {
    parts.push(`${fmt(amount)} ${units[unit] ?? unit}`)
  }
  return parts.length ? parts.join(' + ') : '—'
}

/** 一条套餐水位：已用 / 上限（limit=0 表示不设闸门）+ 百分比条 */
function QuotaWatermark({ label, account }: { label: string; account: VideoQuotaAccount }) {
  const hasLimit = account.limit > 0
  const percent = hasLimit ? Math.min(100, Math.round((account.used / account.limit) * 100)) : 0
  const remaining = hasLimit ? Math.max(0, account.limit - account.used) : 0
  return (
    <div style={{ marginBottom: 14 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12, color: 'var(--ink-3)' }}>
        <span>{label}</span>
        <span>
          已用 {fmt(account.used)} / {hasLimit ? `${fmt(account.limit)} ${account.unit}` : `不限 ${account.unit}`}
          {hasLimit ? ` · 剩余 ${fmt(remaining)}` : ''}
        </span>
      </div>
      <div style={{ height: 8, borderRadius: 999, background: 'var(--line, #e8eef5)', marginTop: 6 }}>
        <div style={{ width: `${percent}%`, height: '100%', borderRadius: 999, background: percent >= 90 ? '#d64545' : 'var(--accent, #3b82f6)' }} />
      </div>
      <div style={{ fontSize: 11, color: 'var(--ink-3)', marginTop: 4 }}>
        {hasLimit ? `已用 ${percent}%` : '未设月度闸门（用多少记多少）'}
      </div>
    </div>
  )
}

export default function LangutvCost() {
  const { pushToast } = useLive()
  const [days, setDays] = useState('30')
  const [groupBy, setGroupBy] = useState('node')
  const [report, setReport] = useState<LangutvCostReport | null>(null)
  const [loading, setLoading] = useState(false)
  const [videoQuota, setVideoQuota] = useState<VideoQuotaReport | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setReport(await api.poolCost(Number(days), groupBy))
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    } finally {
      setLoading(false)
    }
  }, [days, groupBy, pushToast])

  const loadQuota = useCallback(async () => {
    try {
      setVideoQuota(await api.poolVideoQuota())
    } catch {
      /* 视频账本读不到不打扰主成本面板：保留上次结果，面板自己显示原因 */
    }
  }, [])

  useEffect(() => { void load() }, [load])

  // 账本是 LanguTV 的本地 JSON：15 秒轮询一次，生成完片段就能看到水位变化
  useEffect(() => {
    void loadQuota()
    const timer = window.setInterval(() => { void loadQuota() }, 15_000)
    return () => window.clearInterval(timer)
  }, [loadQuota])

  const axis = useMemo(() => ({
    axisLine: { lineStyle: { color: cssVar('--line', '#d9e2ec') } },
    axisLabel: { color: cssVar('--ink-3', '#6b7c93'), fontSize: 10 },
    splitLine: { lineStyle: { color: cssVar('--line', '#e8eef5'), type: 'dashed' as const } },
  }), [])

  const empty: EChartsOption = { title: { text: '暂无数据', left: 'center', top: 'middle' } }
  const options = useMemo(() => {
    if (!report) return { trend: empty, group: empty }
    const trend: EChartsOption = report.daysTrend.length === 0 ? empty : {
      grid: { top: 32, left: 56, right: 48, bottom: 28 },
      tooltip: { trigger: 'axis' },
      legend: { top: 0, textStyle: { color: cssVar('--ink-3', '#6b7c93'), fontSize: 10 } },
      xAxis: { type: 'category', data: report.daysTrend.map((d) => d.date.slice(5)), ...axis },
      yAxis: [
        { type: 'value', name: '¥', ...axis },
        { type: 'value', name: '调用', ...axis, splitLine: { show: false } },
      ],
      series: [
        { name: '等价成本（¥）', type: 'line', smooth: true, areaStyle: { opacity: 0.16 }, data: report.daysTrend.map((d) => d.equivalentCost) },
        { name: '调用次数', type: 'bar', yAxisIndex: 1, data: report.daysTrend.map((d) => d.calls), barMaxWidth: 18 },
      ],
    }
    const rows = report.rows.slice(0, 12).reverse()
    const group: EChartsOption = rows.length === 0 ? empty : {
      grid: { top: 16, left: 92, right: 32, bottom: 24 },
      tooltip: { trigger: 'axis' },
      xAxis: { type: 'value', name: '¥', ...axis },
      yAxis: { type: 'category', data: rows.map((row) => row.label), ...axis },
      series: [{ name: '等价成本（¥）', type: 'bar', barMaxWidth: 18, data: rows.map((row) => row.equivalentCost) }],
    }
    return { trend, group }
  }, [axis, report])

  const summary = report?.summary
  const missing = report?.missingPrices ?? []
  const placeholders = (report?.prices ?? []).filter((price) => price.placeholder)

  return (
    <div className="page-stack">
      <Panel>
        <SectionHead
          title="LanguTV 成本总览"
          sub="等价成本按官方按量单价折算，默认列；额度消耗与包外现金并列展示。未录入单价的调用不计入合计"
          right={
            <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
              <Select size="sm" value={groupBy} onChange={setGroupBy} options={GROUPS} />
              <Select size="sm" value={days} onChange={setDays} options={RANGES} />
              <Button size="sm" leading={<Icon name="refresh" size={13} />} onClick={() => { void load() }} loading={loading}>刷新</Button>
            </div>
          }
        />
        <div className="stat-grid">
          <div>
            <span>等价成本</span>
            <strong>{yuan(summary?.equivalentCost ?? 0)}</strong>
            <small>近 {days} 天 · 按量单价折算</small>
          </div>
          <div>
            <span>额度消耗</span>
            <strong>{summary ? quotaText(summary) : '—'}</strong>
            <small>资源包内扣的量，不是当期现金</small>
          </div>
          <div>
            <span>包外现金</span>
            <strong>{yuan(summary?.cashOut ?? 0)}</strong>
            <small>包打空才会计费；图像按决策停图</small>
          </div>
          <div>
            <span>调用次数</span>
            <strong>{fmt(summary?.calls ?? 0)}</strong>
            <small>{summary?.unpricedCalls ? `${fmt(summary.unpricedCalls)} 次待录入单价` : '全部已定价'}</small>
          </div>
          <div>
            <span>占位价部分</span>
            <strong>{yuan(summary?.placeholderCost ?? 0)}</strong>
            <small>先用占位价上线，官方价补录后自动改写</small>
          </div>
        </div>
      </Panel>

      {missing.length > 0 && (
        <Panel>
          <SectionHead title="待录入单价" sub="这些「模型 | 单位」还没有价格行，金额不计入合计（不会静默按 0 处理）" />
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            {missing.map((item) => (
              <span key={item} className="chip">{item}</span>
            ))}
          </div>
        </Panel>
      )}

      <Panel>
        <SectionHead title="每日成本趋势" sub="等价成本与调用次数（双轴）" />
        <Chart option={options.trend} height={280} />
      </Panel>

      <div className="grid-2">
        <Panel>
          <SectionHead title={`成本构成 · ${GROUPS.find((g) => g.value === groupBy)?.label ?? ''}`} sub="按等价成本排序，取前 12 项" />
          <Chart option={options.group} height={300} />
        </Panel>
        <Panel>
          <SectionHead title="图像额度水位" sub="套餐内张数：已用 / 总量 / 日均 / 预计停图日" />
          {report?.image?.length ? (
            <div className="page-stack" style={{ padding: 4 }}>
              {report.image.map((item) => {
                const percent = item.capacity > 0 ? Math.min(100, Math.round((item.used / item.capacity) * 100)) : 0
                return (
                  <div key={item.model} style={{ marginBottom: 12 }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12, color: 'var(--ink-3)' }}>
                      <span>{item.model}</span>
                      <span>
                        {fmt(item.used)} / {item.capacity > 0 ? fmt(item.capacity) : '未登记资源包'} 张
                        {item.projectedStopDate ? ` · 预计 ${item.projectedStopDate} 停图` : ''}
                      </span>
                    </div>
                    <div style={{ height: 8, borderRadius: 999, background: 'var(--line, #e8eef5)', marginTop: 6 }}>
                      <div style={{ width: `${percent}%`, height: '100%', borderRadius: 999, background: percent >= 90 ? '#d64545' : 'var(--accent, #3b82f6)' }} />
                    </div>
                    <div style={{ fontSize: 11, color: 'var(--ink-3)', marginTop: 4 }}>
                      日均 {item.dailyAvg} 张 · 剩余 {fmt(item.remaining)} 张
                    </div>
                  </div>
                )
              })}
            </div>
          ) : (
            <div style={{ padding: 16, color: 'var(--ink-3)', fontSize: 12 }}>
              窗口内没有图像用量（或治理台还没登记 unit=image 资源包）
            </div>
          )}
        </Panel>
      </div>

      <Panel>
        <SectionHead
          title="视频额度水位"
          sub="只读 LanguTV 的 .data/video-quota.json · AFP = 火山 Agent Plan 燃料，Credits = 千问 Essential 额度"
          right={<span style={{ fontSize: 11, color: 'var(--ink-3)' }}>{videoQuota?.month ? `账期 ${videoQuota.month} · 15s 自动刷新` : '15s 自动刷新'}</span>}
        />
        {videoQuota?.configured ? (
          <div style={{ padding: 4 }}>
            {videoQuota.seedance && <QuotaWatermark label="Seedance（火山方舟）" account={videoQuota.seedance} />}
            {videoQuota.qwen && <QuotaWatermark label="千问 万相 3.0（百炼 Essential）" account={videoQuota.qwen} />}
            <div style={{ display: 'flex', gap: 16, flexWrap: 'wrap', fontSize: 12, color: 'var(--ink-3)', marginTop: 4 }}>
              <span>本月台账：{fmt(videoQuota.calls)} 次调用 · 共 {fmt(videoQuota.seconds)} 秒</span>
              {videoQuota.updatedAt && <span>账本更新于 {videoQuota.updatedAt.replace('T', ' ').slice(0, 19)}</span>}
            </div>
            {videoQuota.byModel.length > 0 && (
              <div style={{ marginTop: 12 }}>
                <div style={{ ...detailRow, gridTemplateColumns: '2fr 1fr 1fr', color: 'var(--ink-3)', fontWeight: 600 }}>
                  <span>模型</span>
                  <span style={{ textAlign: 'right' }}>调用次数</span>
                  <span style={{ textAlign: 'right' }}>计费秒数</span>
                </div>
                {videoQuota.byModel.map((row) => (
                  <div key={row.model} style={{ ...detailRow, gridTemplateColumns: '2fr 1fr 1fr' }}>
                    <span>{row.model}</span>
                    <span style={{ textAlign: 'right' }}>{fmt(row.calls)}</span>
                    <span style={{ textAlign: 'right' }}>{fmt(row.seconds)} 秒</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        ) : (
          <div style={{ padding: 16, color: 'var(--ink-3)', fontSize: 12 }}>
            {videoQuota?.reason ?? '正在读取 LanguTV 的视频账本…'}
          </div>
        )}
      </Panel>

      <Panel>
        <SectionHead title="成本明细" sub="同一行同时给出等价成本、额度消耗与调用次数" />
        <div>
          <div style={{ ...detailRow, color: 'var(--ink-3)', fontWeight: 600 }}>
            <span>{GROUPS.find((g) => g.value === groupBy)?.label ?? '分组'}</span>
            <span style={{ textAlign: 'right' }}>等价成本</span>
            <span style={{ textAlign: 'right' }}>额度消耗</span>
            <span style={{ textAlign: 'right' }}>调用次数</span>
            <span style={{ textAlign: 'right' }}>待录入</span>
          </div>
          {(report?.rows ?? []).map((row) => (
            <div key={row.key} style={detailRow}>
              <span>{row.label}</span>
              <span style={{ textAlign: 'right' }}>{yuan(row.equivalentCost)}</span>
              <span style={{ textAlign: 'right' }}>{quotaText(row)}</span>
              <span style={{ textAlign: 'right' }}>{fmt(row.calls)}</span>
              <span style={{ textAlign: 'right', color: row.unpricedCalls > 0 ? '#d64545' : 'var(--ink-3)' }}>
                {row.unpricedCalls > 0 ? `${fmt(row.unpricedCalls)} 次` : '—'}
              </span>
            </div>
          ))}
          {(report?.rows ?? []).length === 0 && (
            <div style={{ padding: 16, textAlign: 'center', color: 'var(--ink-3)', fontSize: 12 }}>窗口内还没有用量记录</div>
          )}
        </div>
      </Panel>

      <Panel>
        <SectionHead
          title="单价表"
          sub="按 effectiveFrom 版本化：补录新价只影响之后的用量；带「占位」的行不是官方报价"
        />
        <div>
          <div style={{ ...priceRow, color: 'var(--ink-3)', fontWeight: 600 }}>
            <span>模型</span>
            <span>单位</span>
            <span style={{ textAlign: 'right' }}>输入（元/M）</span>
            <span style={{ textAlign: 'right' }}>输出（元/M）</span>
            <span style={{ textAlign: 'right' }}>单价（元/单位）</span>
            <span>生效时间</span>
            <span>标记</span>
          </div>
          {(report?.prices ?? []).map((price) => (
            <div key={`${price.id}-${price.effectiveFrom}`} style={priceRow}>
              <span>{price.model}</span>
              <span>{price.unit}</span>
              <span style={{ textAlign: 'right' }}>{price.unit === 'token' ? price.inputPerM : '—'}</span>
              <span style={{ textAlign: 'right' }}>{price.unit === 'token' ? price.outputPerM : '—'}</span>
              <span style={{ textAlign: 'right' }}>{price.unit === 'token' ? '—' : price.perUnit}</span>
              <span>{price.effectiveFrom.slice(0, 10)}</span>
              <span>{price.placeholder ? <span className="chip">占位</span> : '官方价'}</span>
            </div>
          ))}
        </div>
        {placeholders.length > 0 && (
          <div style={{ padding: '8px 4px 0', fontSize: 12, color: 'var(--ink-3)' }}>
            {placeholders.length} 行仍是占位价，拿到官方报价后 PUT /api/pool/prices 补录即可，历史用量按当时的价重算。
          </div>
        )}
      </Panel>
    </div>
  )
}
