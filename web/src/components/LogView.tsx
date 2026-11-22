import type { LogLine } from '../api/types'
import { clock } from '../lib/format'

const SOURCE_LABEL: Record<string, string> = {
  file: '日志文件',
  captured: '平台捕获',
  synthetic: '演示流',
  empty: '无数据',
}

export function SourceBadge({ source }: { source: string }) {
  const label = SOURCE_LABEL[source] ?? source
  return (
    <span className="chip outline" style={{ height: 20 }}>
      {label}
    </span>
  )
}

export function LogView({ lines, height = 340, showDate = false }: { lines: LogLine[]; height?: number; showDate?: boolean }) {
  if (lines.length === 0) {
    return <div className="empty">该时间范围内没有日志</div>
  }
  return (
    <div className="logs" style={{ maxHeight: height, overflow: 'auto' }}>
      {lines.map((l, i) => (
        <div className="log-line" key={`${l.at}-${i}`}>
          <span className="log-time">{formatTime(l.at, showDate)}</span>
          <span className={`log-lvl ${l.level}`}>{l.level}</span>
          <span className="log-msg">{l.message}</span>
        </div>
      ))}
    </div>
  )
}

function formatTime(iso: string, withDate: boolean): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '--:--:--'
  if (withDate) {
    return `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')} ${clock(d)}`
  }
  return clock(d)
}
