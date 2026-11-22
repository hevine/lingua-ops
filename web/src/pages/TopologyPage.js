import { jsxs as _jsxs, jsx as _jsx } from "react/jsx-runtime";
import { useMemo, useState } from 'react';
import { useLive } from '../hooks/useLive';
import { Panel, SectionHead } from '../components/Glass';
import { Topology } from '../components/Topology';
import { ServiceDrawer } from '../components/ServiceDrawer';
import { StatusDot } from '../components/Status';
import { Icon } from '../components/Icons';
export default function TopologyPage() {
    const { services } = useLive();
    const [selected, setSelected] = useState(null);
    const [openId, setOpenId] = useState(null);
    // Built from live services so node colours follow the collector tick without
    // an extra request.
    const graph = useMemo(() => ({
        nodes: services.map((s) => ({
            id: s.id, name: s.name, kind: s.kind, group: s.group, tier: s.tier,
            status: s.runtime.status, port: s.port, dependents: s.dependents.length, mode: s.mode,
        })),
        edges: services.flatMap((s) => s.dependsOn.map((d) => ({ from: s.id, to: d }))),
    }), [services]);
    const hubs = useMemo(() => [...services].sort((a, b) => b.dependents.length - a.dependents.length).slice(0, 6), [services]);
    const impact = useMemo(() => {
        if (!selected)
            return [];
        const set = new Set();
        const walk = (id) => {
            for (const s of services) {
                if (s.dependsOn.includes(id) && !set.has(s.id)) {
                    set.add(s.id);
                    walk(s.id);
                }
            }
        };
        walk(selected);
        return services.filter((s) => set.has(s.id));
    }, [selected, services]);
    const selectedSvc = services.find((s) => s.id === selected);
    const cycles = useMemo(() => detectCycles(services), [services]);
    return (_jsxs("div", { className: "col", style: { gap: 16 }, children: [_jsxs("div", { className: "grid", style: { gridTemplateColumns: '1.62fr 1fr', alignItems: 'start' }, children: [_jsxs(Panel, { children: [_jsx(SectionHead, { title: "\u670D\u52A1\u4F9D\u8D56\u62D3\u6251", sub: "\u7BAD\u5934\u6307\u5411\u88AB\u8C03\u7528\u65B9 \u00B7 \u60AC\u505C\u9AD8\u4EAE\u4E00\u8DF3\u5173\u7CFB \u00B7 \u70B9\u51FB\u67E5\u770B\u8BE6\u60C5", right: _jsxs("div", { className: "row", style: { gap: 6 }, children: [_jsxs("span", { className: "chip outline", children: [graph.nodes.length, " \u8282\u70B9"] }), _jsxs("span", { className: "chip outline", children: [graph.edges.length, " \u8FB9"] })] }) }), _jsx(Topology, { graph: graph, selected: selected, onSelect: (id) => setSelected(id), height: 556 }), _jsxs("div", { className: "row", style: { gap: 14, marginTop: 8, flexWrap: 'wrap' }, children: [_jsx(Legend, { color: "var(--k-edge)", label: "\u63A5\u5165\u5C42" }), _jsx(Legend, { color: "var(--k-backend)", label: "\u4E1A\u52A1\u670D\u52A1" }), _jsx(Legend, { color: "var(--k-asr)", label: "\u8BED\u97F3\u8BC6\u522B" }), _jsx(Legend, { color: "var(--k-model)", label: "\u6A21\u578B\u63A8\u7406" }), _jsx(Legend, { color: "var(--k-worker)", label: "\u5F02\u6B65\u4EFB\u52A1" }), _jsx(Legend, { color: "var(--k-storage)", label: "\u6570\u636E\u4E0E\u4E2D\u95F4\u4EF6" })] })] }), _jsxs("div", { className: "col", style: { gap: 16 }, children: [_jsxs(Panel, { children: [_jsx(SectionHead, { title: "\u9009\u4E2D\u8282\u70B9", sub: "\u70B9\u51FB\u62D3\u6251\u4E2D\u7684\u670D\u52A1" }), !selectedSvc ? (_jsx("div", { className: "empty", children: "\u5728\u4E0A\u65B9\u62D3\u6251\u4E2D\u9009\u62E9\u4E00\u4E2A\u670D\u52A1" })) : (_jsxs("div", { className: "col", style: { gap: 12 }, children: [_jsxs("div", { className: "row", style: { gap: 8 }, children: [_jsx(StatusDot, { status: selectedSvc.runtime.status }), _jsx("strong", { style: { fontSize: 14 }, children: selectedSvc.name }), _jsx("span", { className: "mono tiny faint", children: selectedSvc.id })] }), _jsx("div", { className: "tiny muted", children: selectedSvc.description }), _jsxs("dl", { className: "kv", children: [_jsx("dt", { children: "\u5C42\u7EA7" }), _jsxs("dd", { children: ["L", selectedSvc.tier, " \u00B7 ", selectedSvc.group] }), _jsx("dt", { children: "\u4F9D\u8D56" }), _jsx("dd", { children: selectedSvc.dependsOn.length ? selectedSvc.dependsOn.join('、') : '无' }), _jsx("dt", { children: "\u8C03\u7528\u65B9" }), _jsx("dd", { children: selectedSvc.dependents.length ? selectedSvc.dependents.join('、') : '无' }), _jsx("dt", { children: "\u9879\u76EE\u76EE\u5F55" }), _jsx("dd", { className: "mono", style: { fontSize: 11 }, children: selectedSvc.cwd })] }), _jsxs("div", { className: `alert-item ${impact.length > 2 ? 'critical' : impact.length > 0 ? 'warning' : 'info'}`, children: [_jsx("span", { className: "sev" }), _jsxs("div", { children: [_jsxs("div", { style: { fontSize: 12.5, fontWeight: 600 }, children: ["\u6545\u969C\u5F71\u54CD\u9762\uFF1A", impact.length, " \u4E2A\u4E0B\u6E38\u670D\u52A1"] }), _jsx("div", { className: "tiny muted", style: { marginTop: 2 }, children: impact.length === 0 ? '该服务是叶子依赖，故障不会级联。' : impact.map((s) => s.name).join('、') })] })] }), _jsxs("button", { className: "btn", onClick: () => setOpenId(selectedSvc.id), children: [_jsx(Icon, { name: "arrow", size: 13 }), "\u6253\u5F00\u670D\u52A1\u8BE6\u60C5"] })] }))] }), _jsxs(Panel, { children: [_jsx(SectionHead, { title: "\u5173\u952E\u67A2\u7EBD", sub: "\u88AB\u6700\u591A\u670D\u52A1\u4F9D\u8D56" }), _jsx("div", { className: "col", style: { gap: 4 }, children: hubs.map((s) => (_jsxs("button", { className: "row", onClick: () => setSelected(s.id), style: {
                                                gap: 8, padding: '7px 10px', borderRadius: 11, border: '1px solid transparent',
                                                background: selected === s.id ? 'var(--glass-hi)' : 'transparent', textAlign: 'left',
                                            }, children: [_jsx(StatusDot, { status: s.runtime.status }), _jsx("span", { style: { fontSize: 12.5 }, children: s.name }), _jsx("span", { className: "mono tiny faint", children: s.id }), _jsx("div", { className: "spacer" }), _jsxs("span", { className: "chip", style: { height: 19 }, children: [s.dependents.length, " \u4F9D\u8D56"] })] }, s.id))) })] }), _jsxs(Panel, { children: [_jsx(SectionHead, { title: "\u4F9D\u8D56\u5065\u5EB7" }), _jsxs("div", { className: "col", style: { gap: 8 }, children: [_jsxs("div", { className: "row", style: { justifyContent: 'space-between' }, children: [_jsx("span", { className: "tiny muted", children: "\u5FAA\u73AF\u4F9D\u8D56" }), _jsx("span", { className: "chip", style: { color: cycles.length ? 'var(--crit)' : 'var(--ok)' }, children: cycles.length ? `${cycles.length} 处` : '未发现' })] }), _jsxs("div", { className: "row", style: { justifyContent: 'space-between' }, children: [_jsx("span", { className: "tiny muted", children: "\u53F6\u5B50\u4F9D\u8D56\uFF08\u65E0\u4E0A\u6E38\uFF09" }), _jsxs("span", { className: "chip", children: [services.filter((s) => s.dependsOn.length === 0).length, " \u4E2A"] })] }), _jsxs("div", { className: "row", style: { justifyContent: 'space-between' }, children: [_jsx("span", { className: "tiny muted", children: "\u5165\u53E3\u670D\u52A1\uFF08\u65E0\u8C03\u7528\u65B9\uFF09" }), _jsxs("span", { className: "chip", children: [services.filter((s) => s.dependents.length === 0).length, " \u4E2A"] })] })] })] })] })] }), _jsx(ServiceDrawer, { serviceId: openId, onClose: () => setOpenId(null) })] }));
}
function Legend({ color, label }) {
    return (_jsxs("span", { className: "tiny muted row", style: { gap: 5 }, children: [_jsx("i", { style: { width: 8, height: 8, borderRadius: 3, background: color } }), label] }));
}
function detectCycles(services) {
    const state = new Map();
    const found = [];
    const visit = (id, path) => {
        const s = state.get(id) ?? 0;
        if (s === 1) {
            found.push([...path, id]);
            return;
        }
        if (s === 2)
            return;
        state.set(id, 1);
        const node = services.find((x) => x.id === id);
        for (const dep of node?.dependsOn ?? [])
            visit(dep, [...path, id]);
        state.set(id, 2);
    };
    for (const s of services)
        visit(s.id, []);
    return found;
}
