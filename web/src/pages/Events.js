import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useMemo, useState } from 'react';
import { useLive } from '../hooks/useLive';
import { relative, severityLabel, SEVERITY_COLOR } from '../lib/format';
import { Panel, SectionHead } from '../components/Glass';
import { Icon } from '../components/Icons';
import { ServiceDrawer } from '../components/ServiceDrawer';
const FILTERS = [
    { key: 'all', label: '全部' },
    { key: 'critical', label: '严重' },
    { key: 'warning', label: '警告' },
    { key: 'info', label: '提示' },
];
export default function Events() {
    const { events, overview } = useLive();
    const [filter, setFilter] = useState('all');
    const [openId, setOpenId] = useState(null);
    const alerts = overview?.alerts ?? [];
    const filtered = events.filter((e) => filter === 'all' || e.severity === filter);
    const grouped = useMemo(() => {
        const map = new Map();
        for (const e of filtered) {
            const d = new Date(e.at);
            const key = `${d.getMonth() + 1} 月 ${d.getDate()} 日`;
            const list = map.get(key) ?? [];
            list.push(e);
            map.set(key, list);
        }
        return [...map.entries()];
    }, [filtered]);
    return (_jsxs("div", { className: "grid", style: { gridTemplateColumns: '1fr 340px', alignItems: 'start', gap: 16 }, children: [_jsxs(Panel, { children: [_jsx(SectionHead, { title: "\u4E8B\u4EF6\u65F6\u95F4\u7EBF", sub: `${filtered.length} 条记录`, right: _jsx("div", { className: "row", style: { gap: 4 }, children: FILTERS.map((f) => (_jsx("button", { className: `chip filter ${filter === f.key ? 'on' : ''}`, onClick: () => setFilter(f.key), children: f.label }, f.key))) }) }), grouped.length === 0 && _jsx("div", { className: "empty", children: "\u6CA1\u6709\u7B26\u5408\u6761\u4EF6\u7684\u4E8B\u4EF6" }), grouped.map(([day, list]) => (_jsxs("div", { style: { marginBottom: 18 }, children: [_jsx("div", { className: "label", style: { marginBottom: 8 }, children: day }), _jsx("div", { className: "col", style: { gap: 2 }, children: list.map((e) => (_jsxs("div", { className: "row", style: { gap: 10, padding: '9px 10px', borderRadius: 12, cursor: e.serviceId ? 'pointer' : 'default' }, onClick: () => e.serviceId && setOpenId(e.serviceId), onMouseEnter: (ev) => { ev.currentTarget.style.background = 'var(--hover-lift)'; }, onMouseLeave: (ev) => { ev.currentTarget.style.background = 'transparent'; }, children: [_jsx("span", { style: { width: 3, height: 26, borderRadius: 3, background: SEVERITY_COLOR[e.severity] ?? 'var(--ink-4)' } }), _jsxs("div", { className: "col", style: { gap: 1, minWidth: 0, flex: 1 }, children: [_jsx("span", { style: { fontSize: 12.5 }, children: e.message }), _jsxs("span", { className: "tiny faint", children: [e.serviceName ?? '平台', " \u00B7 ", e.type] })] }), _jsx("span", { className: "tiny faint", style: { whiteSpace: 'nowrap' }, children: relative(e.at) })] }, e.id))) })] }, day)))] }), _jsxs("div", { className: "col", style: { gap: 16 }, children: [_jsxs(Panel, { children: [_jsx(SectionHead, { title: "\u6D3B\u8DC3\u544A\u8B66", sub: `${alerts.length} 条` }), alerts.length === 0 ? (_jsxs("div", { className: "col", style: { alignItems: 'center', gap: 8, padding: '20px 0' }, children: [_jsx("div", { style: { width: 34, height: 34, borderRadius: 12, background: 'color-mix(in srgb, var(--ok) 14%, transparent)', display: 'grid', placeItems: 'center', color: 'var(--ok)' }, children: _jsx(Icon, { name: "check", size: 16 }) }), _jsx("span", { className: "tiny muted", children: "\u5F53\u524D\u6CA1\u6709\u6D3B\u8DC3\u544A\u8B66" })] })) : (alerts.map((a) => (_jsxs("div", { className: `alert-item ${a.severity}`, style: { cursor: 'pointer' }, onClick: () => setOpenId(a.serviceId), children: [_jsx("span", { className: "sev" }), _jsxs("div", { style: { minWidth: 0 }, children: [_jsxs("div", { className: "row", style: { gap: 6 }, children: [_jsx("strong", { style: { fontSize: 12.5 }, children: a.title }), _jsx("div", { className: "spacer" }), _jsx("span", { className: "tiny faint", children: severityLabel(a.severity) })] }), _jsxs("div", { className: "tiny muted", style: { marginTop: 1 }, children: [a.serviceName, " \u00B7 ", a.detail] })] })] }, a.id))))] }), _jsxs(Panel, { children: [_jsx(SectionHead, { title: "\u5F02\u5E38\u89C4\u5219", sub: "\u91C7\u96C6\u5668\u6BCF\u8F6E\u8BC4\u4F30" }), _jsxs("div", { className: "col", style: { gap: 8, fontSize: 12 }, children: [_jsx(Rule, { label: "\u5065\u5EB7\u68C0\u67E5\u5931\u8D25", detail: "HTTP \u63A2\u9488 1.5s \u8D85\u65F6\u6216\u8FD4\u56DE \u2265400" }), _jsx(Rule, { label: "CPU \u6301\u7EED\u9AD8\u4F4D", detail: "\u8FDE\u7EED 2 \u6B21\u91C7\u6837 \u2265 85%" }), _jsx(Rule, { label: "\u5185\u5B58\u63A5\u8FD1\u4E0A\u9650", detail: "\u914D\u989D\u5360\u7528 \u2265 88%" }), _jsx(Rule, { label: "\u4F9D\u8D56\u670D\u52A1\u4E0D\u53EF\u7528", detail: "\u4E0A\u6E38\u72B6\u6001\u4E3A stopped / crashed" }), _jsx(Rule, { label: "\u5F02\u5E38\u91CD\u542F\u504F\u9AD8", detail: "\u7D2F\u8BA1\u5F02\u5E38\u9000\u51FA \u2265 3 \u6B21" }), _jsx(Rule, { label: "\u8FDB\u7A0B\u5F02\u5E38\u9000\u51FA", detail: "\u6258\u7BA1\u8FDB\u7A0B\u975E\u9884\u671F\u7ED3\u675F" })] })] })] }), _jsx(ServiceDrawer, { serviceId: openId, onClose: () => setOpenId(null) })] }));
}
function Rule({ label, detail }) {
    return (_jsxs("div", { className: "row", style: { gap: 8, alignItems: 'flex-start' }, children: [_jsx("span", { className: "dot degraded", style: { marginTop: 6 } }), _jsxs("div", { children: [_jsx("div", { style: { fontWeight: 550 }, children: label }), _jsx("div", { className: "tiny faint", children: detail })] })] }));
}
