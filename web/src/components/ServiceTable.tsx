import { EmptyState, Meter } from '@waiyubaodian/ui-kit'
import { useLive } from '../hooks/useLive'
import type { ServiceView } from '../api/types'
import { bytes, KIND_COLOR, shortUptime } from '../lib/format'
import { KindChip, ModeBadge, StatusText } from './Status'
import { Sparkline } from './Charts'
import { Icon } from './Icons'

export function ServiceTable({
  items, onOpen, dense = false,
}: {
  items: ServiceView[]
  onOpen: (id: string) => void
  dense?: boolean
}) {
  const { cpuHistory, memHistory } = useLive()

  if (items.length === 0) {
    return <EmptyState title="没有符合条件的服务" hint="试试放宽类型或状态筛选" compact />
  }

  return (
    <div>
      <div className="svc-head">
        <span>服务</span>
        <span>类型</span>
        <span>状态</span>
        <span>运行时长</span>
        <span>CPU 占用</span>
        <span>内存</span>
        <span />
      </div>
      {items.map((s) => {
        const rt = s.runtime
        const memPct = rt.memPercent >= 0 ? Math.min(100, rt.memPercent) : 0
        const memTone = memPct > 85 ? 'danger' as const : memPct > 65 ? 'warning' as const : 'accent' as const
        return (
          <div
            key={s.id}
            className="svc-row"
            onClick={() => onOpen(s.id)}
            role="button"
            tabIndex={0}
            onKeyDown={(e) => { if (e.key === 'Enter') onOpen(s.id) }}
          >
            <div className="svc-name">
              <i style={{
                width: 3, height: 26, borderRadius: 3, flex: 'none',
                background: KIND_COLOR[s.kind] ?? 'var(--ink-4)', opacity: 0.85,
              }} />
              <div className="col" style={{ minWidth: 0 }}>
                <div className="row" style={{ gap: 6 }}>
                  <strong className="truncate">{s.name}</strong>
                  <ModeBadge mode={s.mode} />
                </div>
                <span className="svc-id truncate">
                  {s.id}{s.port ? `:${s.port}` : ''} · {s.version}
                </span>
              </div>
            </div>

            <div><KindChip kind={s.kind} /></div>

            <div><StatusText status={rt.status} /></div>

            <div className="svc-cell">{shortUptime(rt.uptimeSec)}</div>

            <div className="row" style={{ gap: 8 }}>
              <span className="svc-cell" style={{ width: 44, color: rt.cpu > 80 ? 'var(--crit)' : undefined }}>
                {rt.cpu.toFixed(1)}%
              </span>
              {!dense && <Sparkline data={cpuHistory[s.id] ?? []} width={72} height={22} color={KIND_COLOR[s.kind]} />}
            </div>

            <div className="col" style={{ gap: 4 }}>
              <span className="svc-cell" style={{ fontSize: 11.5 }}>{bytes(rt.memBytes)}</span>
              {rt.memPercent >= 0
                ? <Meter value={memPct} tone={memTone} display={false} height={5} />
                : <span className="tiny faint">无内存配额</span>}
            </div>

            <div className="row" style={{ justifyContent: 'flex-end', gap: 2 }}>
              <Icon name="chevron" size={14} style={{ color: 'var(--ink-4)' }} />
            </div>
          </div>
        )
      })}
    </div>
  )
}
