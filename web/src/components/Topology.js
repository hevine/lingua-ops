import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useMemo, useState } from 'react';
import { KIND_COLOR, KIND_LABEL, STATUS_LABEL } from '../lib/format';
const NODE_W = 176;
const NODE_H = 56;
const GAP_X = 22;
const ROW_GAP = 66;
const PAD = 28;
export function Topology({ graph, selected, onSelect, height, }) {
    const [hover, setHover] = useState(null);
    const [tip, setTip] = useState(null);
    const { nodes, edges, width, canvasHeight } = useMemo(() => {
        if (!graph || graph.nodes.length === 0) {
            return { nodes: [], edges: [], width: 900, canvasHeight: 400 };
        }
        const tiers = new Map();
        for (const n of graph.nodes) {
            const list = tiers.get(n.tier) ?? [];
            list.push(n);
            tiers.set(n.tier, list);
        }
        const tierKeys = [...tiers.keys()].sort((a, b) => a - b);
        const maxCount = Math.max(...[...tiers.values()].map((l) => l.length));
        const width = Math.max(760, maxCount * (NODE_W + GAP_X) - GAP_X + PAD * 2);
        const canvasHeight = tierKeys.length * (NODE_H + ROW_GAP) - ROW_GAP + PAD * 2;
        const placed = [];
        tierKeys.forEach((tier, row) => {
            const list = (tiers.get(tier) ?? []).slice().sort((a, b) => a.group.localeCompare(b.group) || a.id.localeCompare(b.id));
            const totalW = list.length * NODE_W + (list.length - 1) * GAP_X;
            const startX = (width - totalW) / 2;
            list.forEach((n, i) => {
                placed.push({ ...n, x: startX + i * (NODE_W + GAP_X), y: PAD + row * (NODE_H + ROW_GAP) });
            });
        });
        return { nodes: placed, edges: graph.edges, width, canvasHeight };
    }, [graph]);
    const byId = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
    const active = hover ?? selected ?? null;
    const related = useMemo(() => {
        if (!active)
            return null;
        const set = new Set([active]);
        for (const e of edges) {
            if (e.from === active)
                set.add(e.to);
            if (e.to === active)
                set.add(e.from);
        }
        return set;
    }, [active, edges]);
    const activeEdges = useMemo(() => {
        if (!active)
            return null;
        return new Set(edges.filter((e) => e.from === active || e.to === active).map((e) => `${e.from}->${e.to}`));
    }, [active, edges]);
    const hovered = hover ? byId.get(hover) : null;
    return (_jsxs("div", { className: "topo-wrap", style: { height }, onMouseMove: (e) => {
            const rect = e.currentTarget.getBoundingClientRect();
            setTip({ x: e.clientX - rect.left, y: e.clientY - rect.top });
        }, children: [_jsxs("svg", { className: `topo-svg ${active ? 'focused' : ''}`, viewBox: `0 0 ${width} ${canvasHeight}`, style: { maxHeight: height }, onMouseLeave: () => { setHover(null); setTip(null); }, children: [_jsxs("defs", { children: [_jsx("marker", { id: "arrow", viewBox: "0 0 8 8", refX: "6", refY: "4", markerWidth: "6", markerHeight: "6", orient: "auto-start-reverse", children: _jsx("path", { d: "M0,0 L7,4 L0,8 z", fill: "var(--ink-4)" }) }), _jsxs("linearGradient", { id: "edge-grad", x1: "0", y1: "0", x2: "0", y2: "1", children: [_jsx("stop", { offset: "0%", stopColor: "var(--accent)", stopOpacity: "0.55" }), _jsx("stop", { offset: "100%", stopColor: "var(--accent)", stopOpacity: "0.18" })] })] }), edges.map((e) => {
                        const from = byId.get(e.from);
                        const to = byId.get(e.to);
                        if (!from || !to)
                            return null;
                        const x1 = from.x + NODE_W / 2;
                        const y1 = from.y + NODE_H;
                        const x2 = to.x + NODE_W / 2;
                        const y2 = to.y;
                        const mid = (y1 + y2) / 2;
                        const key = `${e.from}->${e.to}`;
                        const isActive = activeEdges ? activeEdges.has(key) : false;
                        return (_jsx("path", { className: `topo-edge ${isActive ? 'related' : ''}`, d: `M${x1},${y1} C${x1},${mid} ${x2},${mid} ${x2},${y2 - 6}`, fill: "none", stroke: isActive ? 'var(--accent)' : 'url(#edge-grad)', strokeWidth: isActive ? 1.9 : 1.2, markerEnd: "url(#arrow)" }, key));
                    }), nodes.map((n) => {
                        const isRelated = related ? related.has(n.id) : true;
                        return (_jsxs("g", { className: `topo-node ${isRelated ? 'related' : ''}`, transform: `translate(${n.x},${n.y})`, onMouseEnter: () => setHover(n.id), onClick: () => onSelect?.(n.id), children: [_jsx("rect", { className: "node-bg", width: NODE_W, height: NODE_H, rx: 16, fill: selected === n.id ? 'var(--glass-hi)' : 'var(--glass-mid)', stroke: selected === n.id ? 'var(--accent)' : 'var(--edge-soft)', strokeWidth: selected === n.id ? 1.6 : 1 }), _jsx("rect", { width: 4, height: NODE_H - 18, x: 0, y: 9, rx: 2, fill: KIND_COLOR[n.kind] ?? 'var(--ink-4)', opacity: 0.9 }), _jsx("circle", { cx: 20, cy: 20, r: 3.6, fill: statusColor(n.status) }), _jsx("text", { x: 31, y: 24, fontSize: 12, fontWeight: 600, fill: "var(--ink)", style: { letterSpacing: '-0.02em' }, children: n.name.length > 11 ? `${n.name.slice(0, 11)}…` : n.name }), _jsxs("text", { x: 20, y: 42, fontSize: 9.5, fill: "var(--ink-4)", fontFamily: "var(--font-mono)", children: [n.id, n.port ? `:${n.port}` : ''] }), _jsx("text", { x: NODE_W - 12, y: 24, fontSize: 9.5, textAnchor: "end", fill: "var(--ink-3)", children: KIND_LABEL[n.kind] }), _jsx("text", { x: NODE_W - 12, y: 42, fontSize: 9.5, textAnchor: "end", fill: "var(--ink-4)", children: n.dependents > 0 ? `${n.dependents} 个调用方` : '无上游' })] }, n.id));
                    })] }), hovered && tip && (_jsxs("div", { className: "topo-tip", style: { left: tip.x + 14, top: tip.y + 10 }, children: [_jsx("div", { style: { fontWeight: 620 }, children: hovered.name }), _jsx("div", { className: "tiny faint mono", children: hovered.id }), _jsxs("div", { className: "tiny", style: { marginTop: 6 }, children: ["\u72B6\u6001\uFF1A", STATUS_LABEL[hovered.status] ?? hovered.status, " \u00B7 \u5C42\u7EA7 L", hovered.tier] }), _jsx("div", { className: "tiny muted", children: hovered.group })] }))] }));
}
function statusColor(status) {
    switch (status) {
        case 'running': return 'var(--ok)';
        case 'degraded': return 'var(--warn)';
        case 'crashed': return 'var(--crit)';
        case 'starting':
        case 'stopping': return 'var(--accent)';
        default: return 'var(--idle)';
    }
}
