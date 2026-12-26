import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button, EmptyState, Field, Select } from '@waiyubaodian/ui-kit'
import { api, ApiError } from '../api/client'
import type { PoolGates, PoolKeySlot, PoolLine, PoolPack, PoolProject, PoolProvider, PoolTrashEntry } from '../api/types'
import { useLive } from '../hooks/useLive'
import { relative } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { Modal } from '../components/Overlay'
import { Icon } from '../components/Icons'

/**
 * 模型池管理页 —— 平台 / 线路 / 资源包的唯一维护入口（P4 多平台）。
 *
 * 顶部按服务提供商分 tab（智谱｜火山方舟｜阿里云百炼｜腾讯 tokenHub + 其他）；
 * 每个平台有「统一 Key」入口（AES-256-GCM 加密落盘，线路可自带 Key 覆盖）
 * 与全模态「测通」。非 token 单位的资源包只登记观测，不参与自动扣减与停线。
 */

const STATUS_STYLE: Record<string, { label: string; color: string }> = {
  ready: { label: '可用', color: 'var(--ok)' },
  cooling: { label: '冷却中', color: 'var(--warn)' },
  exhausted: { label: '额度用尽', color: 'var(--crit)' },
  invalid: { label: 'Key 无效', color: 'var(--crit)' },
}

const MODALITY_STYLE: Record<string, { label: string; color: string }> = {
  llm: { label: '对话', color: 'var(--accent)' },
  embedding: { label: '向量', color: 'var(--ok)' },
  tts: { label: '语音合成', color: '#c084fc' },
  asr: { label: '语音识别', color: '#818cf8' },
  image: { label: '图像', color: '#f59e0b' },
  video: { label: '视频', color: '#ec4899' },
  '3d': { label: '3D', color: '#f97316' },
  omni: { label: '全模态', color: '#22d3ee' },
  reranker: { label: '重排序', color: '#a3e635' },
}

const MODALITY_OPTIONS = [
  { value: 'llm', label: '对话 LLM（参与聊天调度）' },
  { value: 'embedding', label: '向量（检索/记忆）' },
  { value: 'reranker', label: '重排序 Reranker' },
  { value: 'tts', label: '语音合成 TTS' },
  { value: 'asr', label: '语音识别 ASR' },
  { value: 'image', label: '图像生成' },
  { value: 'video', label: '视频生成' },
  { value: '3d', label: '3D 生成' },
  { value: 'omni', label: '全模态' },
]

const UNIT_OPTIONS = [
  { value: 'token', label: 'token（自动扣减）' },
  { value: 'char', label: '字符（观测）' },
  { value: 'second', label: '秒（观测）' },
  { value: 'minute', label: '分钟（观测）' },
  { value: 'image', label: '张·图像（观测）' },
  { value: 'request', label: '次（观测）' },
  { value: 'credit', label: '积分（观测）' },
]

const UNIT_LABEL: Record<string, string> = {
  token: 'token', char: '字符', second: '秒', minute: '分钟', image: '张', request: '次', credit: '积分',
}

const fmtTokens = (n: number) => n.toLocaleString('en-US')
const isTokenUnit = (unit: string) => unit === 'token' || unit === ''

export default function Pool() {
  const { pushToast } = useLive()
  const [providers, setProviders] = useState<PoolProvider[]>([])
  const [lines, setLines] = useState<PoolLine[]>([])
  const [packs, setPacks] = useState<PoolPack[]>([])
  const [activeTab, setActiveTab] = useState('all')
  const [activeModality, setActiveModality] = useState('all')
  const [editingLine, setEditingLine] = useState<PoolLine | 'new' | null>(null)
  const [editingPack, setEditingPack] = useState<PoolPack | 'new' | null>(null)
  const [readOnly, setReadOnly] = useState(false)
  const [trash, setTrash] = useState<PoolTrashEntry[]>([])
  const [gates, setGates] = useState<PoolGates | null>(null)
  const [pendingDelete, setPendingDelete] = useState<{ label: string; detail: string; run: () => Promise<void> } | null>(null)

  const load = useCallback(async () => {
    try {
      const [providerRes, lineRes, packRes, trashRes, gatesRes] = await Promise.all([
        api.poolProviders(), api.poolLines(), api.poolPacks(), api.poolTrash(), api.poolGates().catch(() => null),
      ])
      setProviders(providerRes.providers)
      setLines(lineRes.lines)
      setPacks(packRes.packs)
      // 后端旧版本对空回收站会返回 null（nil slice），这里兜一层，避免整页被 ErrorBoundary 接住
      setTrash(trashRes.entries ?? [])
      setReadOnly(trashRes.readOnly)
      setGates(gatesRes)
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }, [pushToast])

  useEffect(() => { void load() }, [load])

  // 资源域水位是运行期快照：每 5 秒静默刷新一次，不打断页面其它操作。
  useEffect(() => {
    let alive = true
    const timer = window.setInterval(() => {
      api.poolGates().then((res) => { if (alive) setGates(res) }).catch(() => {})
    }, 5000)
    return () => { alive = false; window.clearInterval(timer) }
  }, [])

  const registeredIds = useMemo(() => new Set(providers.map((p) => p.id)), [providers])
  const orphanLines = lines.filter((l) => !registeredIds.has(l.providerId))
  const orphanPacks = packs.filter((p) => !registeredIds.has(p.providerId))

  const tabs = useMemo(() => {
    const list: { id: string; label: string; count: number }[] = [
      { id: 'all', label: '全部', count: lines.length },
    ]
    for (const provider of providers) {
      list.push({
        id: provider.id, label: provider.name,
        count: lines.filter((l) => l.providerId === provider.id).length
          + packs.filter((p) => p.providerId === provider.id).length,
      })
    }
    if (orphanLines.length > 0 || orphanPacks.length > 0) {
      list.push({ id: 'other', label: '其他平台', count: orphanLines.length + orphanPacks.length })
    }
    return list
  }, [providers, lines, packs, orphanLines, orphanPacks])

  const readyCount = lines.filter((l) => l.enabled && l.status === 'ready' && !l.packStopped && l.fundingMode !== 'payg-or-unknown' && l.modality === 'llm').length
  const coolingCount = lines.filter((l) => l.status === 'cooling' || l.status === 'exhausted').length
  const remaining = packs.reduce((sum, p) => sum + p.remainingTokens, 0)
  const urgentPacks = packs.filter((p) => p.urgent)

  // 第二行：模型分类筛选（按模态）。厂商 tab 决定「谁家的」，分类决定「哪类模型」。
  const modalityFilters = useMemo(() => {
    const countOf = (id: string) => lines.filter((l) => (l.modality || 'llm') === id).length
    const present = new Set<string>([
      ...lines.map((l) => l.modality || 'llm'),
      ...packs.map((p) => p.modality || 'llm'),
    ])
    const known = Object.keys(MODALITY_STYLE)
    const ids = [
      ...known.filter((id) => present.has(id)),
      ...[...present].filter((id) => !known.includes(id)),
    ]
    return [
      { id: 'all', label: '全部', count: lines.length },
      ...ids.map((id) => ({ id, label: MODALITY_STYLE[id]?.label ?? id, count: countOf(id) })),
    ]
  }, [lines, packs])

  const matchModality = (modality?: string) => activeModality === 'all' || (modality || 'llm') === activeModality
  const tabLines = activeTab === 'all'
    ? lines
    : activeTab === 'other'
      ? orphanLines
      : lines.filter((l) => l.providerId === activeTab)
  const tabPacks = activeTab === 'all'
    ? packs
    : activeTab === 'other'
      ? orphanPacks
      : packs.filter((p) => p.providerId === activeTab)
  const visibleLines = tabLines.filter((l) => matchModality(l.modality))
  const visiblePacks = tabPacks.filter((p) => matchModality(p.modality))
  const activeProvider = providers.find((p) => p.id === activeTab) ?? null

  const move = async (line: PoolLine, dir: -1 | 1) => {
    const ids = visibleLines.map((l) => l.id)
    const at = ids.indexOf(line.id)
    const to = at + dir
    if (to < 0 || to >= ids.length) return
    ;[ids[at], ids[to]] = [ids[to], ids[at]]
    try {
      const res = await api.poolReorderLines(ids)
      setLines(res.lines)
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  const removeLine = async (line: PoolLine) => {
    try {
      await api.poolDeleteLine(line.id)
      pushToast(`线路已删除：${line.label}`, 'success')
      void load()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  const resetLine = async (line: PoolLine) => {
    try {
      await api.poolResetLine(line.id)
      pushToast(`已恢复：${line.label}`, 'success')
      void load()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  const testLine = async (line: PoolLine, generate = false) => {
    pushToast(`测通中：${line.label}…`, 'info')
    try {
      const result = await api.poolTestLine(line.id, generate)
      if (result.ok) {
        pushToast(`测通通过（${result.latencyMs}ms）：${result.summary}`, 'success')
      } else {
        pushToast(`测通失败：${result.summary}`, 'error')
      }
      void load()
    } catch (err) {
      pushToast(`测通失败：${(err as ApiError).message}`, 'error')
    }
  }

  const removePack = async (pack: PoolPack) => {
    try {
      await api.poolDeletePack(pack.id)
      pushToast(`资源包已删除：${pack.label}`, 'success')
      void load()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  return (
    <div className="col" style={{ gap: 16 }}>
      {readOnly && (
        <div className="alert-item warning">
          <span className="sev" />
          只读沙箱模式已开启（POOL_READ_ONLY / APP_READ_ONLY）：线路、资源包、项目与回收站的写操作已冻结，调度与上报不受影响。
        </div>
      )}
      <Panel tight>
        <div className="row" style={{ gap: 18 }}>
          <Stat label="对话线路可用" value={`${readyCount}/${lines.filter((l) => l.modality === 'llm').length}`} color="var(--ok)" />
          <Stat label="冷却/用尽" value={coolingCount} color={coolingCount > 0 ? 'var(--warn)' : undefined} />
          <Stat label="token 包预计余量" value={fmtTokens(remaining)} />
          <Stat label="紧迫包（14 天内到期）" value={urgentPacks.length} color={urgentPacks.length > 0 ? 'var(--accent)' : undefined} />
          <div className="spacer" />
          <Button size="sm" leading={<Icon name="refresh" size={13} />} onClick={() => { void load() }}>刷新</Button>
        </div>
      </Panel>

      <Panel tight>
        <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
          {tabs.map((tab) => (
            <button
              key={tab.id}
              className={`btn sm ${activeTab === tab.id ? '' : 'ghost'}`}
              onClick={() => setActiveTab(tab.id)}
              style={activeTab === tab.id ? { background: 'var(--accent)', color: '#fff', borderColor: 'transparent' } : undefined}
            >
              {tab.label}
              <span className="tiny" style={{ opacity: 0.75, marginLeft: 5 }}>{tab.count}</span>
            </button>
          ))}
        </div>
        <div
          className="row"
          style={{ gap: 6, flexWrap: 'wrap', marginTop: 10, paddingTop: 10, borderTop: '1px solid var(--glass-hi)' }}
        >
          <span className="tiny muted" style={{ alignSelf: 'center', marginRight: 2 }}>模型分类</span>
          {modalityFilters.map((item) => (
            <button
              key={item.id}
              className={`btn sm ${activeModality === item.id ? '' : 'ghost'}`}
              onClick={() => setActiveModality(item.id)}
              style={activeModality === item.id ? { background: 'var(--accent)', color: '#fff', borderColor: 'transparent' } : undefined}
            >
              {item.label}
              <span className="tiny" style={{ opacity: 0.75, marginLeft: 5 }}>{item.count}</span>
            </button>
          ))}
        </div>
      </Panel>

      <Panel>
        <SectionHead
          title="资源域水位（厂商 × 模型类型）"
          sub="并发许可按「厂商:类型:快慢档」二维隔离（llm 4/1、tts·asr 8/1、image 2/2、video 1/1）；测通再按「厂商:类型:模型」隔离，慢模型只占慢桶，异步任务提交即释放"
          right={<span className="chip outline tiny mono">每 5s 刷新</span>}
        />
        {!gates || (gates.resources.length === 0 && gates.probes.length === 0) ? (
          <EmptyState title="还没有资源域占用记录" hint="发起一次测通或调度调用后，这里会显示各资源域的并发水位" compact />
        ) : (
          <div className="col" style={{ gap: 8 }}>
            {gates.resources.map((g) => {
              const pct = g.capacity > 0 ? Math.min(100, Math.round((g.inUse / g.capacity) * 100)) : 0
              const barCls = pct >= 100 ? 'bar crit' : pct >= 60 ? 'bar warn' : 'bar'
              return (
                <div key={g.key} className="row" style={{ gap: 10 }}>
                  <span className="tiny mono" style={{ width: 230, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                    {g.key}
                  </span>
                  <span className={barCls} style={{ flex: 1 }}>
                    <i style={{ width: `${pct}%` }} />
                  </span>
                  <span className="tiny muted mono" style={{ width: 56, textAlign: 'right' }}>{g.inUse}/{g.capacity}</span>
                </div>
              )
            })}
            {gates.probes.length > 0 && (
              <div
                className="row"
                style={{ gap: 6, flexWrap: 'wrap', marginTop: 4, paddingTop: 8, borderTop: '1px solid var(--glass-hi)' }}
              >
                <span className="tiny muted" style={{ alignSelf: 'center', marginRight: 2 }}>测通故障域</span>
                {gates.probes.map((p) => (
                  <span
                    key={p.key}
                    className={`chip tiny ${p.inflight.length > 0 ? 'orange' : 'outline'} mono`}
                    title={p.inflight.length > 0 ? `探测中线路：${p.inflight.join('、')}` : '当前无测通在进行'}
                  >
                    {p.key} · {p.inUse}/{p.capacity}{p.inflight.length > 0 ? ` · 探测中 ${p.inflight.length}` : ''}
                  </span>
                ))}
              </div>
            )}
          </div>
        )}
      </Panel>

      {activeProvider && (
        <ProviderCard
          provider={activeProvider}
          lines={lines.filter((l) => l.providerId === activeProvider.id)}
          onChanged={load}
          onTestLine={testLine}
        />
      )}

      <Panel lift>
        <SectionHead
          title={activeTab === 'other' ? '线路（未登记平台的存量线路）' : '线路（Key 池）'}
          sub="一条线路 = 平台 + Key + 模型；按优先级排队，快到期的资源包覆盖的线路自动优先。非对话线路不参与聊天调度"
          right={<Button size="sm" variant="primary" leading={<Icon name="plus" size={13} />} onClick={() => setEditingLine('new')} disabled={readOnly}>新增线路</Button>}
        />
        {visibleLines.length === 0 && (
          <EmptyState
            title={activeTab === 'tencent-tokenhub' ? '已预留，待录入 Key 与模型清单' : '这个平台还没有线路'}
            hint="先在上方配置平台统一 Key，再新增线路（Key 可留空继承平台）" compact
          />
        )}
        <div className="col" style={{ gap: 8 }}>
          {visibleLines.map((line, index) => (
            <LineRow
              key={line.id}
              line={line}
              onMove={(dir) => { void move(line, dir) }}
              onEdit={() => setEditingLine(line)}
              onReset={() => { void resetLine(line) }}
              onDelete={() => setPendingDelete({
                label: line.label,
                detail: `线路 ${line.model}（${line.id}）将移入回收站，可随时恢复；审计会保留删除前快照。`,
                run: () => removeLine(line),
              })}
              onTest={() => { void testLine(line) }}
              first={index === 0}
              last={index === visibleLines.length - 1}
            />
          ))}
        </div>
      </Panel>

      <Panel lift>
        <SectionHead
          title="资源包（额度）"
          sub="token 包按快照后的真实消耗估算（先到期先扣）；字符/分钟/小时/张数包先登记观测，不自动扣减、不参与停线"
          right={<Button size="sm" variant="primary" leading={<Icon name="plus" size={13} />} onClick={() => setEditingPack('new')} disabled={readOnly}>新增资源包</Button>}
        />
        {visiblePacks.length === 0 && (
          <EmptyState title="还没有资源包" hint="把平台赠送的额度包录入这里，调度会优先烧快到期的 token 包" compact />
        )}
        <div className="col" style={{ gap: 8 }}>
          {visiblePacks.map((pack) => (
            <PackRow
              key={pack.id} pack={pack} onEdit={() => setEditingPack(pack)}
              onDelete={() => setPendingDelete({
                label: pack.label,
                detail: `资源包 ${pack.id} 将移入回收站，可随时恢复；审计会保留删除前快照。`,
                run: () => removePack(pack),
              })}
            />
          ))}
        </div>
      </Panel>

      <ProjectsPanel onChanged={load} readOnly={readOnly} lines={lines} />

      <Panel>
        <SectionHead title="回收站与审计" sub="删除并非不可逆：快照留档，恢复保留原 ID 与封存令牌" />
        <TrashPanel entries={trash} readOnly={readOnly} onChanged={load} />
      </Panel>

      <Modal
        open={pendingDelete !== null}
        onClose={() => setPendingDelete(null)}
        title={`确认删除：${pendingDelete?.label ?? ''}`}
        footer={
          <>
            <Button onClick={() => setPendingDelete(null)}>取消</Button>
            <Button
              variant="danger"
              onClick={() => {
                const target = pendingDelete
                setPendingDelete(null)
                if (target) void target.run()
              }}
            >
              移入回收站
            </Button>
          </>
        }
      >
        <div className="col" style={{ gap: 10 }}>
          <div>{pendingDelete?.detail}</div>
          <div className="tiny muted">此操作会写入审计日志；如需彻底清除，请在回收站中再次确认。</div>
        </div>
      </Modal>

      <LineModal
        key={String(editingLine === 'new' ? 'new' : editingLine?.id ?? 'closed')}
        target={editingLine}
        providers={providers}
        defaultProviderId={activeTab !== 'all' && activeTab !== 'other' ? activeTab : undefined}
        onClose={() => setEditingLine(null)}
        onSaved={() => { setEditingLine(null); void load() }}
      />
      <PackModal
        key={String(editingPack === 'new' ? 'new' : editingPack?.id ?? 'closed')}
        target={editingPack}
        providers={providers}
        defaultProviderId={activeTab !== 'all' && activeTab !== 'other' ? activeTab : undefined}
        onClose={() => setEditingPack(null)}
        onSaved={() => { setEditingPack(null); void load() }}
      />
    </div>
  )
}

function Stat({ label, value, color }: { label: string; value: string | number; color?: string }) {
  return (
    <div className="col" style={{ gap: 1 }}>
      <span className="tiny muted">{label}</span>
      <span className="num" style={{ fontSize: 19, fontWeight: 650, color }}>{value}</span>
    </div>
  )
}

function ProviderCard({
  provider, lines, onChanged, onTestLine,
}: {
  provider: PoolProvider
  lines: PoolLine[]
  onChanged: () => void
  onTestLine: (line: PoolLine) => void
}) {
  const { pushToast } = useLive()
  const [keyModal, setKeyModal] = useState(false)
  const [slotModal, setSlotModal] = useState(false)
  // 百炼专用：5 个用途 Key 的故障域隔离（多 Key 不提额，只隔离冷却）
  const isBailian = provider.id === 'aliyun-bailian'

  const clearKey = async () => {
    if (!window.confirm(`确认清除 ${provider.name} 的统一 Key？依赖它的线路将标为「缺 Key」并退出调度。`)) return
    try {
      await api.poolSetProviderKey(provider.id, '')
      pushToast(`已清除 ${provider.name} 的统一 Key`, 'success')
      onChanged()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  // 「测通平台 Key」= 对该平台任一对话线路跑一次最廉价探针
  const probeLine = lines.find((l) => l.modality === 'llm' || l.modality === 'omni' || l.modality === '')
  const reservedEmpty = lines.length === 0

  return (
    <Panel tight>
      <div className="row" style={{ gap: 10, flexWrap: 'wrap', alignItems: 'center' }}>
        <strong style={{ fontSize: 13.5 }}>{provider.name}</strong>
        <span className="chip outline" style={{ height: 18 }}>{provider.id}</span>
        <span className="chip outline" style={{ height: 18 }}>{provider.protocol}</span>
        <span className="mono tiny muted">{provider.baseUrl || '（未配置 Base URL）'}</span>
        <span
          className="chip outline"
          style={{ height: 18, color: provider.hasKey ? 'var(--ok)' : 'var(--warn)' }}
          title={provider.hasKey ? '已配置平台统一 Key（AES-256-GCM 密文落盘）' : '未配置平台统一 Key；线路需自带 Key'}
        >
          {provider.hasKey ? `统一 Key ${provider.keyMasked}` : '未配置统一 Key'}
        </span>
        <div className="spacer" />
        {isBailian && (
          <Button size="sm" variant="primary" onClick={() => setSlotModal(true)}
            title="按用途输入 5 个 Key，自动匹配到 llm/omni/image+video/tts+asr/embedding+reranker 线路并建热备">
            配置 5 个用途 Key
          </Button>
        )}
        <Button size="sm" onClick={() => setKeyModal(true)}>{provider.hasKey ? '更换统一 Key' : '设置统一 Key'}</Button>
        {provider.hasKey && <Button size="sm" onClick={() => { void clearKey() }}>清除</Button>}
        <Button
          size="sm" variant="primary"
          disabled={!provider.hasKey || !probeLine}
          title={!provider.hasKey ? '先设置统一 Key' : probeLine ? `对 ${probeLine.label} 跑一次 chat 探针（≈1 token）` : '该平台还没有对话线路，先新增一条'}
          onClick={() => { if (probeLine) onTestLine(probeLine) }}
        >
          测通平台 Key
        </Button>
      </div>
      {reservedEmpty && (
        <div className="tiny muted" style={{ marginTop: 8 }}>
          此平台为预留位：先在右侧「设置统一 Key」粘贴平台 API Key（加密落盘），再新增线路与资源包即可接入。
        </div>
      )}

      <KeyModal
        key={keyModal ? 'key-modal-open' : 'key-modal-closed'}
        open={keyModal}
        provider={provider}
        onClose={() => setKeyModal(false)}
        onSaved={() => { setKeyModal(false); onChanged() }}
      />
      {isBailian && (
        <KeySlotsModal
          key={slotModal ? 'slots-modal-open' : 'slots-modal-closed'}
          open={slotModal}
          provider={provider}
          onClose={() => setSlotModal(false)}
          onSaved={() => { setSlotModal(false); onChanged() }}
        />
      )}
    </Panel>
  )
}

function KeyModal({
  open, provider, onClose, onSaved,
}: {
  open: boolean
  provider: PoolProvider
  onClose: () => void
  onSaved: () => void
}) {
  const { pushToast } = useLive()
  const [apiKey, setApiKey] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      await api.poolSetProviderKey(provider.id, apiKey.trim())
      pushToast(apiKey.trim() ? `${provider.name} 统一 Key 已加密落盘` : `${provider.name} 统一 Key 已清除`, 'success')
      onSaved()
    } catch (err) {
      setError((err as ApiError).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={`${provider.name} · 平台统一 Key`}
      footer={
        <>
          <Button onClick={onClose}>取消</Button>
          <Button variant="primary" onClick={submit} disabled={!apiKey.trim()} loading={busy}>
            {busy ? '保存中…' : '保存（加密落盘）'}
          </Button>
        </>
      }
    >
      <div className="col" style={{ gap: 12 }}>
        <Field
          label="API Key" size="sm" value={apiKey} onChange={setApiKey}
          placeholder={provider.hasKey ? `当前 ${provider.keyMasked}，粘贴新 Key 即轮换` : '粘贴平台 API Key'}
        />
        <div className="tiny muted">
          明文只经过本机回环请求，落盘即为 AES-256-GCM 密文（v1: 前缀）；面板回显只给掩码。
          该平台下未自带 Key 的线路会自动继承这里统一 Key；线路自带 Key 优先。
          留空提交 = 清除统一 Key。
        </div>
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
      </div>
    </Modal>
  )
}

/**
 * 百炼 5-Key 引导：按用途把 Key 写到线路级，自动分桶隔离冷却。
 * 留空 = 保持该槽位当前 Key 不变；提交后新线路自动继承平台统一 Key。
 */
function KeySlotsModal({
  open, provider, onClose, onSaved,
}: {
  open: boolean
  provider: PoolProvider
  onClose: () => void
  onSaved: () => void
}) {
  const { pushToast } = useLive()
  const [slots, setSlots] = useState<PoolKeySlot[]>([])
  const [values, setValues] = useState<Record<string, string>>({})
  const [withStandby, setWithStandby] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    setValues({})
    setError(null)
    void api.poolKeySlots(provider.id)
      .then((res) => setSlots(res.slots ?? []))
      .catch((err: ApiError) => setError(err.message))
  }, [open, provider.id])

  const submit = async () => {
    const payload: Record<string, string> = {}
    for (const [slot, raw] of Object.entries(values)) {
      const key = (raw ?? '').trim()
      if (key) payload[slot] = key
    }
    if (Object.keys(payload).length === 0) {
      setError('至少填写一个 Key；留空的用途会保持现状。')
      return
    }
    setBusy(true)
    setError(null)
    try {
      const res = await api.poolApplyKeySlots(provider.id, payload, withStandby)
      const report = (res.slots ?? []).filter((s) => payload[s.slot] !== undefined)
      pushToast(`已按用途落位 ${report.length} 个 Key，覆盖 ${report.reduce((n, s) => n + s.lines, 0)} 条线路`, 'success')
      onSaved()
    } catch (err) {
      setError((err as ApiError).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={`${provider.name} · 5 个用途 Key（自动隔离）`}
      footer={
        <>
          <Button onClick={onClose}>取消</Button>
          <Button variant="primary" onClick={() => { void submit() }} disabled={busy} loading={busy}>
            {busy ? '匹配中…' : '保存并自动匹配'}
          </Button>
        </>
      }
    >
      <div className="col" style={{ gap: 12 }}>
        <div className="tiny muted">
          百炼限流按「主账号 + 模型」合并计算，多个 Key <strong>不增加额度</strong>；
          这里做的是故障域隔离——某个用途 429/Key 失效只冷却该用途线路，其他用途继续可用。
          留空 = 保持该用途当前 Key；明文只走本机回环，落盘即 AES-256-GCM 密文。
        </div>
        {slots.map((slot) => (
          <div className="col" style={{ gap: 4 }} key={slot.slot}>
            <div className="row tiny" style={{ gap: 8 }}>
              <strong style={{ fontSize: 12 }}>{slot.name}</strong>
              <span className="muted">{slot.purpose}</span>
            </div>
            <Field
              type="password"
              size="sm"
              value={values[slot.slot] ?? ''}
              onChange={(v) => setValues((prev) => ({ ...prev, [slot.slot]: v }))}
              placeholder={slot.configured
                ? `当前 ${slot.masked || slot.fingerprint}${slot.source === 'provider' ? '（继承统一 Key）' : ''} · ${slot.lines} 条线路，粘贴新 Key 即替换`
                : `未配置（${slot.lines} 条线路），粘贴 API Key`}
            />
          </div>
        ))}
        <label className="row tiny" style={{ gap: 8, cursor: 'pointer' }}>
          <input type="checkbox" checked={withStandby} onChange={(e) => setWithStandby(e.target.checked)} />
          <span>用 Key-5 为其他用途派生热备线路（优先级靠后，主力冷却时自动接管；重复提交不会重复创建）</span>
        </label>
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
      </div>
    </Modal>
  )
}

function LineRow({
  line, onMove, onEdit, onReset, onDelete, onTest, first, last,
}: {
  line: PoolLine
  onMove: (dir: -1 | 1) => void
  onEdit: () => void
  onReset: () => void
  onDelete: () => void
  onTest: () => void
  first: boolean
  last: boolean
}) {
  const st = STATUS_STYLE[line.status] ?? { label: line.status, color: 'var(--ink-3)' }
  const mod = MODALITY_STYLE[line.modality] ?? { label: line.modality || 'llm', color: 'var(--ink-3)' }
  const cooling = line.cooldownUntil && new Date(line.cooldownUntil) > new Date()
  const urgent = line.urgentExpiryMs > 0
  const chatLine = line.modality === 'llm' || line.modality === 'omni' || line.modality === ''
  return (
    <div className="row" style={{ gap: 10, padding: '9px 12px', borderRadius: 12, background: 'var(--glass-lo)' }}>
      <div className="col" style={{ gap: 2, width: 46 }}>
        <button className="btn sm ghost" disabled={first} onClick={() => onMove(-1)} style={{ padding: '0 6px', height: 20 }}>↑</button>
        <button className="btn sm ghost" disabled={last} onClick={() => onMove(1)} style={{ padding: '0 6px', height: 20 }}>↓</button>
      </div>
      <div className="col" style={{ gap: 2, minWidth: 0, flex: 1 }}>
        <div className="row" style={{ gap: 8 }}>
          <strong style={{ fontSize: 13 }}>{line.label || '(未命名)'}</strong>
          <span className="chip outline" style={{ height: 18, color: mod.color }}>{mod.label}</span>
          <span className="chip outline" style={{ height: 18 }}>{line.providerId}</span>
          <span className="mono tiny muted">{line.model}</span>
          {line.sandbox && <span className="chip outline" style={{ height: 18, color: '#c084fc' }}>沙箱</span>}
          {line.standby && (
            <span className="chip outline" style={{ height: 18, color: 'var(--ok)' }}
              title={`Key-5 热备线路（主力 ${line.standbyFor} 冷却时接管）`}>热备</span>
          )}
          {String(line.params?.protocol ?? '').toLowerCase() === 'dashscope' && (
            <span className="chip outline" style={{ height: 18, color: '#38bdf8' }}
              title={`DashScope 原生端点（/api/v1/services/*）· 方言 ${line.params?.dialect ?? '自动识别'}`}>原生端点</span>
          )}
          {!line.enabled && <span className="chip outline" style={{ height: 18, color: 'var(--ink-3)' }}>已停用</span>}
          {line.keySource === 'none' && (
            <span className="chip outline" style={{ height: 18, color: 'var(--crit)' }} title="线路与平台统一 Key 均为空，不参与调度">缺 Key</span>
          )}
          {line.keySource === 'provider' && (
            <span className="chip outline" style={{ height: 18, color: 'var(--ok)' }} title="继承平台统一 Key">统一 Key</span>
          )}
          {line.fundingMode && <span className="chip outline" style={{height:18,color:line.fundingMode==='payg-or-unknown'?'var(--crit)':'var(--ok)'}}>
            {({'free-model':'官方免费','free-tier-only':'免费用尽即停','trial-pack':'试用包','free-credit':'赠送积分',subscription:'订阅套餐'} as Record<string,string>)[line.fundingMode] ?? '资金未核验 · 禁调'}
          </span>}
          {line.packStopped && chatLine && (
            <span className="chip outline" style={{ height: 18, color: 'var(--crit)' }} title="该模型的显式资源包已全部过期/耗尽，线路停用以免掉进按量计费">
              包尽停线
            </span>
          )}
          {urgent && chatLine && (
            <span className="chip outline" style={{ height: 18, color: 'var(--accent)' }} title="有 14 天内到期且有余量的资源包，调度优先">
              紧迫优先
            </span>
          )}
        </div>
        <div className="tiny muted row" style={{ gap: 8, flexWrap: 'wrap' }}>
          <span>{line.keySource === 'none' ? '未配 Key' : (line.keyMasked || '平台统一 Key')}</span>
          <span>优先级 {line.priority}</span>
          <span>成功 {line.successCount} / 失败 {line.failCount}</span>
          {cooling && <span style={{ color: 'var(--warn)' }}>冷却至 {relative(line.cooldownUntil!)}</span>}
          {line.lastError && <span style={{ color: 'var(--crit)' }}>{line.lastError}</span>}
          {!line.lastError && line.lastUsedAt && <span>上次使用 {relative(line.lastUsedAt)}</span>}
          {line.lastTest && (
            <span style={{ color: line.lastTest.ok ? 'var(--ok)' : 'var(--crit)' }} title={line.lastTest.summary}>
              测通{line.lastTest.ok ? '通过' : '失败'} {line.lastTest.latencyMs}ms · {relative(line.lastTest.at)}
            </span>
          )}
        </div>
      </div>
      <span style={{ fontSize: 12, fontWeight: 600, color: st.color }}>{st.label}</span>
      <button className="btn sm" onClick={onTest} title="跑一次该模态最廉价探针（image/3d 默认只验 Key）">测通</button>
      <button className="btn sm ghost" onClick={onEdit}>编辑</button>
      {(line.status !== 'ready' || line.failCount > 0) && <button className="btn sm" onClick={onReset}>恢复</button>}
      <button className="btn sm ghost" onClick={onDelete}>删除</button>
    </div>
  )
}

function PackRow({ pack, onEdit, onDelete }: { pack: PoolPack; onEdit: () => void; onDelete: () => void }) {
  const pct = pack.initialTokens > 0 ? Math.min(100, (pack.remainingTokens / pack.initialTokens) * 100) : 0
  const observation = !isTokenUnit(pack.unit)
  const unit = UNIT_LABEL[pack.unit] ?? pack.unit
  const barColor = pack.expired ? 'var(--ink-3)' : pack.remainingTokens === 0 ? 'var(--crit)' : pack.urgent ? 'var(--accent)' : 'var(--ok)'
  return (
    <div className="row" style={{ gap: 12, padding: '10px 12px', borderRadius: 12, background: 'var(--glass-lo)' }}>
      <div className="col" style={{ gap: 3, flex: 1, minWidth: 0 }}>
        <div className="row" style={{ gap: 8 }}>
          <strong style={{ fontSize: 13 }}>{pack.label}</strong>
          <span className="chip outline" style={{ height: 18 }}>{pack.providerId}</span>
          <span className="chip outline" style={{ height: 18, color: observation ? '#f59e0b' : 'var(--accent)' }}>
            {observation ? `按${unit} · 观测中` : '按 token'}
          </span>
          <span className="mono tiny muted">{pack.model === '*' ? '所有基础模型' : pack.model}</span>
          {pack.expired && <span className="chip outline" style={{ height: 18, color: 'var(--ink-3)' }}>已过期</span>}
          {pack.urgent && <span className="chip outline" style={{ height: 18, color: 'var(--accent)' }}>紧迫（先烧）</span>}
          {!pack.enabled && <span className="chip outline" style={{ height: 18, color: 'var(--ink-3)' }}>已停用</span>}
        </div>
        <div className="row" style={{ gap: 10, alignItems: 'center' }}>
          <div style={{ flex: 1, height: 5, borderRadius: 3, background: 'var(--glass-hi)', overflow: 'hidden' }}>
            <div style={{ width: `${pct}%`, height: '100%', borderRadius: 3, background: barColor, transition: 'width .4s ease' }} />
          </div>
          <span className="tiny mono muted" style={{ whiteSpace: 'nowrap' }}>
            余 {fmtTokens(pack.remainingTokens)} / {fmtTokens(pack.initialTokens)} {unit}
          </span>
        </div>
        <div className="tiny muted">
          {pack.expired
            ? '已于 ' + relative(pack.expiresAt) + ' 过期'
            : `${pack.daysLeft} 天后到期（${relative(pack.expiresAt)}）`}
          {observation
            ? ' · 观测中：不自动扣减、不参与停线（P5 语音接入后转自动扣）'
            : ` · 已用 ${fmtTokens(pack.usedTokens)}（估算）`}
          {pack.note ? ` · ${pack.note}` : ''}
        </div>
      </div>
      <button className="btn sm ghost" onClick={onEdit}>编辑</button>
      <button className="btn sm ghost" onClick={onDelete}>删除</button>
    </div>
  )
}

function providerOptions(providers: PoolProvider[]) {
  return providers.map((p) => ({ value: p.id, label: p.name, sublabel: p.protocol }))
}

const JSON_MODE_PROVIDERS = ['zhipu', 'aliyun-bailian', 'dashscope', 'deepseek']

function LineModal({
  target, providers, defaultProviderId, onClose, onSaved,
}: {
  target: PoolLine | 'new' | null
  providers: PoolProvider[]
  defaultProviderId?: string
  onClose: () => void
  onSaved: () => void
}) {
  const isNew = target === 'new'
  const line = isNew ? null : (target as PoolLine | null)
  const [label, setLabel] = useState('')
  const [providerId, setProviderId] = useState('zhipu')
  const [baseUrl, setBaseUrl] = useState('https://open.bigmodel.cn/api/paas/v4')
  const [model, setModel] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [modality, setModality] = useState('llm')
  const [priority, setPriority] = useState('')
  const [enabled, setEnabled] = useState(true)
  const [sandbox, setSandbox] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const options = providerOptions(providers)
  const [fundingAction,setFundingAction] = useState('')

  useEffect(() => {
    setFundingAction('')
    if (!target) return
    const initialProvider = defaultProviderId ?? 'zhipu'
    const initialBase = providers.find((p) => p.id === initialProvider)?.baseUrl ?? 'https://open.bigmodel.cn/api/paas/v4'
    if (isNew) {
      setLabel(''); setProviderId(initialProvider); setBaseUrl(initialBase)
      setModel(''); setApiKey(''); setModality('llm'); setPriority(''); setEnabled(true); setSandbox(false)
    } else if (line) {
      setLabel(line.label); setProviderId(line.providerId); setBaseUrl(line.baseUrl)
      setModel(line.model); setApiKey(''); setModality(line.modality || 'llm')
      setPriority(String(line.priority)); setEnabled(line.enabled); setSandbox(Boolean(line.sandbox))
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target, isNew, line])

  const switchProvider = (id: string) => {
    setProviderId(id)
    if (isNew) {
      const provider = providers.find((p) => p.id === id)
      if (provider?.baseUrl) setBaseUrl(provider.baseUrl)
    }
  }

  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      if (isNew) {
        await api.poolAddLine({ label, providerId, baseUrl, model, apiKey, modality, sandbox, priority: Number(priority) || undefined, enabled })
      } else if (line) {
        await api.poolPatchLine(line.id, {
          label, providerId, baseUrl, model, modality, sandbox,
          ...(apiKey ? { apiKey } : {}),
          priority: Number(priority) || line.priority, enabled,
          ...(fundingAction ? {billing: fundingAction === 'confirm'
            ? {mode:'free-tier-only',proof:'user-console-confirmed',confirmedAt:new Date().toISOString()}
            : {mode:'payg-or-unknown'}} : {}),
        })
      }
      onSaved()
    } catch (err) {
      setError((err as ApiError).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={Boolean(target)}
      onClose={onClose}
      title={isNew ? '新增线路' : `编辑线路：${line?.label}`}
      footer={
        <>
          <Button onClick={onClose}>取消</Button>
          <Button variant="primary" onClick={submit} disabled={!baseUrl || !model} loading={busy}>
            {busy ? '保存中…' : '保存'}
          </Button>
        </>
      }
    >
      <div className="col" style={{ gap: 12 }}>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            {line && <label>本线路资金核验
              <select value={fundingAction} onChange={e=>setFundingAction(e.target.value)}>
                <option value="">保持现状</option>
                <option value="confirm">已核实此账号和模型免费用尽即停</option>
                <option value="block">撤销确认并禁调</option>
              </select></label>}
            <Field label="名称" size="sm" value={label} onChange={setLabel} placeholder="方舟 glm-5-4" />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Select
              label="平台" size="sm" value={providerId}
              onChange={(v) => switchProvider(String(v))}
              options={options.length > 0 ? options : [{ value: 'zhipu', label: '智谱' }]} block matchWidth
            />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="Base URL" size="sm" value={baseUrl} onChange={setBaseUrl} placeholder="https://ark.cn-beijing.volces.com/api/v3" />
          </div>
          <div style={{ width: 200 }}>
            <Select label="模态" size="sm" value={modality} onChange={(v) => setModality(String(v))} options={MODALITY_OPTIONS} block matchWidth />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="模型名" size="sm" value={model} onChange={setModel} placeholder="Doubao-Seed-TTS-3.0" />
          </div>
          <div style={{ width: 120 }}>
            <Field label="优先级" size="sm" value={priority} onChange={setPriority} placeholder="自动" />
          </div>
        </div>
        <Field
          label={isNew ? 'API Key（可留空 = 继承平台统一 Key）' : `API Key（留空保持 ${line?.keyMasked ?? '原 Key'} 不变）`}
          size="sm" value={apiKey} onChange={setApiKey} placeholder={isNew ? '留空则用平台统一 Key' : '不修改就别填'}
        />
        <label className="row" style={{ gap: 8, alignItems: 'center', cursor: 'pointer' }}>
          <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
          <span style={{ fontSize: 12.5 }}>启用（停用的线路不参与调度，但保留配置）</span>
        </label>
        <label className="row" style={{ gap: 8, alignItems: 'center', cursor: 'pointer' }}>
          <input type="checkbox" checked={sandbox} onChange={(e) => setSandbox(e.target.checked)} />
          <span style={{ fontSize: 12.5 }}>沙箱线路（只对沙箱项目可见，生产项目永不调度到它）</span>
        </label>
        <div className="tiny muted">
          Key 以 AES-256-GCM 密文落盘；非对话模态（向量/语音/图像/3D）只用于面板管理与测通，不进入聊天调度。
          {JSON_MODE_PROVIDERS.includes(providerId) ? '该平台默认支持 JSON 模式。' : ''}
        </div>
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
      </div>
    </Modal>
  )
}

function PackModal({
  target, providers, defaultProviderId, onClose, onSaved,
}: {
  target: PoolPack | 'new' | null
  providers: PoolProvider[]
  defaultProviderId?: string
  onClose: () => void
  onSaved: () => void
}) {
  const isNew = target === 'new'
  const pack = isNew ? null : (target as PoolPack | null)
  const [label, setLabel] = useState('')
  const [providerId, setProviderId] = useState('zhipu')
  const [model, setModel] = useState('')
  const [unit, setUnit] = useState('token')
  const [modality, setModality] = useState('llm')
  const [initialTokens, setInitialTokens] = useState('')
  const [expiresAt, setExpiresAt] = useState('')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!target) return
    const initialProvider = defaultProviderId ?? 'zhipu'
    if (isNew) {
      setLabel(''); setProviderId(initialProvider); setModel('')
      setUnit('token'); setModality('llm'); setInitialTokens(''); setExpiresAt(''); setNote('')
    } else if (pack) {
      setLabel(pack.label); setProviderId(pack.providerId)
      setModel(pack.model === '*' ? '' : pack.model)
      setUnit(pack.unit || 'token'); setModality(pack.modality || 'llm')
      setInitialTokens(String(pack.initialTokens))
      setExpiresAt(pack.expiresAt.slice(0, 10))
      setNote(pack.note)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target, isNew, pack])

  const pickUnit = (next: string) => {
    setUnit(next)
    const map: Record<string, string> = {
      char: 'tts', second: 'asr', minute: 'tts', image: 'image',
    }
    if (map[next] && (modality === 'llm' || modality === '')) setModality(map[next])
  }

  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      const payload = {
        label, providerId,
        model: model.trim() || '*',
        unit, modality,
        initialTokens: Number(initialTokens.replace(/[,_\s]/g, '')),
        expiresAt,
        note,
      }
      if (isNew) await api.poolAddPack(payload)
      else if (pack) await api.poolPatchPack(pack.id, payload)
      onSaved()
    } catch (err) {
      setError((err as ApiError).message)
    } finally {
      setBusy(false)
    }
  }

  const unitLabel = UNIT_LABEL[unit] ?? unit

  return (
    <Modal
      open={Boolean(target)}
      onClose={onClose}
      title={isNew ? '新增资源包' : `编辑资源包：${pack?.label}`}
      footer={
        <>
          <Button onClick={onClose}>取消</Button>
          <Button variant="primary" onClick={submit} disabled={!label || !initialTokens || !expiresAt} loading={busy}>
            {busy ? '保存中…' : '保存'}
          </Button>
        </>
      }
    >
      <div className="col" style={{ gap: 12 }}>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="资源包名称" size="sm" value={label} onChange={setLabel} placeholder="方舟试用 · Doubao-Seed-TTS-3.0" />
          </div>
          <div style={{ width: 150 }}>
            <Select
              label="所属平台" size="sm" value={providerId}
              onChange={(v) => setProviderId(String(v))}
              options={providerOptions(providers).length > 0 ? providerOptions(providers) : [{ value: 'zhipu', label: '智谱' }]} block matchWidth
            />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="适用模型（留空 = 该平台所有按量基础模型）" size="sm" value={model} onChange={setModel} placeholder="qwen3.8-max" />
          </div>
          <div style={{ width: 170 }}>
            <Select label="额度单位" size="sm" value={unit} onChange={(v) => pickUnit(String(v))} options={UNIT_OPTIONS} block matchWidth />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label={`总额（${unitLabel}）`} size="sm" value={initialTokens} onChange={setInitialTokens} placeholder="500000" />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="模态" size="sm" value={modality} onChange={setModality} placeholder="llm" />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="到期日期" size="sm" value={expiresAt} onChange={setExpiresAt} placeholder="2027-06-03" />
          </div>
          <div style={{ flex: 2, minWidth: 0 }}>
            <Field label="备注" size="sm" value={note} onChange={setNote} placeholder="试用期半年，2026-12-03 起" />
          </div>
        </div>
        <div className="tiny muted">
          token 包：余量按「快照后的真实消耗」估算（先到期先扣），把控制台最新余量填进「总额」可重新对齐。
          非 token 包（字符/秒/分钟/张）：先登记观测——只显示余量与到期倒计时，不自动扣减、不参与停线；P5 语音接入后转自动扣。
        </div>
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
      </div>
    </Modal>
  )
}

function ProjectsPanel({
  onChanged, readOnly, lines,
}: {
  onChanged: () => void
  readOnly: boolean
  lines: PoolLine[]
}) {
  const { pushToast } = useLive()
  const [projects, setProjects] = useState<PoolProject[]>([])
  const [creating, setCreating] = useState(false)
  const [newId, setNewId] = useState('')
  const [issued, setIssued] = useState<{ id: string; token: string } | null>(null)
  const [editing, setEditing] = useState<PoolProject | null>(null)
  const [sandbox, setSandbox] = useState(false)
  const [allowedText, setAllowedText] = useState('')
  const [saving, setSaving] = useState(false)

  const load = useCallback(async () => {
    try {
      setProjects((await api.poolProjects()).projects)
    } catch {
      /* 面板加载失败静默，主面板会报错 */
    }
  }, [])

  useEffect(() => { void load() }, [load])

  const issue = async () => {
    try {
      const res = await api.poolAddProject(newId.trim())
      setIssued(res)
      setCreating(false)
      setNewId('')
      onChanged()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  const remove = async (id: string) => {
    try {
      await api.poolDeleteProject(id)
      pushToast(`项目已吊销：${id}`, 'success')
      void load()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  // 治理台总开关：关闭后令牌仍保留，但该调用方无法再拿到任何线路。
  const toggleAllow = async (project: { id: string; allowDispatch: boolean }) => {
    const next = !project.allowDispatch
    try {
      await api.poolPatchProject(project.id, { allowDispatch: next })
      pushToast(next ? `已允许 ${project.id} 调用模型池` : `已停用 ${project.id} 的模型池调用`, 'success')
      void load()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }

  const openPolicy = (project: PoolProject) => {
    setEditing(project)
    setSandbox(Boolean(project.sandbox))
    setAllowedText((project.allowedLineIds ?? []).join(', '))
  }

  const savePolicy = async () => {
    if (!editing) return
    setSaving(true)
    try {
      const ids = allowedText.split(/[,，\s]+/).map((value) => value.trim()).filter(Boolean)
      await api.poolPatchProject(editing.id, {
        allowDispatch: editing.allowDispatch,
        sandbox,
        allowedLineIds: ids,
      })
      pushToast(`已更新 ${editing.id} 的隔离策略`, 'success')
      setEditing(null)
      void load()
      onChanged()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    } finally {
      setSaving(false)
    }
  }

  const copyToken = async () => {
    if (!issued) return
    try {
      await navigator.clipboard.writeText(issued.token)
      pushToast('项目令牌已复制（关掉弹窗后将无法再次查看）', 'success')
    } catch {
      pushToast('复制失败，请手动选中文本复制', 'error')
    }
  }

  return (
    <Panel>
      <SectionHead
        title="项目注册"
        sub="接入方凭 Bearer 令牌调用 dispatch / usage / failure；「允许调用」是治理台侧开关，关掉即刻切断该调用方，令牌无需轮换"
        right={<Button size="sm" variant="primary" leading={<Icon name="plus" size={13} />} onClick={() => setCreating(true)} disabled={readOnly}>注册项目</Button>}
      />
      <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>
        {projects.length === 0 && <span className="tiny muted">还没有注册项目——waiyu-baodian 迁移脚本会自动注册并保存令牌。</span>}
        {projects.map((project) => (
          <span key={project.id} className="chip outline row" style={{ height: 26, gap: 6 }}>
            {project.id}
            {project.sandbox && <span className="badge" style={{ fontSize: 10 }}>沙箱</span>}
            <button
              className="btn sm ghost"
              onClick={() => { void toggleAllow(project) }}
              disabled={readOnly}
              title={project.allowDispatch ? '当前允许调用；点击停用（令牌保留，可随时恢复）' : '当前已停用；点击恢复调用'}
              style={{ height: 18, padding: '0 4px', color: project.allowDispatch ? 'var(--ok)' : 'var(--ink-3)' }}
            >
              {project.allowDispatch ? '● 允许调用' : '○ 已停用'}
            </button>
            <button className="btn sm ghost" onClick={() => openPolicy(project)} disabled={readOnly} style={{ height: 18, padding: '0 4px' }}>策略</button>
            <button className="btn sm ghost" onClick={() => { void remove(project.id) }} disabled={readOnly} style={{ height: 18, padding: '0 4px' }}>吊销</button>
          </span>
        ))}
      </div>

      <Modal
        open={creating}
        onClose={() => setCreating(false)}
        title="注册接入项目"
        footer={
          <>
            <Button onClick={() => setCreating(false)}>取消</Button>
            <Button variant="primary" onClick={issue} disabled={!newId.trim()}>签发令牌</Button>
          </>
        }
      >
        <div className="col" style={{ gap: 12 }}>
          <Field label="项目 ID" size="sm" value={newId} onChange={setNewId} placeholder="waiyu-baodian / languagetv" />
          <div className="tiny muted">项目用这个 id + 签发的令牌调用 /api/pool/dispatch。令牌仅展示一次，请立即保存到项目配置。</div>
        </div>
      </Modal>

      <Modal
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={`隔离策略：${editing?.id ?? ''}`}
        footer={
          <>
            <Button onClick={() => setEditing(null)}>取消</Button>
            <Button variant="primary" onClick={() => { void savePolicy() }} loading={saving}>保存策略</Button>
          </>
        }
      >
        <div className="col" style={{ gap: 12 }}>
          <label className="row" style={{ gap: 8, alignItems: 'center', cursor: 'pointer' }}>
            <input type="checkbox" checked={sandbox} onChange={(e) => setSandbox(e.target.checked)} />
            <span style={{ fontSize: 12.5 }}>沙箱项目（只拿沙箱线路，失败不挂生产冷却不清成功计数）</span>
          </label>
          <Field
            label="线路白名单（逗号分隔，留空 = 不限制）"
            size="sm" value={allowedText} onChange={setAllowedText}
            placeholder="例如：L1, L2"
          />
          <div className="tiny muted">
            可选线路：{lines.slice(0, 12).map((line) => `${line.id}${line.sandbox ? '(沙箱)' : ''}`).join(' · ') || '暂无'}
            。白名单只影响 dispatch 可见范围，不改变线路本身的状态。
          </div>
        </div>
      </Modal>

      <Modal
        open={Boolean(issued)}
        onClose={() => setIssued(null)}
        title={`项目令牌：${issued?.id}`}
        footer={
          <>
            <Button onClick={() => { void copyToken() }}>复制令牌</Button>
            <Button variant="primary" onClick={() => setIssued(null)}>我已保存</Button>
          </>
        }
      >
        <div className="col" style={{ gap: 10 }}>
          <div className="tiny muted">关闭后将只保留密文，无法再次查看。请立刻复制保存：</div>
          <div className="mono" style={{ fontSize: 12, padding: '10px 12px', borderRadius: 10, background: 'var(--glass-lo)', wordBreak: 'break-all' }}>
            {issued?.token}
          </div>
        </div>
      </Modal>
    </Panel>
  )
}

const TRASH_LABEL: Record<string, string> = {
  lines: '线路', packs: '资源包', projects: '项目', providers: '平台',
}

function TrashPanel({
  entries, readOnly, onChanged,
}: {
  entries: PoolTrashEntry[]
  readOnly: boolean
  onChanged: () => void
}) {
  const { pushToast } = useLive()
  const [busy, setBusy] = useState('')

  const act = async (kind: string, id: string, purge: boolean) => {
    if (purge && !window.confirm(`彻底删除 ${TRASH_LABEL[kind] ?? kind} ${id}？此操作不可恢复。`)) return
    setBusy(id)
    try {
      if (purge) await api.poolPurge(kind, id)
      else await api.poolRestore(kind, id)
      pushToast(purge ? '已从回收站永久删除' : '已恢复，原 ID 与令牌保持不变', 'success')
      onChanged()
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    } finally {
      setBusy('')
    }
  }

  // entries 类型上允许 null（旧后端空回收站返回 nil slice），这里统一收敛成数组
  const list = entries ?? []
  if (list.length === 0) {
    return <div className="tiny muted" style={{ padding: '8px 0' }}>回收站是空的。删除的线路 / 资源包 / 项目会先留在这里。</div>
  }
  return (
    <div className="col" style={{ gap: 6 }}>
      {list.map((entry) => (
        <div key={`${entry.kind}/${entry.id}`} className="row" style={{ gap: 10, alignItems: 'center' }}>
          <span className="badge">{TRASH_LABEL[entry.kind] ?? entry.kind}</span>
          <strong style={{ fontSize: 12 }}>{entry.label || entry.id}</strong>
          <span className="tiny muted mono">{entry.id}</span>
          <div className="spacer" />
          <span className="tiny muted">删除于 {relative(entry.deletedAt)}</span>
          <Button size="sm" disabled={readOnly || busy !== ''} onClick={() => { void act(entry.kind, entry.id, false) }}>恢复</Button>
          <Button size="sm" variant="danger" disabled={readOnly || busy !== ''} onClick={() => { void act(entry.kind, entry.id, true) }}>永久删除</Button>
        </div>
      ))}
    </div>
  )
}
