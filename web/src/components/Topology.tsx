import { useMemo, useState } from 'react'
import type { Graph, GraphNode } from '../api/types'
import { KIND_COLOR, KIND_LABEL, STATUS_LABEL } from '../lib/format'

const NODE_W = 162
const NODE_H = 54
const GAP_X = 18
const ROW_GAP = 56
const PAD = 28

interface Placed extends GraphNode {
  x: number
  y: number
}

export function Topology({
  graph, selected, onSelect, height,
}: {
  graph: Graph | null
  selected?: string | null
  onSelect?: (id: string) => void
  height?: number
}) {
  const [hover, setHover] = useState<string | null>(null)
  const [tip, setTip] = useState<{ x: number; y: number } | null>(null)

  const { nodes, edges, width, canvasHeight } = useMemo(() => {
    if (!graph || graph.nodes.length === 0) {
      return { nodes: [] as Placed[], edges: [], width: 900, canvasHeight: 400 }
    }
    const tiers = new Map<number, GraphNode[]>()
    for (const n of graph.nodes) {
      const list = tiers.get(n.tier) ?? []
      list.push(n)
      tiers.set(n.tier, list)
    }
    const tierKeys = [...tiers.keys()].sort((a, b) => a - b)
    const maxCount = Math.max(...[...tiers.values()].map((l) => l.length))
    const width = Math.max(760, maxCount * (NODE_W + GAP_X) - GAP_X + PAD * 2)
    const canvasHeight = tierKeys.length * (NODE_H + ROW_GAP) - ROW_GAP + PAD * 2

    const placed: Placed[] = []
    tierKeys.forEach((tier, row) => {
      const list = (tiers.get(tier) ?? []).slice().sort((a, b) => a.group.localeCompare(b.group) || a.id.localeCompare(b.id))
      const totalW = list.length * NODE_W + (list.length - 1) * GAP_X
      const startX = (width - totalW) / 2
      list.forEach((n, i) => {
        placed.push({ ...n, x: startX + i * (NODE_W + GAP_X), y: PAD + row * (NODE_H + ROW_GAP) })
      })
    })
    return { nodes: placed, edges: graph.edges, width, canvasHeight }
  }, [graph])

  const byId = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes])

  const active = hover ?? selected ?? null
  const related = useMemo(() => {
    if (!active) return null
    const set = new Set<string>([active])
    for (const e of edges) {
      if (e.from === active) set.add(e.to)
      if (e.to === active) set.add(e.from)
    }
    return set
  }, [active, edges])

  const activeEdges = useMemo(() => {
    if (!active) return null
    return new Set(edges.filter((e) => e.from === active || e.to === active).map((e) => `${e.from}->${e.to}`))
  }, [active, edges])

  const hovered = hover ? byId.get(hover) : null

  return (
    <div
      className="topo-wrap"
      style={{ height }}
      onMouseMove={(e) => {
        const rect = e.currentTarget.getBoundingClientRect()
        setTip({ x: e.clientX - rect.left, y: e.clientY - rect.top })
      }}
    >
      <svg
        className={`topo-svg ${active ? 'focused' : ''}`}
        viewBox={`0 0 ${width} ${canvasHeight}`}
        preserveAspectRatio="xMidYMid meet"
        style={height ? { maxHeight: height } : undefined}
        onMouseLeave={() => { setHover(null); setTip(null) }}
      >
        <defs>
          <marker id="arrow" viewBox="0 0 8 8" refX="6" refY="4" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
            <path d="M0,0 L7,4 L0,8 z" fill="var(--ink-4)" />
          </marker>
          <linearGradient id="edge-grad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--accent)" stopOpacity="0.55" />
            <stop offset="100%" stopColor="var(--accent)" stopOpacity="0.18" />
          </linearGradient>
        </defs>

        {edges.map((e) => {
          const from = byId.get(e.from)
          const to = byId.get(e.to)
          if (!from || !to) return null
          const x1 = from.x + NODE_W / 2
          const y1 = from.y + NODE_H
          const x2 = to.x + NODE_W / 2
          const y2 = to.y
          const mid = (y1 + y2) / 2
          const key = `${e.from}->${e.to}`
          const isActive = activeEdges ? activeEdges.has(key) : false
          return (
            <path
              key={key}
              className={`topo-edge ${isActive ? 'related' : ''}`}
              d={`M${x1},${y1} C${x1},${mid} ${x2},${mid} ${x2},${y2 - 6}`}
              fill="none"
              stroke={isActive ? 'var(--accent)' : 'url(#edge-grad)'}
              strokeWidth={isActive ? 1.9 : 1.2}
              markerEnd="url(#arrow)"
            />
          )
        })}

        {nodes.map((n) => {
          const isRelated = related ? related.has(n.id) : true
          return (
            <g
              key={n.id}
              className={`topo-node ${isRelated ? 'related' : ''}`}
              transform={`translate(${n.x},${n.y})`}
              onMouseEnter={() => setHover(n.id)}
              onClick={() => onSelect?.(n.id)}
            >
              <rect
                className="node-bg"
                width={NODE_W}
                height={NODE_H}
                rx={16}
                fill={selected === n.id ? 'var(--glass-hi)' : 'var(--glass-mid)'}
                stroke={selected === n.id ? 'var(--accent)' : 'var(--edge-soft)'}
                strokeWidth={selected === n.id ? 1.6 : 1}
              />
              <rect width={4} height={NODE_H - 18} x={0} y={9} rx={2} fill={KIND_COLOR[n.kind] ?? 'var(--ink-4)'} opacity={0.9} />
              <circle cx={20} cy={20} r={3.6} fill={statusColor(n.status)} />
              <text x={31} y={24} fontSize={12} fontWeight={600} fill="var(--ink)" style={{ letterSpacing: '-0.02em' }}>
                {n.name.length > 11 ? `${n.name.slice(0, 11)}…` : n.name}
              </text>
              <text x={20} y={42} fontSize={9.5} fill="var(--ink-4)" fontFamily="var(--font-mono)">
                {n.id}{n.port ? `:${n.port}` : ''}
              </text>
              <text x={NODE_W - 12} y={24} fontSize={9.5} textAnchor="end" fill="var(--ink-3)">
                {KIND_LABEL[n.kind]}
              </text>
              <text x={NODE_W - 12} y={42} fontSize={9.5} textAnchor="end" fill="var(--ink-4)">
                {n.dependents > 0 ? `${n.dependents} 个调用方` : '无上游'}
              </text>
            </g>
          )
        })}
      </svg>

      {hovered && tip && (
        <div className="topo-tip" style={{ left: tip.x + 14, top: tip.y + 10 }}>
          <div style={{ fontWeight: 620 }}>{hovered.name}</div>
          <div className="tiny faint mono">{hovered.id}</div>
          <div className="tiny" style={{ marginTop: 6 }}>
            状态：{STATUS_LABEL[hovered.status] ?? hovered.status} · 层级 L{hovered.tier}
          </div>
          <div className="tiny muted">{hovered.group}</div>
        </div>
      )}
    </div>
  )
}

function statusColor(status: string): string {
  switch (status) {
    case 'running': return 'var(--ok)'
    case 'degraded': return 'var(--warn)'
    case 'crashed': return 'var(--crit)'
    case 'starting':
    case 'stopping': return 'var(--accent)'
    default: return 'var(--idle)'
  }
}
