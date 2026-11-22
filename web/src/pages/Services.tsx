import { useMemo, useState } from 'react'
import { api, ApiError } from '../api/client'
import { useLive } from '../hooks/useLive'
import { KIND_LABEL } from '../lib/format'
import { Panel, SectionHead } from '../components/Glass'
import { ServiceTable } from '../components/ServiceTable'
import { ServiceDrawer } from '../components/ServiceDrawer'
import { Modal } from '../components/Overlay'
import { Icon } from '../components/Icons'

const KINDS = ['all', 'edge', 'backend', 'model', 'asr', 'storage', 'worker'] as const
const STATUSES = [
  { key: 'all', label: '全部' },
  { key: 'running', label: '运行中' },
  { key: 'degraded', label: '降级' },
  { key: 'stopped', label: '已停止' },
] as const

export default function Services() {
  const { services, pushToast, refresh } = useLive()
  const [kind, setKind] = useState<string>('all')
  const [status, setStatus] = useState<string>('all')
  const [q, setQ] = useState('')
  const [openId, setOpenId] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)

  const filtered = useMemo(() => {
    return services.filter((s) => {
      if (kind !== 'all' && s.kind !== kind) return false
      if (status !== 'all' && s.runtime.status !== status) return false
      if (q) {
        const needle = q.toLowerCase()
        const hay = `${s.id} ${s.name} ${s.group} ${s.owner} ${(s.tags ?? []).join(' ')}`.toLowerCase()
        if (!hay.includes(needle)) return false
      }
      return true
    })
  }, [services, kind, status, q])

  return (
    <div className="col" style={{ gap: 16 }}>
      <Panel tight>
        <div className="row" style={{ gap: 10, flexWrap: 'wrap' }}>
          <div className="field" style={{ width: 240 }}>
            <Icon name="search" size={14} />
            <input placeholder="搜索服务名 / id / 负责人" value={q} onChange={(e) => setQ(e.target.value)} />
          </div>
          <div className="row" style={{ gap: 4 }}>
            {KINDS.map((k) => (
              <button key={k} className={`chip filter ${kind === k ? 'on' : ''}`} onClick={() => setKind(k)}>
                {k === 'all' ? '全部类型' : KIND_LABEL[k]}
              </button>
            ))}
          </div>
          <div className="spacer" />
          <div className="row" style={{ gap: 4 }}>
            {STATUSES.map((s) => (
              <button key={s.key} className={`chip filter ${status === s.key ? 'on' : ''}`} onClick={() => setStatus(s.key)}>
                {s.label}
              </button>
            ))}
          </div>
          <button className="btn primary" onClick={() => setCreating(true)}>
            <Icon name="plus" size={13} />登记服务
          </button>
        </div>
      </Panel>

      <Panel>
        <SectionHead
          title={`${filtered.length} 个服务`}
          sub={`共 ${services.length} 个纳管单元 · 点击行查看详情与操作`}
          right={
            <div className="row" style={{ gap: 6 }}>
              <span className="chip outline">P0 {services.filter((s) => s.tags?.includes('P0')).length}</span>
              <span className="chip outline">模型 {services.filter((s) => s.kind === 'model').length}</span>
              <span className="chip outline">语音 {services.filter((s) => s.kind === 'asr').length}</span>
            </div>
          }
        />
        <ServiceTable items={filtered} onOpen={setOpenId} />
      </Panel>

      <ServiceDrawer serviceId={openId} onClose={() => setOpenId(null)} />
      <CreateServiceModal
        open={creating}
        onClose={() => setCreating(false)}
        onCreated={async (name) => {
          pushToast(`${name} 已登记`, 'success')
          await refresh()
        }}
      />
    </div>
  )
}

function CreateServiceModal({
  open, onClose, onCreated,
}: {
  open: boolean
  onClose: () => void
  onCreated: (name: string) => void
}) {
  const [form, setForm] = useState({
    id: '', name: '', kind: 'backend', mode: 'observed', group: '业务中台',
    port: '', cwd: '', repoUrl: '', branch: 'main', owner: '', pid: '', logPath: '',
  })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      await api.createService({
        id: form.id.trim(),
        name: form.name.trim(),
        kind: form.kind as never,
        mode: form.mode as never,
        group: form.group,
        port: form.port ? Number(form.port) : undefined,
        cwd: form.cwd,
        repoUrl: form.repoUrl,
        branch: form.branch,
        owner: form.owner,
        pid: form.pid ? Number(form.pid) : undefined,
        logPath: form.logPath || undefined,
        dependsOn: [],
        version: 'v0.0.1',
      } as never)
      onCreated(form.name || form.id)
      onClose()
      setForm({ ...form, id: '', name: '', port: '', cwd: '', repoUrl: '', pid: '', logPath: '' })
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
      title="登记一个服务"
      footer={
        <>
          <button className="btn" onClick={onClose}>取消</button>
          <button className="btn primary" onClick={submit} disabled={busy || !form.id || !form.name}>
            {busy ? '提交中…' : '写入服务清单'}
          </button>
        </>
      }
    >
      <div className="col" style={{ gap: 10 }}>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>服务 ID</div>
            <div className="field"><input value={form.id} onChange={(e) => setForm({ ...form, id: e.target.value })} placeholder="如 grammar-v2" /></div>
          </div>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>显示名称</div>
            <div className="field"><input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="如 语法批改 v2" /></div>
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>类型</div>
            <select className="field" value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value })}>
              {['edge', 'backend', 'model', 'asr', 'storage', 'worker'].map((k) => <option key={k} value={k}>{KIND_LABEL[k]}</option>)}
            </select>
          </div>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>纳管方式</div>
            <select className="field" value={form.mode} onChange={(e) => setForm({ ...form, mode: e.target.value })}>
              <option value="observed">只观测（PID / 日志）</option>
              <option value="managed">平台托管（启动命令）</option>
              <option value="demo">演示实例</option>
            </select>
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>端口</div>
            <div className="field"><input value={form.port} onChange={(e) => setForm({ ...form, port: e.target.value })} placeholder="8106" /></div>
          </div>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>{form.mode === 'managed' ? '工作目录' : '进程 PID'}</div>
            <div className="field">
              <input
                value={form.mode === 'managed' ? form.cwd : form.pid}
                onChange={(e) => setForm(form.mode === 'managed' ? { ...form, cwd: e.target.value } : { ...form, pid: e.target.value })}
                placeholder={form.mode === 'managed' ? '/Users/zhua/Projects/...' : '45231'}
              />
            </div>
          </div>
        </div>
        <div>
          <div className="label" style={{ marginBottom: 5 }}>代码仓库</div>
          <div className="field"><input value={form.repoUrl} onChange={(e) => setForm({ ...form, repoUrl: e.target.value })} placeholder="git@git.pcxx.internal:lingua/xxx.git" /></div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>分支</div>
            <div className="field"><input value={form.branch} onChange={(e) => setForm({ ...form, branch: e.target.value })} /></div>
          </div>
          <div style={{ flex: 1 }}>
            <div className="label" style={{ marginBottom: 5 }}>负责人</div>
            <div className="field"><input value={form.owner} onChange={(e) => setForm({ ...form, owner: e.target.value })} placeholder="业务研发组" /></div>
          </div>
        </div>
        {form.mode === 'observed' && (
          <div>
            <div className="label" style={{ marginBottom: 5 }}>日志文件路径（可选）</div>
            <div className="field"><input value={form.logPath} onChange={(e) => setForm({ ...form, logPath: e.target.value })} placeholder="/var/log/lingua/xxx.log" /></div>
          </div>
        )}
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
        <div className="tiny faint">服务清单会写入 config/registry.json，可直接纳入 Git 版本管理。</div>
      </div>
    </Modal>
  )
}
