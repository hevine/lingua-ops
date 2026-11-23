import { useMemo, useState } from 'react'
import { Button, Field, Select } from '@waiyubaodian/ui-kit'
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
          <div style={{ width: 240 }}>
            <Field
              size="sm"
              leading={<Icon name="search" size={14} />}
              placeholder="搜索服务名 / id / 负责人"
              value={q}
              onChange={setQ}
            />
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
          <Button variant="primary" leading={<Icon name="plus" size={13} />} onClick={() => setCreating(true)}>
            登记服务
          </Button>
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

  const set = <K extends keyof typeof form>(key: K, value: string) => setForm((prev) => ({ ...prev, [key]: value }))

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
          <Button onClick={onClose}>取消</Button>
          <Button variant="primary" onClick={submit} disabled={!form.id || !form.name} loading={busy}>
            {busy ? '提交中…' : '写入服务清单'}
          </Button>
        </>
      }
    >
      <div className="col" style={{ gap: 10 }}>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="服务 ID" value={form.id} onChange={(v) => set('id', v)} placeholder="如 grammar-v2" size="sm" />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="显示名称" value={form.name} onChange={(v) => set('name', v)} placeholder="如 语法批改 v2" size="sm" />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Select
              label="类型"
              size="sm"
              value={form.kind}
              onChange={(v) => set('kind', v)}
              options={['edge', 'backend', 'model', 'asr', 'storage', 'worker'].map((k) => ({ value: k, label: KIND_LABEL[k] }))}
              matchWidth
              block
            />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Select
              label="纳管方式"
              size="sm"
              value={form.mode}
              onChange={(v) => set('mode', v)}
              options={[
                { value: 'observed', label: '只观测（PID / 日志）' },
                { value: 'managed', label: '平台托管（启动命令）' },
                { value: 'demo', label: '演示实例' },
              ]}
              matchWidth
              block
            />
          </div>
        </div>
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="端口" value={form.port} onChange={(v) => set('port', v)} placeholder="8106" size="sm" />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field
              label={form.mode === 'managed' ? '工作目录' : '进程 PID'}
              value={form.mode === 'managed' ? form.cwd : form.pid}
              onChange={(v) => set(form.mode === 'managed' ? 'cwd' : 'pid', v)}
              placeholder={form.mode === 'managed' ? '/Users/zhua/Projects/...' : '45231'}
              size="sm"
            />
          </div>
        </div>
        <Field label="代码仓库" value={form.repoUrl} onChange={(v) => set('repoUrl', v)} placeholder="git@git.pcxx.internal:lingua/xxx.git" size="sm" />
        <div className="row" style={{ gap: 10 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="分支" value={form.branch} onChange={(v) => set('branch', v)} size="sm" />
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Field label="负责人" value={form.owner} onChange={(v) => set('owner', v)} placeholder="业务研发组" size="sm" />
          </div>
        </div>
        {form.mode === 'observed' && (
          <Field label="日志文件路径（可选）" value={form.logPath} onChange={(v) => set('logPath', v)} placeholder="/var/log/lingua/xxx.log" size="sm" />
        )}
        {error && <div className="alert-item critical"><span className="sev" />{error}</div>}
        <div className="tiny faint">服务清单会写入 config/registry.json，可直接纳入 Git 版本管理。</div>
      </div>
    </Modal>
  )
}
