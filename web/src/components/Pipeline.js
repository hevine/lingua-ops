import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { Icon } from './Icons';
export function Pipeline({ steps, compact = false }) {
    return (_jsx("div", { className: "pipeline", style: compact ? { gap: 0 } : undefined, children: steps.map((s, i) => (_jsxs("div", { className: `stage ${s.status}`, title: s.detail, children: [_jsx("span", { className: "stage-line" }), _jsx("div", { className: "stage-dot", style: compact ? { width: 21, height: 21, borderRadius: 8 } : undefined, children: s.status === 'success' ? _jsx(Icon, { name: "check", size: 12 })
                        : s.status === 'failed' ? _jsx(Icon, { name: "close", size: 11 })
                            : s.status === 'running' ? _jsx("span", { style: { width: 7, height: 7, borderRadius: 4, background: 'currentColor' } })
                                : _jsx("span", { style: { fontSize: 9 }, children: i + 1 }) }), _jsx("div", { className: "stage-label", style: compact ? { fontSize: 9.5, maxWidth: 76 } : undefined, children: s.label })] }, s.key))) }));
}
