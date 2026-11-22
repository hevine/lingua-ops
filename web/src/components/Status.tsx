import { KIND_COLOR, KIND_LABEL, STATUS_LABEL } from '../lib/format'
import type { Mode, Status } from '../api/types'

export function StatusDot({ status, title }: { status: Status | string; title?: string }) {
  return <span className={`dot ${status}`} title={title ?? STATUS_LABEL[status] ?? status} />
}

export function KindChip({ kind }: { kind: string }) {
  return (
    <span className="chip">
      <i className="kdot" style={{ background: KIND_COLOR[kind] ?? 'var(--ink-4)' }} />
      {KIND_LABEL[kind] ?? kind}
    </span>
  )
}

export function StatusText({ status }: { status: Status | string }) {
  const color =
    status === 'running' ? 'var(--ok)'
      : status === 'degraded' ? 'var(--warn)'
        : status === 'crashed' ? 'var(--crit)'
          : status === 'starting' || status === 'stopping' ? 'var(--accent)'
            : 'var(--ink-3)'
  return (
    <span className="row" style={{ gap: 6, fontSize: 12 }}>
      <StatusDot status={status} />
      <span style={{ color }}>{STATUS_LABEL[status] ?? status}</span>
    </span>
  )
}

export function ModeBadge({ mode }: { mode: Mode | string }) {
  if (mode === 'demo') return <span className="badge-demo">演示</span>
  if (mode === 'observed') return <span className="chip outline" style={{ height: 18 }}>仅观测</span>
  return <span className="chip outline" style={{ height: 18 }}>托管</span>
}

export function SeverityBar({ severity }: { severity: string }) {
  return <span className={`sev ${severity}`} style={{ width: 3, alignSelf: 'stretch', borderRadius: 3 }} />
}
