import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button, EmptyState, Field, Select } from '@waiyubaodian/ui-kit'
import { api, ApiError } from '../api/client'
import type { PoolLine, PoolPack } from '../api/types'
import { useLive } from '../hooks/useLive'
import { relative } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { Modal } from '../components/Overlay'
import { Icon } from '../components/Icons'

/**
 * 模型池管理页 —— 线路与资源包的唯一维护入口。
 *
 * waiyu-baodian / languageTV 通过 /api/pool/dispatch 领取候选线路，
 * 这里是唯一能改池数据的地方（P3 起 baodian 面板摘除写入口）。
 */

const PROVIDERS = [
  { value: 'zhipu', label: '智谱 GLM', sublabel: 'jsonMode 开' },
  { value: 'hunyuan', label: '腾讯混元', sublabel: 'jsonMode 关' },
  { value: 'modelscope', label: '魔搭 ModelScope', sublabel: 'jsonMode 关' },
  { value: 'dashscope', label: '通义千问', sublabel: 'jsonMode 开' },
  { value: 'deepseek', label: 'DeepSeek', sublabel: 'jsonMode 开' },
  { value: 'custom', label: '自定义接口', sublabel: '按 Base URL 判断' },
]

const STATUS_STYLE: Record<string, { label: string; color: string }> = {
  ready: { label: '可用', color: 'var(--ok)' },
  cooling: { label: '冷却中', color: 'var(--warn)' },
  exhausted: { label: '额度用尽', color: 'var(--crit)' },
  invalid: { label: 'Key 无效', color: 'var(--crit)' },
}

const fmtTokens = (n: number) => n.toLocaleString('en-US')

export default function Pool() {
  const { pushToast } = useLive()
  const [lines, setLines] = useState<PoolLine[]>([])
  const [packs, setPacks] = useState<PoolPack[]>([])
  const [editingLine, setEditingLine] = useState<PoolLine | 'new' | null>(null)
  const [editingPack, setEditingPack] = useState<PoolPack | 'new' | null>(null)

  const load = useCallback(async () => {
    try {
      const [lineRes, packRes] = await Promise.all([api.poolLines(), api.poolPacks()])
      setLines(lineRes.lines)
      setPacks(packRes.packs)
    } catch (err) {
      pushToast((err as ApiError).message, 'error')
    }
  }, [pushToast])

  useEffect(() => { void load() }, [load])

  const readyCount = lines.filter((l) => l.enabled && l.status === 'ready' && !l.packStopped).length
  const coolingCount = lines.filter((l) => l.status === 'cooling' || l.status === 'exhausted').length
  const remaining = packs.reduce((sum, p) => sum + p.remainingTokens, 0)
  const urgentPacks = packs.filter((p) => p.urgent)

  const move = async (line: PoolLine, dir: -1 | 1) => {
    const ids = lines.map((l) => l.id)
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
      <Panel tight>
        <div className="row" style={{ gap: 18 }}>
          <Stat label="线路可用" value={`${readyCount}/${lines.length}`} color="var(--ok)" />
          <Stat label="冷却/用尽" value={coolingCount} color={coolingCount > 0 ? 'var(--warn)' : undefined} />
          <Stat label="资源包预计余量" value={fmtTokens(remaining)} />
          <Stat label="紧迫包（14 天内到期）" value={urgentPacks.length} color={urgentPacks.length > 0 ? 'var(--accent)' : undefined} />
          <div className="spacer" />
          <Button size="sm" leading={<Icon name="refresh" size={13} />} onClick={() => { void load() }}>刷新</Button>
        </div>
      </Panel>

      <Panel lift>
        <SectionHead
          title="线路（Key 池）"
          sub="一条线路 = 平台 + Key + 模型；按优先级排队，快到期的资源包覆盖的线路自动优先"
          right={<Button size="sm" variant="primary" leading={<Icon name="plus" size={13} />} onClick={() => setEditingLine('new')}>新增线路</Button>}
        />
        {lines.length === 0 && <EmptyState title="还没有线路" hint="先新增一条，或运行 waiyu-baodian 的迁移脚本导入" compact />}
        <div className="col" style={{ gap: 8 }}>
          {lines.map((line, index) => (
            <LineRow
              key={line.id}
              line={line}
              onMove={(dir) => { void move(line, dir) }}
              onEdit={() => setEditingLine(line)}
              onReset={() => { void resetLine(line) }}
              onDelete={() => { void removeLine(line) }}
              first={index === 0}
              last={index === lines.length - 1}
            />
          ))}
        </div>
      </Panel>

      <Panel lift>
        <SectionHead
          title="资源包（token 额度）"
          sub="余量按快照后的真实消耗估算（先到期先扣）；改总额 = 重新对齐控制台余量"
          right={<Button size="sm" variant="primary" leading={<Icon name="plus" size={13} />} onClick={() => setEditingPack('new')}>新增资源包</Button>}
        />
        {packs.length === 0 && <EmptyState title="还没有资源包" hint="把平台赠送的 token 包录入这里，调度会优先烧快到期的" compact />}
        <div className="col" style={{ gap: 8 }}>
          {packs.map((pack) => (
            <PackRow key={pack.id} pack={pack} onEdit={() => setEditingPack(pack)} onDelete={() => { void removePack(pack) }} />
          ))}
        </div>
      </Panel>

      <ProjectsPanel onChanged={load} />

      <LineModal
        key={String(editingLine === 'new' ? 'new' : editingLine?.id ?? 'closed')}
        target={editingLine}
        onClose={() => setEditingLine(null)}
        onSaved={() => { setEditingLine(null); void load() }}
      />
      <PackModal
        key={String(editingPack === 'new' ? 'new' : editingPack?.id ?? 'closed')}
        target={editingPack}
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

function LineRow({
  line, onMove, onEdit, onReset, onDelete, first, last,
}: {
  line: PoolLine
  onMove: (dir: -1 | 1) => void
  onEdit: () => void
  onReset: () => void
  onDelete: () => void
  first: boolean
  last: boolean
}) {
  const st = STATUS_STYLE[line.status] ?? { label: line.status, color: 'var(--ink-3)' }
  const cooling = line.cooldownUntil && new Date(line.cooldownUntil) > new Date()
  const urgent = line.urgentExpiryMs > 0
  return (
    <div className="row" style={{ gap: 10, padding: '9px 12px', borderRadius: 12, background: 'var(--glass-lo)' }}>
      <div className="col" style={{ gap: 2, width: 46 }}>
        <button className="btn sm ghost" disabled={first} onClick={() => onMove(-1)} style={{ padding: '0 6px', height: 20 }}>↑</button>
        <button className="btn sm ghost" disabled={last} onClick={() => onMove(1)} style={{ padding: '0 6px', height: 20 }}>↓</button>
      </div>
      <div className="col" style={{ gap: 2, minWidth: 0, flex: 1 }}>
        <div className="row" style={{ gap: 8 }}>
          <strong style={{ fontSize: 13 }}>{line.label || '(未命名)'}</strong>
          <span className="chip outline" style={{ height: 18 }}>{line.providerId}</span>
          <span className="mono tiny muted">{line.model}</span>
          {!line.enabled && <span className="chip outline" style={{ height: 18, color: 'var(--ink-3)' }}>已停用</span>}
          {line.packStopped && (
            <span className="chip outline" style={{ height: 18, color: 'var(--crit)' }} title="该模型的显式资源包已全部过期/耗尽，线路停用以免掉进按量计费">
              包尽停线
            </span>
          )}
          {urgent && (
            <span className="chip outline" style={{ height: 18, color: 'var(--accent)' }} title="有 14 天内到期且有余量的资源包，调度优先">
              紧迫优先
            </span>
          )}
        </div>
        <div className="tiny muted row" style={{ gap: 8, flexWrap: 'wrap' }}>
          <span>{line.keyMasked || '未配 Key'}</span>
          <span>优先级 {line.priority}</span>
          <span>成功 {line.successCount} / 失败 {line.failCount}</span>
          {cooling && <span style={{ color: 'var(--warn)' }}>冷却至 {relative(line.cooldownUntil!)}</span>}
          {line.lastError && <span style={{ color: 'var(--crit)' }}>{line.lastError}</span>}
          {!line.lastError && line.lastUsedAt && <span>上次使用 {relative(line.lastUsedAt)}</span>}
        </div>
      </div>
      <span style={{ fontSize: 12, fontWeight: 600, color: st.color }}>{st.label}</span>
      <button className="btn sm ghost" onClick={onEdit}>编辑</button>
      {(line.status !== 'ready' || line.failCount > 0) && <button className="btn sm" onClick={onReset}>恢复</button>}
      <button className="btn sm ghost" onClick={onDelete}>删除</button>
    </div>
  )
}

function PackRow({ pack, onEdit, onDelete }: { pack: PoolPack; onEdit: () => void; onDelete: () => void }) {
  const pct = pack.initialTokens > 0 ? Math.min(100, (pack.remainingTokens / pack.initialTokens) * 100) : 0
  const barColor = pack.expired ? 'var(--ink-3)' : pack.remainingTokens === 0 ? 'var(--crit)' : pack.urgent ? 'var(--accent)' : 'var(--ok)'
  return (
    <div className="row" style={{ gap: 12, padding: '10px 12px', borderRadius: 12, background: 'var(--glass-lo)' }}>
      <div className="col" style={{ gap: 3, flex: 1, minWidth: 0 }}>
        <div className="row" style={{ gap: 8 }}>
          <strong style={{ fontSize: 13 }}>{pack.label}</strong>
          <span className="chip outline" style={{ height: 18 }}>{pack.providerId}</span>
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
            余 {fmtTokens(pack.remainingTokens)} / {fmtTokens(pack.initialTokens)}
          </span>
        </div>
        <div className="tiny muted">
          {pack.expired
            ? '已于 ' + relative(pack.expiresAt) + ' 过期'
            : `${pack.daysLeft} 天后到期（${relative(pack.expiresAt)}）· 已用 ${fmtTokens(pack.usedTokens)}（估算）`}
          {pack.note ? ` · ${pack.note}` : ''}
        </div>
      </div>
      <button className="btn sm ghost" onClick={onEdit}>编辑</button>
      <button className="btn sm ghost" onClick={onDelete}>删除</button>
    </div>
  )
}

function providerDefaultJsonMode(providerId: string): boolean {
  return ['zhipu', 'dashscope', 'deepseek'].includes(providerId)
}

function LineModal({
  target, onClose, onSaved,
}: {
  target: PoolLine | 'new' | null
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
  const [priority, setPriority] = useState('')
  const [enabled, setEnabled] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!target) return
    if (isNew) {
      setLabel(''); setProviderId('zhipu'); setBaseUrl('https://open.bigmodel.cn/api/paas/v4')
      setModel(''); setApiKey(''); setPriority(''); setEnabled(true)
    } else if (line) {
      setLabel(line.label); setProviderId(line.providerId); setBaseUrl(line.baseUrl)
      setModel(line.model); setApiKey(''); setPriority(String(line.priority)); setEnabled(line.enabled)
    }
  }, [target, isNew, line])

  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      if (isNew) {
        await api.poolAddLine({ label, providerId, baseUrl, model, apiKey, priority: Number(priority) || undefined, enabled })
      } else if (line) {
        await api.poolPatchLine(line.id, {
          label, providerId, baseUrl, model,
          ...(apiKey ? { apiKey } : {}),
          priority: Number(priority) || line.priority, enabled,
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
          <Button variant="primary" onClick={submit} disabled={!baseUrl || !model || (isNew && !apiKey)} loading={busy}>
            {busy ? '保存中…' : '保存'}
          </Button>
        </>
      }
    >
      <div className="col" style={{ gap: 12 }}>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="名称" size="sm" value={label} onChange={setLabel} placeholder="智谱学习-1" />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Select
              label="平台" size="sm" value={providerId}
              onChange={(v) => { setProviderId(v); if (isNew) setBaseUrl(v === 'zhipu' ? 'https://open.bigmodel.cn/api/paas/v4' : v === 'hunyuan' ? 'https://tokenhub.tencentmaas.com/v1' : baseUrl) }}
              options={PROVIDERS} block matchWidth
            />
          </div>
        </div>
        <Field label="Base URL" size="sm" value={baseUrl} onChange={setBaseUrl} placeholder="https://open.bigmodel.cn/api/paas/v4" />
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="模型名" size="sm" value={model} onChange={setModel} placeholder="glm-4.5-air" />
          </div>
          <div style={{ width: 120 }}>
            <Field label="优先级" size="sm" value={priority} onChange={setPriority} placeholder="自动" />
          </div>
        </div>
        <Field
          label={isNew ? 'API Key' : `API Key（留空保持 ${line?.keyMasked ?? '原 Key'} 不变）`}
          size="sm" value={apiKey} onChange={setApiKey} placeholder={isNew ? '粘贴平台 Key' : '不修改就别填'}
        />
        <label className="row" style={{ gap: 8, alignItems: 'center', cursor: 'pointer' }}>
          <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
          <span style={{ fontSize: 12.5 }}>启用（停用的线路不参与调度，但保留配置）</span>
        </label>
        <div className="tiny muted">
          Key 以 AES-256-GCM 密文落盘（{providerDefaultJsonMode(providerId) ? '该平台默认支持 JSON 模式' : '该平台默认不支持 JSON 模式'}）。
          明文只在本机回环内传输，不会出现在日志与导出里。
        </div>
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
      </div>
    </Modal>
  )
}

function PackModal({
  target, onClose, onSaved,
}: {
  target: PoolPack | 'new' | null
  onClose: () => void
  onSaved: () => void
}) {
  const isNew = target === 'new'
  const pack = isNew ? null : (target as PoolPack | null)
  const [label, setLabel] = useState('')
  const [providerId, setProviderId] = useState('zhipu')
  const [model, setModel] = useState('')
  const [initialTokens, setInitialTokens] = useState('')
  const [expiresAt, setExpiresAt] = useState('')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!target) return
    if (isNew) {
      setLabel(''); setProviderId('zhipu'); setModel(''); setInitialTokens(''); setExpiresAt(''); setNote('')
    } else if (pack) {
      setLabel(pack.label); setProviderId(pack.providerId)
      setModel(pack.model === '*' ? '' : pack.model)
      setInitialTokens(String(pack.initialTokens))
      setExpiresAt(pack.expiresAt.slice(0, 10))
      setNote(pack.note)
    }
  }, [target, isNew, pack])

  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      const payload = {
        label, providerId,
        model: model.trim() || '*',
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
            <Field label="资源包名称" size="sm" value={label} onChange={setLabel} placeholder="新用户礼包 · glm-5.3-flash" />
          </div>
          <div style={{ width: 150 }}>
            <Select label="所属平台" size="sm" value={providerId} onChange={setProviderId} options={PROVIDERS} block matchWidth />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="适用模型（留空 = 该平台所有按量基础模型）" size="sm" value={model} onChange={setModel} placeholder="glm-5.3-flash" />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="总额（token）" size="sm" value={initialTokens} onChange={setInitialTokens} placeholder="5000000" />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="到期日期" size="sm" value={expiresAt} onChange={setExpiresAt} placeholder="2026-12-05" />
          </div>
          <div style={{ flex: 2, minWidth: 0 }}>
            <Field label="备注" size="sm" value={note} onChange={setNote} placeholder="适用于 glm-5.3-flash 模型" />
          </div>
        </div>
        <div className="tiny muted">
          余量按「快照后的真实消耗」估算，平台控制台才是权威值；在其他系统烧掉的 token 这里看不到——
          把控制台最新余量填进「总额」即可重新对齐（快照基点会重置为现在）。
        </div>
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
      </div>
    </Modal>
  )
}

function ProjectsPanel({ onChanged }: { onChanged: () => void }) {
  const { pushToast } = useLive()
  const [projects, setProjects] = useState<{ id: string; createdAt: string }[]>([])
  const [creating, setCreating] = useState(false)
  const [newId, setNewId] = useState('')
  const [issued, setIssued] = useState<{ id: string; token: string } | null>(null)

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
        sub="接入方凭 Bearer 令牌调用 dispatch / usage / failure；令牌只在签发时展示一次"
        right={<Button size="sm" variant="primary" leading={<Icon name="plus" size={13} />} onClick={() => setCreating(true)}>注册项目</Button>}
      />
      <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>
        {projects.length === 0 && <span className="tiny muted">还没有注册项目——waiyu-baodian 迁移脚本会自动注册并保存令牌。</span>}
        {projects.map((project) => (
          <span key={project.id} className="chip outline row" style={{ height: 26, gap: 6 }}>
            {project.id}
            <button className="btn sm ghost" onClick={() => { void remove(project.id) }} style={{ height: 18, padding: '0 4px' }}>吊销</button>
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
