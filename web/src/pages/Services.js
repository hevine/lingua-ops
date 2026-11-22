import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useMemo, useState } from 'react';
import { api } from '../api/client';
import { useLive } from '../hooks/useLive';
import { KIND_LABEL } from '../lib/format';
import { Panel, SectionHead } from '../components/Glass';
import { ServiceTable } from '../components/ServiceTable';
import { ServiceDrawer } from '../components/ServiceDrawer';
import { Modal } from '../components/Overlay';
import { Icon } from '../components/Icons';
const KINDS = ['all', 'edge', 'backend', 'model', 'asr', 'storage', 'worker'];
const STATUSES = [
    { key: 'all', label: '全部' },
    { key: 'running', label: '运行中' },
    { key: 'degraded', label: '降级' },
    { key: 'stopped', label: '已停止' },
];
export default function Services() {
    const { services, pushToast, refresh } = useLive();
    const [kind, setKind] = useState('all');
    const [status, setStatus] = useState('all');
    const [q, setQ] = useState('');
    const [openId, setOpenId] = useState(null);
    const [creating, setCreating] = useState(false);
    const filtered = useMemo(() => {
        return services.filter((s) => {
            if (kind !== 'all' && s.kind !== kind)
                return false;
            if (status !== 'all' && s.runtime.status !== status)
                return false;
            if (q) {
                const needle = q.toLowerCase();
                const hay = `${s.id} ${s.name} ${s.group} ${s.owner} ${(s.tags ?? []).join(' ')}`.toLowerCase();
                if (!hay.includes(needle))
                    return false;
            }
            return true;
        });
    }, [services, kind, status, q]);
    return (_jsxs("div", { className: "col", style: { gap: 16 }, children: [_jsx(Panel, { tight: true, children: _jsxs("div", { className: "row", style: { gap: 10, flexWrap: 'wrap' }, children: [_jsxs("div", { className: "field", style: { width: 240 }, children: [_jsx(Icon, { name: "search", size: 14 }), _jsx("input", { placeholder: "\u641C\u7D22\u670D\u52A1\u540D / id / \u8D1F\u8D23\u4EBA", value: q, onChange: (e) => setQ(e.target.value) })] }), _jsx("div", { className: "row", style: { gap: 4 }, children: KINDS.map((k) => (_jsx("button", { className: `chip filter ${kind === k ? 'on' : ''}`, onClick: () => setKind(k), children: k === 'all' ? '全部类型' : KIND_LABEL[k] }, k))) }), _jsx("div", { className: "spacer" }), _jsx("div", { className: "row", style: { gap: 4 }, children: STATUSES.map((s) => (_jsx("button", { className: `chip filter ${status === s.key ? 'on' : ''}`, onClick: () => setStatus(s.key), children: s.label }, s.key))) }), _jsxs("button", { className: "btn primary", onClick: () => setCreating(true), children: [_jsx(Icon, { name: "plus", size: 13 }), "\u767B\u8BB0\u670D\u52A1"] })] }) }), _jsxs(Panel, { children: [_jsx(SectionHead, { title: `${filtered.length} 个服务`, sub: `共 ${services.length} 个纳管单元 · 点击行查看详情与操作`, right: _jsxs("div", { className: "row", style: { gap: 6 }, children: [_jsxs("span", { className: "chip outline", children: ["P0 ", services.filter((s) => s.tags?.includes('P0')).length] }), _jsxs("span", { className: "chip outline", children: ["\u6A21\u578B ", services.filter((s) => s.kind === 'model').length] }), _jsxs("span", { className: "chip outline", children: ["\u8BED\u97F3 ", services.filter((s) => s.kind === 'asr').length] })] }) }), _jsx(ServiceTable, { items: filtered, onOpen: setOpenId })] }), _jsx(ServiceDrawer, { serviceId: openId, onClose: () => setOpenId(null) }), _jsx(CreateServiceModal, { open: creating, onClose: () => setCreating(false), onCreated: async (name) => {
                    pushToast(`${name} 已登记`, 'success');
                    await refresh();
                } })] }));
}
function CreateServiceModal({ open, onClose, onCreated, }) {
    const [form, setForm] = useState({
        id: '', name: '', kind: 'backend', mode: 'observed', group: '业务中台',
        port: '', cwd: '', repoUrl: '', branch: 'main', owner: '', pid: '', logPath: '',
    });
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState(null);
    const submit = async () => {
        setBusy(true);
        setError(null);
        try {
            await api.createService({
                id: form.id.trim(),
                name: form.name.trim(),
                kind: form.kind,
                mode: form.mode,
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
            });
            onCreated(form.name || form.id);
            onClose();
            setForm({ ...form, id: '', name: '', port: '', cwd: '', repoUrl: '', pid: '', logPath: '' });
        }
        catch (err) {
            setError(err.message);
        }
        finally {
            setBusy(false);
        }
    };
    return (_jsx(Modal, { open: open, onClose: onClose, title: "\u767B\u8BB0\u4E00\u4E2A\u670D\u52A1", footer: _jsxs(_Fragment, { children: [_jsx("button", { className: "btn", onClick: onClose, children: "\u53D6\u6D88" }), _jsx("button", { className: "btn primary", onClick: submit, disabled: busy || !form.id || !form.name, children: busy ? '提交中…' : '写入服务清单' })] }), children: _jsxs("div", { className: "col", style: { gap: 10 }, children: [_jsxs("div", { className: "row", style: { gap: 10 }, children: [_jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u670D\u52A1 ID" }), _jsx("div", { className: "field", children: _jsx("input", { value: form.id, onChange: (e) => setForm({ ...form, id: e.target.value }), placeholder: "\u5982 grammar-v2" }) })] }), _jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u663E\u793A\u540D\u79F0" }), _jsx("div", { className: "field", children: _jsx("input", { value: form.name, onChange: (e) => setForm({ ...form, name: e.target.value }), placeholder: "\u5982 \u8BED\u6CD5\u6279\u6539 v2" }) })] })] }), _jsxs("div", { className: "row", style: { gap: 10 }, children: [_jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u7C7B\u578B" }), _jsx("select", { className: "field", value: form.kind, onChange: (e) => setForm({ ...form, kind: e.target.value }), children: ['edge', 'backend', 'model', 'asr', 'storage', 'worker'].map((k) => _jsx("option", { value: k, children: KIND_LABEL[k] }, k)) })] }), _jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u7EB3\u7BA1\u65B9\u5F0F" }), _jsxs("select", { className: "field", value: form.mode, onChange: (e) => setForm({ ...form, mode: e.target.value }), children: [_jsx("option", { value: "observed", children: "\u53EA\u89C2\u6D4B\uFF08PID / \u65E5\u5FD7\uFF09" }), _jsx("option", { value: "managed", children: "\u5E73\u53F0\u6258\u7BA1\uFF08\u542F\u52A8\u547D\u4EE4\uFF09" }), _jsx("option", { value: "demo", children: "\u6F14\u793A\u5B9E\u4F8B" })] })] })] }), _jsxs("div", { className: "row", style: { gap: 10 }, children: [_jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u7AEF\u53E3" }), _jsx("div", { className: "field", children: _jsx("input", { value: form.port, onChange: (e) => setForm({ ...form, port: e.target.value }), placeholder: "8106" }) })] }), _jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: form.mode === 'managed' ? '工作目录' : '进程 PID' }), _jsx("div", { className: "field", children: _jsx("input", { value: form.mode === 'managed' ? form.cwd : form.pid, onChange: (e) => setForm(form.mode === 'managed' ? { ...form, cwd: e.target.value } : { ...form, pid: e.target.value }), placeholder: form.mode === 'managed' ? '/Users/zhua/Projects/...' : '45231' }) })] })] }), _jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u4EE3\u7801\u4ED3\u5E93" }), _jsx("div", { className: "field", children: _jsx("input", { value: form.repoUrl, onChange: (e) => setForm({ ...form, repoUrl: e.target.value }), placeholder: "git@git.pcxx.internal:lingua/xxx.git" }) })] }), _jsxs("div", { className: "row", style: { gap: 10 }, children: [_jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u5206\u652F" }), _jsx("div", { className: "field", children: _jsx("input", { value: form.branch, onChange: (e) => setForm({ ...form, branch: e.target.value }) }) })] }), _jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u8D1F\u8D23\u4EBA" }), _jsx("div", { className: "field", children: _jsx("input", { value: form.owner, onChange: (e) => setForm({ ...form, owner: e.target.value }), placeholder: "\u4E1A\u52A1\u7814\u53D1\u7EC4" }) })] })] }), form.mode === 'observed' && (_jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u65E5\u5FD7\u6587\u4EF6\u8DEF\u5F84\uFF08\u53EF\u9009\uFF09" }), _jsx("div", { className: "field", children: _jsx("input", { value: form.logPath, onChange: (e) => setForm({ ...form, logPath: e.target.value }), placeholder: "/var/log/lingua/xxx.log" }) })] })), error && _jsxs("div", { className: "alert-item critical", children: [_jsx("span", { className: "sev" }), error] }), _jsx("div", { className: "tiny faint", children: "\u670D\u52A1\u6E05\u5355\u4F1A\u5199\u5165 config/registry.json\uFF0C\u53EF\u76F4\u63A5\u7EB3\u5165 Git \u7248\u672C\u7BA1\u7406\u3002" })] }) }));
}
