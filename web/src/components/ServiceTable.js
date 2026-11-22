import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useLive } from '../hooks/useLive';
import { bytes, KIND_COLOR, shortUptime } from '../lib/format';
import { KindChip, ModeBadge, StatusText } from './Status';
import { Sparkline } from './Charts';
import { Icon } from './Icons';
export function ServiceTable({ items, onOpen, dense = false, }) {
    const { cpuHistory, memHistory } = useLive();
    if (items.length === 0) {
        return _jsx("div", { className: "empty", children: "\u6CA1\u6709\u7B26\u5408\u6761\u4EF6\u7684\u670D\u52A1" });
    }
    return (_jsxs("div", { children: [_jsxs("div", { className: "svc-head", children: [_jsx("span", { children: "\u670D\u52A1" }), _jsx("span", { children: "\u7C7B\u578B" }), _jsx("span", { children: "\u72B6\u6001" }), _jsx("span", { children: "\u8FD0\u884C\u65F6\u957F" }), _jsx("span", { children: "CPU \u5360\u7528" }), _jsx("span", { children: "\u5185\u5B58" }), _jsx("span", {})] }), items.map((s) => {
                const rt = s.runtime;
                const memPct = Math.min(100, rt.memPercent);
                const barClass = memPct > 85 ? 'crit' : memPct > 65 ? 'warn' : '';
                return (_jsxs("div", { className: "svc-row", onClick: () => onOpen(s.id), role: "button", tabIndex: 0, onKeyDown: (e) => { if (e.key === 'Enter')
                        onOpen(s.id); }, children: [_jsxs("div", { className: "svc-name", children: [_jsx("i", { style: {
                                        width: 3, height: 26, borderRadius: 3, flex: 'none',
                                        background: KIND_COLOR[s.kind] ?? 'var(--ink-4)', opacity: 0.85,
                                    } }), _jsxs("div", { className: "col", style: { minWidth: 0 }, children: [_jsxs("div", { className: "row", style: { gap: 6 }, children: [_jsx("strong", { className: "truncate", children: s.name }), _jsx(ModeBadge, { mode: s.mode })] }), _jsxs("span", { className: "svc-id truncate", children: [s.id, s.port ? `:${s.port}` : '', " \u00B7 ", s.version] })] })] }), _jsx("div", { children: _jsx(KindChip, { kind: s.kind }) }), _jsx("div", { children: _jsx(StatusText, { status: rt.status }) }), _jsx("div", { className: "svc-cell", children: shortUptime(rt.uptimeSec) }), _jsxs("div", { className: "row", style: { gap: 8 }, children: [_jsxs("span", { className: "svc-cell", style: { width: 44, color: rt.cpu > 80 ? 'var(--crit)' : undefined }, children: [rt.cpu.toFixed(1), "%"] }), !dense && _jsx(Sparkline, { data: cpuHistory[s.id] ?? [], width: 72, height: 22, color: KIND_COLOR[s.kind] })] }), _jsxs("div", { className: "col", style: { gap: 4 }, children: [_jsx("span", { className: "svc-cell", style: { fontSize: 11.5 }, children: bytes(rt.memBytes) }), _jsx("div", { className: `bar ${barClass}`, style: { width: '100%' }, children: _jsx("i", { style: { width: `${memPct}%` } }) })] }), _jsx("div", { className: "row", style: { justifyContent: 'flex-end', gap: 2 }, children: _jsx(Icon, { name: "chevron", size: 14, style: { color: 'var(--ink-4)' } }) })] }, s.id));
            })] }));
}
