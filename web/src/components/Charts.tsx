import { useId } from 'react'
import type { Sample } from '../api/types'
import { bytes } from '../lib/format'

// Sparkline 与 Ring 已沉淀进 UI Kit，宿主继续沿用原名字即可；
// AreaChart 绑定了后端的 Sample 结构，属于业务图表，留在宿主。
export { Sparkline, Ring } from '@waiyubaodian/ui-kit'

/** Responsive area chart used on the detail/metrics views. */
export function AreaChart({
  samples, metric, height = 190, color = 'var(--accent)', windowLabel,
}: {
  samples: Sample[]
  metric: 'cpu' | 'mem'
  height?: number
  color?: string
  windowLabel?: string
}) {
  const gid = useId().replace(/:/g, '')
  const W = 1000
  const H = 240
  const pad = { top: 14, right: 6, bottom: 10, left: 6 }

  const values = samples.map((s) => (metric === 'cpu' ? s.cpu : s.mem))
  const maxRaw = values.length ? Math.max(...values) : 1
  const max = metric === 'cpu' ? Math.max(20, Math.ceil(maxRaw / 10) * 10) : Math.max(maxRaw * 1.15, 1)

  const x = (i: number) => pad.left + (samples.length <= 1 ? 0 : (i / (samples.length - 1)) * (W - pad.left - pad.right))
  const y = (v: number) => pad.top + (1 - v / max) * (H - pad.top - pad.bottom)

  let line = ''
  samples.forEach((s, i) => {
    const v = metric === 'cpu' ? s.cpu : s.mem
    const px = x(i)
    const py = y(v)
    if (i === 0) { line = `M${px.toFixed(1)},${py.toFixed(1)}`; return }
    const prevX = x(i - 1)
    const prevV = metric === 'cpu' ? samples[i - 1].cpu : samples[i - 1].mem
    const prevY = y(prevV)
    const cx = (prevX + px) / 2
    line += ` C${cx.toFixed(1)},${prevY.toFixed(1)} ${cx.toFixed(1)},${py.toFixed(1)} ${px.toFixed(1)},${py.toFixed(1)}`
  })
  const area = samples.length ? `${line} L${x(samples.length - 1).toFixed(1)},${H - pad.bottom} L${pad.left},${H - pad.bottom} Z` : ''

  const ticks = [0, 0.25, 0.5, 0.75, 1]
  const firstAt = samples.length ? samples[0].t : 0
  const lastAt = samples.length ? samples[samples.length - 1].t : 0

  return (
    <div>
      <div style={{ position: 'relative', height }}>
        <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" style={{ width: '100%', height: '100%', display: 'block' }}>
          <defs>
            <linearGradient id={`ac-${gid}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={color} stopOpacity="0.38" />
              <stop offset="70%" stopColor={color} stopOpacity="0.08" />
              <stop offset="100%" stopColor={color} stopOpacity="0" />
            </linearGradient>
          </defs>
          {ticks.map((t) => (
            <line
              key={t}
              x1={0} x2={W}
              y1={pad.top + t * (H - pad.top - pad.bottom)}
              y2={pad.top + t * (H - pad.top - pad.bottom)}
              stroke="var(--line)"
              strokeWidth="1"
              vectorEffect="non-scaling-stroke"
            />
          ))}
          {area && <path d={area} fill={`url(#ac-${gid})`} />}
          {line && <path d={line} fill="none" stroke={color} strokeWidth="2" vectorEffect="non-scaling-stroke" strokeLinecap="round" />}
        </svg>
        <div style={{ position: 'absolute', top: 0, left: 0, fontSize: 10.5, color: 'var(--ink-4)' }}>
          {metric === 'cpu' ? `${max}%` : bytes(max)}
        </div>
        <div style={{ position: 'absolute', bottom: 0, right: 0, fontSize: 10.5, color: 'var(--ink-4)' }}>
          {metric === 'cpu' ? '0%' : '0 B'}
        </div>
      </div>
      <div className="row" style={{ justifyContent: 'space-between', fontSize: 10.5, color: 'var(--ink-4)', marginTop: 4 }}>
        <span>{firstAt ? new Date(firstAt).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' }) : '—'}</span>
        {windowLabel && <span className="faint">{windowLabel}</span>}
        <span>{lastAt ? new Date(lastAt).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' }) : '—'}</span>
      </div>
    </div>
  )
}
