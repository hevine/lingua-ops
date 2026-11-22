import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from '../api/client';
import { useLive } from '../hooks/useLive';
import { dateTime, relative } from '../lib/format';
import { Panel } from '../components/Glass';
import { Pipeline } from '../components/Pipeline';
import { Modal } from '../components/Overlay';
import { Icon } from '../components/Icons';
const STATUS = {
    queued: { label: '排队中', color: 'var(--ink-3)' },
    running: { label: '发布中', color: 'var(--accent)' },
    succeeded: { label: '发布成功', color: 'var(--ok)' },
    failed: { label: '发布失败', color: 'var(--crit)' },
    rolled_back: { label: '已回滚', color: 'var(--warn)' },
};
export default function Releases() {
    const { services, liveReleases, pushToast } = useLive();
    const [releases, setReleases] = useState([]);
    const [creating, setCreating] = useState(false);
    const [expanded, setExpanded] = useState(null);
    const load = useCallback(async () => {
        try {
            const res = await api.releases(40);
            setReleases(res.releases);
        }
        catch (err) {
            pushToast(err.message, 'error');
        }
    }, [pushToast]);
    useEffect(() => { void load(); }, [load]);
    const merged = useMemo(() => {
        const list = releases.map((r) => liveReleases[r.id] ?? r);
        const extras = Object.values(liveReleases).filter((r) => !releases.some((x) => x.id === r.id));
        return [...extras, ...list].sort((a, b) => +new Date(b.startedAt) - +new Date(a.startedAt));
    }, [releases, liveReleases]);
    const rollback = async (id) => {
        try {
            const r = await api.rollback(id);
            setReleases((prev) => prev.map((x) => (x.id === r.id ? r : x)));
            pushToast('回滚指令已执行', 'success');
        }
        catch (err) {
            pushToast(err.message, 'error');
        }
    };
    const stats = useMemo(() => ({
        total: merged.length,
        ok: merged.filter((r) => r.status === 'succeeded').length,
        active: merged.filter((r) => r.status === 'running' || r.status === 'queued').length,
        failed: merged.filter((r) => r.status === 'rolled_back' || r.status === 'failed').length,
    }), [merged]);
    return (_jsxs("div", { className: "col", style: { gap: 16 }, children: [_jsx(Panel, { tight: true, children: _jsxs("div", { className: "row", style: { gap: 18 }, children: [_jsx(Stat, { label: "\u53D1\u5E03\u8BB0\u5F55", value: stats.total }), _jsx(Stat, { label: "\u6210\u529F", value: stats.ok, color: "var(--ok)" }), _jsx(Stat, { label: "\u8FDB\u884C\u4E2D", value: stats.active, color: "var(--accent)" }), _jsx(Stat, { label: "\u5931\u8D25/\u56DE\u6EDA", value: stats.failed, color: "var(--warn)" }), _jsx("div", { className: "spacer" }), _jsxs("button", { className: "btn", onClick: () => { void load(); }, children: [_jsx(Icon, { name: "refresh", size: 13 }), "\u5237\u65B0"] }), _jsxs("button", { className: "btn primary", onClick: () => setCreating(true), children: [_jsx(Icon, { name: "plus", size: 13 }), "\u53D1\u8D77\u53D1\u5E03"] })] }) }), merged.length === 0 && _jsx(Panel, { children: _jsx("div", { className: "empty", children: "\u8FD8\u6CA1\u6709\u53D1\u5E03\u8BB0\u5F55" }) }), merged.map((r) => {
                const st = STATUS[r.status] ?? { label: r.status, color: 'var(--ink-3)' };
                const isOpen = expanded === r.id;
                return (_jsxs(Panel, { lift: true, children: [_jsxs("div", { className: "row", style: { gap: 10 }, children: [_jsx("div", { style: { width: 36, height: 36, borderRadius: 12, display: 'grid', placeItems: 'center', background: 'var(--glass-lo)', color: st.color }, children: _jsx(Icon, { name: "releases", size: 17 }) }), _jsxs("div", { className: "col", style: { gap: 2 }, children: [_jsxs("div", { className: "row", style: { gap: 8 }, children: [_jsx("strong", { style: { fontSize: 13.5 }, children: r.serviceName }), _jsx("span", { className: "chip outline", style: { height: 18 }, children: r.env }), _jsx("span", { className: "mono", style: { fontSize: 12 }, children: r.version }), r.prevVersion && _jsxs("span", { className: "tiny faint mono", children: ["\u2190 ", r.prevVersion] })] }), _jsxs("div", { className: "tiny muted", children: [r.id, " \u00B7 ", r.commit, " \u00B7 ", r.author, " \u00B7 ", dateTime(r.startedAt), "\uFF08", relative(r.startedAt), "\uFF09"] })] }), _jsx("div", { className: "spacer" }), _jsx("span", { style: { fontSize: 12, fontWeight: 600, color: st.color }, children: st.label }), r.status === 'succeeded' && (_jsx("button", { className: "btn sm", onClick: () => rollback(r.id), children: "\u56DE\u6EDA" })), _jsx("button", { className: "btn sm ghost", onClick: () => setExpanded(isOpen ? null : r.id), children: isOpen ? '收起' : '步骤' })] }), _jsx("div", { style: { marginTop: 14 }, children: _jsx(Pipeline, { steps: r.steps }) }), isOpen && (_jsxs("div", { className: "col", style: { gap: 6, marginTop: 14 }, children: [r.steps.map((s) => (_jsxs("div", { className: "row", style: { gap: 10, padding: '7px 10px', borderRadius: 10, background: 'var(--glass-lo)' }, children: [_jsx("span", { className: `dot ${s.status === 'success' ? 'running' : s.status === 'failed' ? 'crashed' : s.status === 'running' ? 'starting' : 'stopped'}` }), _jsx("span", { style: { width: 88, fontSize: 12 }, children: s.label }), _jsx("span", { className: "tiny muted", style: { flex: 1 }, children: s.detail ?? '—' }), _jsx("span", { className: "tiny faint mono", children: s.durationMs ? `${(s.durationMs / 1000).toFixed(1)}s` : '—' })] }, s.key))), r.note && _jsxs("div", { className: "tiny muted", style: { marginTop: 4 }, children: ["\u53D8\u66F4\u8BF4\u660E\uFF1A", r.note] })] }))] }, r.id));
            }), _jsx(CreateReleaseModal, { open: creating, onClose: () => setCreating(false), services: services, onCreated: (r) => {
                    setReleases((prev) => [r, ...prev]);
                    pushToast(`发布已入队：${r.serviceName} ${r.version}`, 'success');
                } })] }));
}
function Stat({ label, value, color }) {
    return (_jsxs("div", { className: "col", style: { gap: 1 }, children: [_jsx("span", { className: "tiny muted", children: label }), _jsx("span", { className: "num", style: { fontSize: 19, fontWeight: 650, color }, children: value })] }));
}
function CreateReleaseModal({ open, onClose, services, onCreated, }) {
    const [serviceId, setServiceId] = useState('');
    const [version, setVersion] = useState('');
    const [env, setEnv] = useState('prod');
    const [author, setAuthor] = useState('架构师');
    const [note, setNote] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState(null);
    const current = services.find((s) => s.id === serviceId);
    const submit = async () => {
        setBusy(true);
        setError(null);
        try {
            const r = await api.createRelease({ serviceId, version, env, author, note });
            onCreated(r);
            onClose();
            setVersion('');
            setNote('');
        }
        catch (err) {
            setError(err.message);
        }
        finally {
            setBusy(false);
        }
    };
    return (_jsx(Modal, { open: open, onClose: onClose, title: "\u53D1\u8D77\u4E00\u6B21\u53D1\u5E03", footer: _jsxs(_Fragment, { children: [_jsx("button", { className: "btn", onClick: onClose, children: "\u53D6\u6D88" }), _jsx("button", { className: "btn primary", onClick: submit, disabled: busy || !serviceId || !version, children: busy ? '提交中…' : '进入发布流水' })] }), children: _jsxs("div", { className: "col", style: { gap: 12 }, children: [_jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u76EE\u6807\u670D\u52A1" }), _jsxs("select", { className: "field", value: serviceId, onChange: (e) => setServiceId(e.target.value), children: [_jsx("option", { value: "", children: "\u9009\u62E9\u670D\u52A1" }), services.map((s) => (_jsxs("option", { value: s.id, children: [s.name, "\uFF08\u5F53\u524D ", s.version, "\uFF09"] }, s.id)))] })] }), _jsxs("div", { className: "row", style: { gap: 10 }, children: [_jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u76EE\u6807\u7248\u672C" }), _jsx("div", { className: "field", children: _jsx("input", { value: version, onChange: (e) => setVersion(e.target.value), placeholder: "v3.8.3" }) })] }), _jsxs("div", { style: { flex: 1 }, children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u73AF\u5883" }), _jsxs("select", { className: "field", value: env, onChange: (e) => setEnv(e.target.value), children: [_jsx("option", { value: "dev", children: "dev" }), _jsx("option", { value: "staging", children: "staging" }), _jsx("option", { value: "prod", children: "prod" })] })] })] }), _jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u53D1\u5E03\u4EBA" }), _jsx("div", { className: "field", children: _jsx("input", { value: author, onChange: (e) => setAuthor(e.target.value) }) })] }), _jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 5 }, children: "\u53D8\u66F4\u8BF4\u660E" }), _jsx("div", { className: "field", children: _jsx("input", { value: note, onChange: (e) => setNote(e.target.value), placeholder: "\u672C\u6B21\u6539\u52A8\u8981\u70B9" }) })] }), current && (_jsx("div", { className: "tiny muted", children: "\u6D41\u6C34\u7EBF\uFF1A\u6784\u5EFA\u955C\u50CF \u2192 \u5355\u5143\u6D4B\u8BD5 \u2192 \u7070\u5EA6 10% \u2192 \u5168\u91CF\u53D1\u5E03 \u2192 \u5065\u5EB7\u6821\u9A8C\u3002\u6258\u7BA1\u670D\u52A1\u5728\u5168\u91CF\u53D1\u5E03\u540E\u4F1A\u771F\u5B9E\u91CD\u542F\u8FDB\u7A0B\u3002" })), error && _jsxs("div", { className: "alert-item critical", children: [_jsx("span", { className: "sev" }), error] })] }) }));
}
