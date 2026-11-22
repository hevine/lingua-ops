export const KB = 1024
export const MB = KB * 1024
export const GB = MB * 1024

export function bytes(n: number | undefined, digits = 1): string {
  if (!n || n < 0) return '0 B'
  if (n >= GB) return `${(n / GB).toFixed(digits)} GB`
  if (n >= MB) return `${(n / MB).toFixed(n / MB >= 100 ? 0 : digits)} MB`
  if (n >= KB) return `${(n / KB).toFixed(0)} KB`
  return `${n} B`
}

export function uptime(sec: number | undefined): string {
  if (!sec || sec <= 0) return '—'
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  if (d > 0) return `${d}天 ${h}小时`
  if (h > 0) return `${h}小时 ${m}分`
  return `${m}分 ${Math.floor(sec % 60)}秒`
}

export function shortUptime(sec: number | undefined): string {
  if (!sec || sec <= 0) return '—'
  if (sec >= 86400) return `${Math.floor(sec / 86400)}d${Math.floor((sec % 86400) / 3600)}h`
  if (sec >= 3600) return `${Math.floor(sec / 3600)}h${Math.floor((sec % 3600) / 60)}m`
  return `${Math.floor(sec / 60)}m`
}

export function clock(iso: string | number | Date | undefined): string {
  if (!iso) return '—'
  const d = typeof iso === 'object' ? iso : new Date(iso)
  return d.toLocaleTimeString('zh-CN', { hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

export function hm(iso: string | number | Date | undefined): string {
  if (!iso) return '—'
  const d = typeof iso === 'object' ? iso : new Date(iso)
  return d.toLocaleTimeString('zh-CN', { hour12: false, hour: '2-digit', minute: '2-digit' })
}

export function dateTime(iso: string | number | Date | undefined): string {
  if (!iso) return '—'
  const d = typeof iso === 'object' ? iso : new Date(iso)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${hm(d)}`
}

export function dayKey(d: Date = new Date()): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export function relative(iso: string | number | Date | undefined): string {
  if (!iso) return '—'
  const t = (typeof iso === 'object' ? iso : new Date(iso)).getTime()
  const diff = Date.now() - t
  if (Number.isNaN(t)) return '—'
  if (diff < 12_000) return '刚刚'
  if (diff < 60_000) return `${Math.floor(diff / 1000)} 秒前`
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`
  return `${Math.floor(diff / 86_400_000)} 天前`
}

export function pct(v: number | undefined, digits = 0): string {
  if (v === undefined || Number.isNaN(v)) return '—'
  return `${v.toFixed(digits)}%`
}

function pad(n: number): string {
  return n < 10 ? `0${n}` : String(n)
}

export const KIND_LABEL: Record<string, string> = {
  edge: '接入',
  backend: '业务',
  model: '模型',
  asr: '语音',
  storage: '数据',
  worker: '任务',
}

export const KIND_COLOR: Record<string, string> = {
  edge: 'var(--k-edge)',
  backend: 'var(--k-backend)',
  model: 'var(--k-model)',
  asr: 'var(--k-asr)',
  storage: 'var(--k-storage)',
  worker: 'var(--k-worker)',
}

export const STATUS_LABEL: Record<string, string> = {
  running: '运行中',
  starting: '启动中',
  stopping: '停止中',
  stopped: '已停止',
  degraded: '降级',
  crashed: '已崩溃',
  unknown: '未知',
}

export const MODE_LABEL: Record<string, string> = {
  managed: '平台托管',
  observed: '仅观测',
  demo: '演示实例',
}

export function severityLabel(s: string): string {
  return s === 'critical' ? '严重' : s === 'warning' ? '警告' : '提示'
}

export const SEVERITY_COLOR: Record<string, string> = {
  critical: 'var(--crit)',
  warning: 'var(--warn)',
  info: 'var(--accent)',
}
