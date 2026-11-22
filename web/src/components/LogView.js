import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { clock } from '../lib/format';
const SOURCE_LABEL = {
    file: '日志文件',
    captured: '平台捕获',
    synthetic: '演示流',
    empty: '无数据',
};
export function SourceBadge({ source }) {
    const label = SOURCE_LABEL[source] ?? source;
    return (_jsx("span", { className: "chip outline", style: { height: 20 }, children: label }));
}
export function LogView({ lines, height = 340, showDate = false }) {
    if (lines.length === 0) {
        return _jsx("div", { className: "empty", children: "\u8BE5\u65F6\u95F4\u8303\u56F4\u5185\u6CA1\u6709\u65E5\u5FD7" });
    }
    return (_jsx("div", { className: "logs", style: { maxHeight: height, overflow: 'auto' }, children: lines.map((l, i) => (_jsxs("div", { className: "log-line", children: [_jsx("span", { className: "log-time", children: formatTime(l.at, showDate) }), _jsx("span", { className: `log-lvl ${l.level}`, children: l.level }), _jsx("span", { className: "log-msg", children: l.message })] }, `${l.at}-${i}`))) }));
}
function formatTime(iso, withDate) {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime()))
        return '--:--:--';
    if (withDate) {
        return `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')} ${clock(d)}`;
    }
    return clock(d);
}
