import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Button, Field, FilterChips } from '@waiyubaodian/ui-kit'
import { api, ApiError } from '../api/client'
import type { LogLine } from '../api/types'
import { useLive } from '../hooks/useLive'
import { dayKey } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { LogView, SourceBadge } from '../components/LogView'
import { StatusDot } from '../components/Status'
import { Icon } from '../components/Icons'

const LEVELS = ['', 'ERROR', 'WARN', 'INFO', 'DEBUG'] as const

export default function Logs() {
  const { services, pushToast } = useLive()
  const [params, setParams] = useSearchParams()
  const initial = params.get('svc') ?? services[0]?.id ?? ''
  const [svcId, setSvcId] = useState(initial)
  const [date, setDate] = useState(dayKey())
  const [level, setLevel] = useState('')
  const [q, setQ] = useState('')
  const [auto, setAuto] = useState(true)
  const [lines, setLines] = useState<LogLine[]>([])
  const [source, setSource] = useState('synthetic')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!svcId && services.length > 0) setSvcId(services[0].id)
  }, [services, svcId])

  useEffect(() => {
    if (svcId) setParams({ svc: svcId }, { replace: true })
  }, [svcId, setParams])

  const load = useCallback(async () => {
    if (!svcId) return
    setBusy(true)
    try {
      const res = await api.logs(svcId, { date, level: level || undefined, q: q || undefined, limit: 400 })
      setLines(res.lines)
      setSource(res.source)
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    } finally {
      setBusy(false)
    }
  }, [svcId, date, level, q, pushToast])

  useEffect(() => { void load() }, [load])

  useEffect(() => {
    if (!auto) return
    const timer = window.setInterval(() => { void load() }, 6000)
    return () => window.clearInterval(timer)
  }, [auto, load])

  const selected = useMemo(() => services.find((s) => s.id === svcId), [services, svcId])
  const counts = useMemo(() => {
    const acc: Record<string, number> = { ERROR: 0, WARN: 0, INFO: 0, DEBUG: 0 }
    for (const l of lines) acc[l.level] = (acc[l.level] ?? 0) + 1
    return acc
  }, [lines])

  return (
    <div className="grid" style={{ gridTemplateColumns: '244px 1fr', alignItems: 'start', gap: 16 }}>
      <Panel tight style={{ position: 'sticky', top: 16 }}>
        <div className="label" style={{ padding: '2px 6px 8px' }}>选择服务</div>
        <div style={{ maxHeight: 560, overflow: 'auto' }}>
          {services.map((s) => (
            <button
              key={s.id}
              onClick={() => setSvcId(s.id)}
              className="row"
              style={{
                width: '100%', gap: 8, padding: '7px 8px', borderRadius: 10, border: 0, textAlign: 'left',
                background: svcId === s.id ? 'var(--glass-hi)' : 'transparent',
                boxShadow: svcId === s.id ? 'var(--shadow-sm)' : 'none',
              }}
            >
              <StatusDot status={s.runtime.status} />
              <span className="truncate" style={{ fontSize: 12.5, fontWeight: svcId === s.id ? 600 : 450 }}>{s.name}</span>
              <div className="spacer" />
              <span className="mono faint" style={{ fontSize: 9.5 }}>{s.kind}</span>
            </button>
          ))}
        </div>
      </Panel>

      <Panel>
        <SectionHead
          title={selected ? `${selected.name} · 日志` : '日志'}
          sub={selected ? `${selected.id} · ${selected.cwd}` : undefined}
          right={
            <div className="row" style={{ gap: 6 }}>
              <SourceBadge source={source} />
              <FilterChips
                size="sm"
                ariaLabel="刷新方式"
                value={auto ? 'auto' : 'paused'}
                onChange={(v) => setAuto(v === 'auto')}
                options={[
                  { value: 'auto', label: '自动刷新' },
                  { value: 'paused', label: '已暂停' },
                ]}
              />
              <Button size="sm" leading={<Icon name="refresh" size={12} />} onClick={() => { void load() }} disabled={busy} loading={busy}>
                刷新
              </Button>
            </div>
          }
        />

        <div className="row" style={{ gap: 8, marginBottom: 12, flexWrap: 'wrap' }}>
          <div style={{ width: 172 }}>
            <Field type="date" size="sm" leading={<Icon name="clock" size={13} />} value={date} onChange={setDate} />
          </div>
          <FilterChips
            ariaLabel="日志级别"
            value={level}
            onChange={setLevel}
            options={LEVELS.map((l) => ({
              value: l,
              label: l || '全部级别',
              badge: l && counts[l] ? counts[l] : undefined,
            }))}
          />
          <div style={{ flex: 1, minWidth: 180 }}>
            <Field size="sm" leading={<Icon name="search" size={13} />} placeholder="关键字过滤，如 timeout / 500 / asr" value={q} onChange={setQ} />
          </div>
        </div>

        <div className="glass" style={{ padding: 10, borderRadius: 16, background: 'var(--glass-lo)' }}>
          <LogView lines={lines} height={520} />
        </div>

        <div className="row" style={{ marginTop: 10, fontSize: 11 }} >
          <span className="faint">
            {lines.length} 行 · {date} · {source === 'synthetic' ? '演示日志流（按服务与日期确定性生成）' : source === 'captured' ? '平台捕获的进程输出' : '服务日志文件'}
          </span>
          <div className="spacer" />
          <span className="faint">
            ERROR {counts.ERROR ?? 0} · WARN {counts.WARN ?? 0}
          </span>
        </div>
      </Panel>
    </div>
  )
}
