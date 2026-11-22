import { useId } from 'react'
import type { Sample } from '../api/types'
import { bytes } from '../lib/format'

/** Compact sparkline for table rows and KPI cards. */
export function Sparkline({
  data, width = 88, height = 28, color = 'var(--accent)', fill = true, strokeWidth = 1.6,
}: {
  data: number[]
  width?: number
  height?: number
  color?: string
  fill?: boolean
  strokeWidth?: number
}) {
  const gid = useId().replace(/:/g, '')
  if (!data || data.length < 2) {
    return <svg width={width} height={height} aria-hidden><line x1="0" y1={height / 2} x2={width} y2={height / 2} stroke="var(--line-strong)" strokeWidth="1" strokeDasharray="2 4" /></svg>
  }
  const max = Math.max(...data, 1)
  const min = Math.min(...data, 0)
  const span = max - min || 1
  const stepX = width / (data.length - 1)
  const pts = data.map((v, i) => {
    const x = i * stepX
    const y = height - 2 - ((v - min) / span) * (height - 4)
    return [x, y] as const
  })
  const line = pts.map(([x, y], i) => `${i === 0 ? 'M' : 'L'}${x.toFixed(2)},${y.toFixed(2)}`).join(' ')
  const area = `${line} L${width},${height} L0,${height} Z`

  return (
    <svg width={width} height={height} aria-hidden style={{ overflow: 'visible' }}>
      <defs>
        <linearGradient id={`sp-${gid}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity="0.34" />
          <stop offset="100%" stopColor={color} stopOpacity="0" />
        </linearGradient>
      </defs>
      {fill && <path d={area} fill={`url(#sp-${gid})`} />}
      <path d={line} fill="none" stroke={color} strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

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

/** Circular gauge with a gradient stroke. */
export function Ring({
  value, label, sub, color = 'var(--accent)', max = 100, size = 92,
}: {
  value: number
  label: string
  sub?: string
  color?: string
  max?: number
  size?: number
}) {
  const stroke = 7
  const r = (size - stroke) / 2
  const c = 2 * Math.PI * r
  const ratio = Math.max(0, Math.min(1, max === 0 ? 0 : value / max))
  const gid = useId().replace(/:/g, '')
  return (
    <div className="ring-item">
      <div className="ring-wrap" style={{ width: size, height: size }}>
        <svg width={size} height={size} style={{ transform: 'rotate(-90deg)' }}>
          <defs>
            <linearGradient id={`rg-${gid}`} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor={color} stopOpacity="0.55" />
              <stop offset="100%" stopColor={color} stopOpacity="1" />
            </linearGradient>
          </defs>
          <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="var(--track)" strokeWidth={stroke} />
          <circle
            cx={size / 2} cy={size / 2} r={r} fill="none"
            stroke={`url(#rg-${gid})`}
            strokeWidth={stroke}
            strokeLinecap="round"
            strokeDasharray={`${c * ratio} ${c}`}
            style={{ transition: 'stroke-dasharray 700ms cubic-bezier(.22,1,.36,1)' }}
          />
        </svg>
        <div className="ring-center">
          <div>
            <div className="ring-value">{sub ?? Math.round(value)}</div>
            <div className="ring-label">{label}</div>
          </div>
        </div>
      </div>
    </div>
  )
}
