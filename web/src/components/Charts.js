import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useId } from 'react';
import { bytes } from '../lib/format';
/** Compact sparkline for table rows and KPI cards. */
export function Sparkline({ data, width = 88, height = 28, color = 'var(--accent)', fill = true, strokeWidth = 1.6, }) {
    const gid = useId().replace(/:/g, '');
    if (!data || data.length < 2) {
        return _jsx("svg", { width: width, height: height, "aria-hidden": true, children: _jsx("line", { x1: "0", y1: height / 2, x2: width, y2: height / 2, stroke: "var(--line-strong)", strokeWidth: "1", strokeDasharray: "2 4" }) });
    }
    const max = Math.max(...data, 1);
    const min = Math.min(...data, 0);
    const span = max - min || 1;
    const stepX = width / (data.length - 1);
    const pts = data.map((v, i) => {
        const x = i * stepX;
        const y = height - 2 - ((v - min) / span) * (height - 4);
        return [x, y];
    });
    const line = pts.map(([x, y], i) => `${i === 0 ? 'M' : 'L'}${x.toFixed(2)},${y.toFixed(2)}`).join(' ');
    const area = `${line} L${width},${height} L0,${height} Z`;
    return (_jsxs("svg", { width: width, height: height, "aria-hidden": true, style: { overflow: 'visible' }, children: [_jsx("defs", { children: _jsxs("linearGradient", { id: `sp-${gid}`, x1: "0", y1: "0", x2: "0", y2: "1", children: [_jsx("stop", { offset: "0%", stopColor: color, stopOpacity: "0.34" }), _jsx("stop", { offset: "100%", stopColor: color, stopOpacity: "0" })] }) }), fill && _jsx("path", { d: area, fill: `url(#sp-${gid})` }), _jsx("path", { d: line, fill: "none", stroke: color, strokeWidth: strokeWidth, strokeLinecap: "round", strokeLinejoin: "round" })] }));
}
/** Responsive area chart used on the detail/metrics views. */
export function AreaChart({ samples, metric, height = 190, color = 'var(--accent)', windowLabel, }) {
    const gid = useId().replace(/:/g, '');
    const W = 1000;
    const H = 240;
    const pad = { top: 14, right: 6, bottom: 10, left: 6 };
    const values = samples.map((s) => (metric === 'cpu' ? s.cpu : s.mem));
    const maxRaw = values.length ? Math.max(...values) : 1;
    const max = metric === 'cpu' ? Math.max(20, Math.ceil(maxRaw / 10) * 10) : Math.max(maxRaw * 1.15, 1);
    const x = (i) => pad.left + (samples.length <= 1 ? 0 : (i / (samples.length - 1)) * (W - pad.left - pad.right));
    const y = (v) => pad.top + (1 - v / max) * (H - pad.top - pad.bottom);
    let line = '';
    samples.forEach((s, i) => {
        const v = metric === 'cpu' ? s.cpu : s.mem;
        const px = x(i);
        const py = y(v);
        if (i === 0) {
            line = `M${px.toFixed(1)},${py.toFixed(1)}`;
            return;
        }
        const prevX = x(i - 1);
        const prevV = metric === 'cpu' ? samples[i - 1].cpu : samples[i - 1].mem;
        const prevY = y(prevV);
        const cx = (prevX + px) / 2;
        line += ` C${cx.toFixed(1)},${prevY.toFixed(1)} ${cx.toFixed(1)},${py.toFixed(1)} ${px.toFixed(1)},${py.toFixed(1)}`;
    });
    const area = samples.length ? `${line} L${x(samples.length - 1).toFixed(1)},${H - pad.bottom} L${pad.left},${H - pad.bottom} Z` : '';
    const ticks = [0, 0.25, 0.5, 0.75, 1];
    const firstAt = samples.length ? samples[0].t : 0;
    const lastAt = samples.length ? samples[samples.length - 1].t : 0;
    return (_jsxs("div", { children: [_jsxs("div", { style: { position: 'relative', height }, children: [_jsxs("svg", { viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: "none", style: { width: '100%', height: '100%', display: 'block' }, children: [_jsx("defs", { children: _jsxs("linearGradient", { id: `ac-${gid}`, x1: "0", y1: "0", x2: "0", y2: "1", children: [_jsx("stop", { offset: "0%", stopColor: color, stopOpacity: "0.38" }), _jsx("stop", { offset: "70%", stopColor: color, stopOpacity: "0.08" }), _jsx("stop", { offset: "100%", stopColor: color, stopOpacity: "0" })] }) }), ticks.map((t) => (_jsx("line", { x1: 0, x2: W, y1: pad.top + t * (H - pad.top - pad.bottom), y2: pad.top + t * (H - pad.top - pad.bottom), stroke: "var(--line)", strokeWidth: "1", vectorEffect: "non-scaling-stroke" }, t))), area && _jsx("path", { d: area, fill: `url(#ac-${gid})` }), line && _jsx("path", { d: line, fill: "none", stroke: color, strokeWidth: "2", vectorEffect: "non-scaling-stroke", strokeLinecap: "round" })] }), _jsx("div", { style: { position: 'absolute', top: 0, left: 0, fontSize: 10.5, color: 'var(--ink-4)' }, children: metric === 'cpu' ? `${max}%` : bytes(max) }), _jsx("div", { style: { position: 'absolute', bottom: 0, right: 0, fontSize: 10.5, color: 'var(--ink-4)' }, children: metric === 'cpu' ? '0%' : '0 B' })] }), _jsxs("div", { className: "row", style: { justifyContent: 'space-between', fontSize: 10.5, color: 'var(--ink-4)', marginTop: 4 }, children: [_jsx("span", { children: firstAt ? new Date(firstAt).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' }) : '—' }), windowLabel && _jsx("span", { className: "faint", children: windowLabel }), _jsx("span", { children: lastAt ? new Date(lastAt).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' }) : '—' })] })] }));
}
/** Circular gauge with a gradient stroke. */
export function Ring({ value, label, sub, color = 'var(--accent)', max = 100, size = 92, }) {
    const stroke = 7;
    const r = (size - stroke) / 2;
    const c = 2 * Math.PI * r;
    const ratio = Math.max(0, Math.min(1, max === 0 ? 0 : value / max));
    const gid = useId().replace(/:/g, '');
    return (_jsx("div", { className: "ring-item", children: _jsxs("div", { className: "ring-wrap", style: { width: size, height: size }, children: [_jsxs("svg", { width: size, height: size, style: { transform: 'rotate(-90deg)' }, children: [_jsx("defs", { children: _jsxs("linearGradient", { id: `rg-${gid}`, x1: "0", y1: "0", x2: "1", y2: "1", children: [_jsx("stop", { offset: "0%", stopColor: color, stopOpacity: "0.55" }), _jsx("stop", { offset: "100%", stopColor: color, stopOpacity: "1" })] }) }), _jsx("circle", { cx: size / 2, cy: size / 2, r: r, fill: "none", stroke: "var(--track)", strokeWidth: stroke }), _jsx("circle", { cx: size / 2, cy: size / 2, r: r, fill: "none", stroke: `url(#rg-${gid})`, strokeWidth: stroke, strokeLinecap: "round", strokeDasharray: `${c * ratio} ${c}`, style: { transition: 'stroke-dasharray 700ms cubic-bezier(.22,1,.36,1)' } })] }), _jsx("div", { className: "ring-center", children: _jsxs("div", { children: [_jsx("div", { className: "ring-value", children: sub ?? Math.round(value) }), _jsx("div", { className: "ring-label", children: label })] }) })] }) }));
}
