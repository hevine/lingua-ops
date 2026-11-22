import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { KIND_COLOR, KIND_LABEL, STATUS_LABEL } from '../lib/format';
export function StatusDot({ status, title }) {
    return _jsx("span", { className: `dot ${status}`, title: title ?? STATUS_LABEL[status] ?? status });
}
export function KindChip({ kind }) {
    return (_jsxs("span", { className: "chip", children: [_jsx("i", { className: "kdot", style: { background: KIND_COLOR[kind] ?? 'var(--ink-4)' } }), KIND_LABEL[kind] ?? kind] }));
}
export function StatusText({ status }) {
    const color = status === 'running' ? 'var(--ok)'
        : status === 'degraded' ? 'var(--warn)'
            : status === 'crashed' ? 'var(--crit)'
                : status === 'starting' || status === 'stopping' ? 'var(--accent)'
                    : 'var(--ink-3)';
    return (_jsxs("span", { className: "row", style: { gap: 6, fontSize: 12 }, children: [_jsx(StatusDot, { status: status }), _jsx("span", { style: { color }, children: STATUS_LABEL[status] ?? status })] }));
}
export function ModeBadge({ mode }) {
    if (mode === 'demo')
        return _jsx("span", { className: "badge-demo", children: "\u6F14\u793A" });
    if (mode === 'observed')
        return _jsx("span", { className: "chip outline", style: { height: 18 }, children: "\u4EC5\u89C2\u6D4B" });
    return _jsx("span", { className: "chip outline", style: { height: 18 }, children: "\u6258\u7BA1" });
}
export function SeverityBar({ severity }) {
    return _jsx("span", { className: `sev ${severity}`, style: { width: 3, alignSelf: 'stretch', borderRadius: 3 } });
}
