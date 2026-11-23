import { Badge } from '@waiyubaodian/ui-kit'
import { KIND_COLOR, KIND_LABEL, STATUS_LABEL } from '../lib/format'
import type { Mode, Status } from '../api/types'

// 状态点是业务语义（颜色由状态枚举决定），标签则统一交给 UI Kit 的 Badge，
// 这样新增 tone / 尺寸 / 描边变体时不用在宿主再改一遍 CSS。
export function StatusDot({ status, title }: { status: Status | string; title?: string }) {
  return <span className={`dot ${status}`} title={title ?? STATUS_LABEL[status] ?? status} />
}

export function KindChip({ kind }: { kind: string }) {
  return (
    <Badge size="sm" dot={KIND_COLOR[kind] ?? 'var(--ink-4)'}>
      {KIND_LABEL[kind] ?? kind}
    </Badge>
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
  if (mode === 'demo') return <Badge size="sm" tone="info">演示</Badge>
  if (mode === 'observed') return <Badge size="sm" outline>仅观测</Badge>
  return <Badge size="sm" outline>托管</Badge>
}

export function SeverityBar({ severity }: { severity: string }) {
  return <span className={`sev ${severity}`} style={{ width: 3, alignSelf: 'stretch', borderRadius: 3 }} />
}
