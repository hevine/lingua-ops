import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import * as echarts from 'echarts/core'
import {
  BarChart, GaugeChart, HeatmapChart, LineChart, PieChart,
  type BarSeriesOption, type GaugeSeriesOption, type HeatmapSeriesOption,
  type LineSeriesOption, type PieSeriesOption,
} from 'echarts/charts'
import {
  GridComponent, LegendComponent, TitleComponent, TooltipComponent, VisualMapComponent,
  type GridComponentOption, type LegendComponentOption, type TitleComponentOption,
  type TooltipComponentOption, type VisualMapComponentOption,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { ComposeOption } from 'echarts/core'
import { Button, Select } from '@waiyubaodian/ui-kit'
import { api, ApiError } from '../api/client'
import type { PoolStats } from '../api/types'
import { useLive } from '../hooks/useLive'
import { Icon } from '../components/Icons'
import { Panel, SectionHead } from '../components/Glass'

/**
 * 模型池消耗分析（R-012）：消费 /api/pool/stats 的聚合口径。
 * 沙箱账由后端单独列出，不计入生产消耗。
 *
 * 图表按需注册（echarts/core），只引入实际用到的 5 种图与 5 个组件，
 * 避免全量 echarts 把主包推到 1.5MB。
 */

echarts.use([
  LineChart, BarChart, PieChart, GaugeChart, HeatmapChart,
  GridComponent, TooltipComponent, LegendComponent, TitleComponent, VisualMapComponent,
  CanvasRenderer,
])

type EChartsOption = ComposeOption<
  | LineSeriesOption | BarSeriesOption | PieSeriesOption | GaugeSeriesOption | HeatmapSeriesOption
  | GridComponentOption | TooltipComponentOption | LegendComponentOption
  | TitleComponentOption | VisualMapComponentOption
>

const RANGES = [
  { value: '7', label: '近 7 天' },
  { value: '14', label: '近 14 天' },
  { value: '30', label: '近 30 天' },
]

const fmt = (n: number) => n.toLocaleString('en-US')
const short = (n: number) => n >= 1_000_000 ? `${(n / 1_000_000).toFixed(1)}M` : n >= 1000 ? `${(n / 1000).toFixed(1)}k` : fmt(n)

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

const KINDS = ['对话', '向量', '语音合成', '语音识别', '图像', '3D', '全模态', '重排序']
const TIERS: Record<string, string> = { flash: '轻量', standard: '标准', pro: '旗舰', text: '文本', vision: '视觉' }

export default function PoolUsage() {
  const { pushToast } = useLive()
  const [days, setDays] = useState('14')
  const [stats, setStats] = useState<PoolStats | null>(null)
  const [loading, setLoading] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setStats(await api.poolStats(Number(days)))
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    } finally {
      setLoading(false)
    }
  }, [days, pushToast])

  useEffect(() => { void load() }, [load])

  const summary = stats?.summary
  const axis = useMemo(() => ({
    axisLine: { lineStyle: { color: cssVar('--line', '#d9e2ec') } },
    axisLabel: { color: cssVar('--ink-3', '#6b7c93'), fontSize: 10 },
    splitLine: { lineStyle: { color: cssVar('--line', '#e8eef5'), type: 'dashed' as const } },
  }), [])

  const options = useMemo(() => {
    const s = summary
    const empty: EChartsOption = { title: { text: '暂无数据', left: 'center', top: 'middle' } }
    if (!s) return { trend: empty, project: empty, kind: empty, modality: empty, tier: empty, success: empty, latency: empty, heat: empty }

    const trendDays = [...(stats?.days ?? [])].reverse()
    const trend: EChartsOption = {
      grid: { top: 32, left: 52, right: 46, bottom: 28 },
      tooltip: { trigger: 'axis' },
      legend: { top: 0, textStyle: { color: cssVar('--ink-3', '#6b7c93'), fontSize: 10 } },
      xAxis: { type: 'category', data: trendDays.map((d) => d.date.slice(5)), ...axis },
      yAxis: [
        { type: 'value', name: 'tokens', ...axis },
        { type: 'value', name: 'calls', ...axis, splitLine: { show: false } },
      ],
      series: [
        { name: '消耗 tokens', type: 'line', smooth: true, areaStyle: { opacity: 0.16 }, data: trendDays.map((d) => d.totalTokens) },
        { name: '调用次数', type: 'bar', yAxisIndex: 1, data: trendDays.map((d) => d.calls), barMaxWidth: 18 },
      ],
    }

    const pairs = (record: Record<string, number>) => Object.entries(record).sort((a, b) => b[1] - a[1])
    const pie = (data: Array<[string, number]>, label: string): EChartsOption => ({
      tooltip: { trigger: 'item', formatter: `{b}: {c} (${label})` },
      legend: { type: 'scroll', orient: 'vertical', right: 4, top: 'middle', textStyle: { color: cssVar('--ink-3', '#6b7c93'), fontSize: 10 } },
      series: [{
        type: 'pie', radius: ['42%', '68%'], center: ['36%', '52%'],
        label: { color: cssVar('--ink', '#243247'), fontSize: 10 },
        data: data.map(([name, value]) => ({ name, value })),
      }],
    })

    const bars = (data: Array<[string, number]>, name: string): EChartsOption => ({
      grid: { top: 16, left: 74, right: 28, bottom: 24 },
      tooltip: { trigger: 'axis' },
      xAxis: { type: 'value', ...axis },
      yAxis: { type: 'category', data: data.map(([key]) => key), ...axis },
      series: [{ name, type: 'bar', data: data.map(([, value]) => value), barMaxWidth: 20 }],
    })

    const projects = pairs(s.byProject ?? {})
    const kinds = pairs(s.byKind ?? {}).map(([key, value]): [string, number] => [KINDS.find((k) => k === key) ?? key, value])
    const modality = pairs(s.byModality ?? {}).map(([key, value]): [string, number] => [KINDS.find((k) => k.toLowerCase() === key) ?? key, value])
    const tier = pairs(s.byTier ?? {}).map(([key, value]): [string, number] => [TIERS[key] ?? key, value])
    const modelKind = pairs(s.byModelKind ?? {}).map(([key, value]): [string, number] => [TIERS[key] ?? key, value])

    const success: EChartsOption = {
      series: [{
        type: 'gauge', startAngle: 210, endAngle: -30, min: 0, max: 100,
        progress: { show: true, width: 14 }, axisLine: { lineStyle: { width: 14 } },
        pointer: { show: false }, axisTick: { show: false }, splitLine: { show: false }, axisLabel: { show: false },
        detail: { valueAnimation: true, formatter: '{value}%', fontSize: 24, color: cssVar('--ink', '#243247') },
        data: [{ value: Number((s.successRate * 100).toFixed(1)), name: '成功率' }],
      }],
    }

    const l = s.latency
    const latency: EChartsOption = {
      grid: { top: 22, left: 52, right: 20, bottom: 24 },
      tooltip: { trigger: 'axis' },
      xAxis: { type: 'category', data: ['平均', 'P50', 'P95', '最大'], ...axis },
      yAxis: { type: 'value', name: 'ms', ...axis },
      series: [{ type: 'bar', barMaxWidth: 40, data: [l.avgMs, l.p50Ms, l.p95Ms, l.maxMs].map((v) => Math.round(v)) }],
    }

    const heatProjects = projects.slice(0, 8).map(([key]) => key)
    const heatKinds = Array.from(new Set(Object.values(s.byProjectKind ?? {}).flatMap((v) => Object.keys(v)))).slice(0, 8)
    const heatData: Array<[number, number, number]> = []
    heatProjects.forEach((project, x) => heatKinds.forEach((kind, y) => {
      heatData.push([x, y, s.byProjectKind?.[project]?.[kind] ?? 0])
    }))
    const heatMax = Math.max(1, ...heatData.map((item) => item[2]))
    const heat: EChartsOption = heatProjects.length === 0 || heatKinds.length === 0
      ? empty
      : {
          grid: { top: 16, left: 92, right: 24, bottom: 52 },
          tooltip: { position: 'top' },
          xAxis: { type: 'category', data: heatProjects, ...axis },
          yAxis: { type: 'category', data: heatKinds, ...axis },
          visualMap: { min: 0, max: heatMax, calculable: true, orient: 'horizontal', left: 'center', bottom: 0, textStyle: { color: cssVar('--ink-3', '#6b7c93') } },
          series: [{ type: 'heatmap', data: heatData, label: { show: false }, emphasis: { itemStyle: { shadowBlur: 8 } } }],
        }

    return { trend, project: pie(projects, 'tokens'), kind: pie(kinds, 'tokens'), modality: bars(modality, 'tokens'), tier: bars(tier, 'tokens'), modelKind: bars(modelKind, 'tokens'), success, latency, heat }
  }, [axis, stats, summary])

  return (
    <div className="page-stack">
      <Panel>
        <SectionHead
          title="消耗总览"
          sub="以治理台 usage 账本为准；沙箱调用单列，不计入生产消耗"
          right={
            <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
              <Select size="sm" value={days} onChange={setDays} options={RANGES} />
              <Button size="sm" leading={<Icon name="refresh" size={13} />} onClick={() => { void load() }} loading={loading}>刷新</Button>
            </div>
          }
        />
        <div className="stat-grid">
          <div><span>生产消耗</span><strong>{short(summary?.totalTokens ?? 0)}</strong><small>tokens</small></div>
          <div><span>调用次数</span><strong>{fmt(summary?.calls ?? 0)}</strong><small>成功 {fmt(summary?.okCalls ?? 0)}</small></div>
          <div><span>成功率</span><strong>{((summary?.successRate ?? 0) * 100).toFixed(1)}%</strong><small>近 {days} 天</small></div>
          <div><span>P95 延迟</span><strong>{Math.round(summary?.latency?.p95Ms ?? 0)}</strong><small>ms</small></div>
          <div><span>沙箱消耗</span><strong>{short(summary?.sandboxTokens ?? 0)}</strong><small>独立记账</small></div>
        </div>
      </Panel>

      <Panel>
        <SectionHead title="每日消耗趋势" sub="token 消耗与调用次数（双轴）" />
        <Chart option={options.trend} height={280} />
      </Panel>

      <div className="grid-2">
        <Panel><SectionHead title="按项目" sub="哪个项目在消耗额度" /><Chart option={options.project} /></Panel>
        <Panel><SectionHead title="按用途" sub="kind：读 / 听 / 语法等" /><Chart option={options.kind} /></Panel>
      </div>

      <div className="grid-2">
        <Panel><SectionHead title="按模型类型" sub="对话 / 向量 / 语音 / 图像等" /><Chart option={options.modality} /></Panel>
        <Panel><SectionHead title="按能力档位" sub="flash / standard / pro" /><Chart option={options.tier} /></Panel>
      </div>

      <div className="grid-2">
        <Panel><SectionHead title="按模型形态" sub="文本 / 视觉" /><Chart option={options.modelKind} /></Panel>
        <Panel><SectionHead title="延迟分布" sub={`平均 ${Math.round(summary?.latency?.avgMs ?? 0)}ms · ${summary?.latency?.samples ?? 0} 个样本`} /><Chart option={options.latency} /></Panel>
      </div>

      <div className="grid-2">
        <Panel><SectionHead title="调用成功率" sub="okCalls / calls" /><Chart option={options.success} height={240} /></Panel>
        <Panel><SectionHead title="项目 × 用途" sub="token 消耗热力图" /><Chart option={options.heat} height={280} /></Panel>
      </div>
    </div>
  )
}
