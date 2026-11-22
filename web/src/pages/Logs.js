import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { api } from '../api/client';
import { useLive } from '../hooks/useLive';
import { dayKey } from '../lib/format';
import { Panel, SectionHead } from '../components/Glass';
import { LogView, SourceBadge } from '../components/LogView';
import { StatusDot } from '../components/Status';
import { Icon } from '../components/Icons';
const LEVELS = ['', 'ERROR', 'WARN', 'INFO', 'DEBUG'];
export default function Logs() {
    const { services, pushToast } = useLive();
    const [params, setParams] = useSearchParams();
    const initial = params.get('svc') ?? services[0]?.id ?? '';
    const [svcId, setSvcId] = useState(initial);
    const [date, setDate] = useState(dayKey());
    const [level, setLevel] = useState('');
    const [q, setQ] = useState('');
    const [auto, setAuto] = useState(true);
    const [lines, setLines] = useState([]);
    const [source, setSource] = useState('synthetic');
    const [busy, setBusy] = useState(false);
    useEffect(() => {
        if (!svcId && services.length > 0)
            setSvcId(services[0].id);
    }, [services, svcId]);
    useEffect(() => {
        if (svcId)
            setParams({ svc: svcId }, { replace: true });
    }, [svcId, setParams]);
    const load = useCallback(async () => {
        if (!svcId)
            return;
        setBusy(true);
        try {
            const res = await api.logs(svcId, { date, level: level || undefined, q: q || undefined, limit: 400 });
            setLines(res.lines);
            setSource(res.source);
        }
        catch (err) {
            pushToast(err.message, 'error');
        }
        finally {
            setBusy(false);
        }
    }, [svcId, date, level, q, pushToast]);
    useEffect(() => { void load(); }, [load]);
    useEffect(() => {
        if (!auto)
            return;
        const timer = window.setInterval(() => { void load(); }, 6000);
        return () => window.clearInterval(timer);
    }, [auto, load]);
    const selected = useMemo(() => services.find((s) => s.id === svcId), [services, svcId]);
    const counts = useMemo(() => {
        const acc = { ERROR: 0, WARN: 0, INFO: 0, DEBUG: 0 };
        for (const l of lines)
            acc[l.level] = (acc[l.level] ?? 0) + 1;
        return acc;
    }, [lines]);
    return (_jsxs("div", { className: "grid", style: { gridTemplateColumns: '244px 1fr', alignItems: 'start', gap: 16 }, children: [_jsxs(Panel, { tight: true, style: { position: 'sticky', top: 16 }, children: [_jsx("div", { className: "label", style: { padding: '2px 6px 8px' }, children: "\u9009\u62E9\u670D\u52A1" }), _jsx("div", { style: { maxHeight: 560, overflow: 'auto' }, children: services.map((s) => (_jsxs("button", { onClick: () => setSvcId(s.id), className: "row", style: {
                                width: '100%', gap: 8, padding: '7px 8px', borderRadius: 10, border: 0, textAlign: 'left',
                                background: svcId === s.id ? 'var(--glass-hi)' : 'transparent',
                                boxShadow: svcId === s.id ? 'var(--shadow-sm)' : 'none',
                            }, children: [_jsx(StatusDot, { status: s.runtime.status }), _jsx("span", { className: "truncate", style: { fontSize: 12.5, fontWeight: svcId === s.id ? 600 : 450 }, children: s.name }), _jsx("div", { className: "spacer" }), _jsx("span", { className: "mono faint", style: { fontSize: 9.5 }, children: s.kind })] }, s.id))) })] }), _jsxs(Panel, { children: [_jsx(SectionHead, { title: selected ? `${selected.name} · 日志` : '日志', sub: selected ? `${selected.id} · ${selected.cwd}` : undefined, right: _jsxs("div", { className: "row", style: { gap: 6 }, children: [_jsx(SourceBadge, { source: source }), _jsx("button", { className: `chip filter ${auto ? 'on' : ''}`, onClick: () => setAuto(!auto), children: auto ? '自动刷新' : '已暂停' }), _jsxs("button", { className: "btn sm", onClick: () => { void load(); }, disabled: busy, children: [_jsx(Icon, { name: "refresh", size: 12 }), "\u5237\u65B0"] })] }) }), _jsxs("div", { className: "row", style: { gap: 8, marginBottom: 12, flexWrap: 'wrap' }, children: [_jsxs("div", { className: "field", style: { width: 150 }, children: [_jsx(Icon, { name: "clock", size: 13 }), _jsx("input", { type: "date", value: date, onChange: (e) => setDate(e.target.value) })] }), _jsx("div", { className: "row", style: { gap: 4 }, children: LEVELS.map((l) => (_jsxs("button", { className: `chip filter ${level === l ? 'on' : ''}`, onClick: () => setLevel(l), children: [l || '全部级别', l && counts[l] ? _jsx("span", { style: { opacity: 0.6, marginLeft: 4 }, children: counts[l] }) : null] }, l || 'all'))) }), _jsxs("div", { className: "field", style: { flex: 1, minWidth: 180 }, children: [_jsx(Icon, { name: "search", size: 13 }), _jsx("input", { placeholder: "\u5173\u952E\u5B57\u8FC7\u6EE4\uFF0C\u5982 timeout / 500 / asr", value: q, onChange: (e) => setQ(e.target.value) })] })] }), _jsx("div", { className: "glass", style: { padding: 10, borderRadius: 16, background: 'var(--glass-lo)' }, children: _jsx(LogView, { lines: lines, height: 520 }) }), _jsxs("div", { className: "row", style: { marginTop: 10, fontSize: 11 }, children: [_jsxs("span", { className: "faint", children: [lines.length, " \u884C \u00B7 ", date, " \u00B7 ", source === 'synthetic' ? '演示日志流（按服务与日期确定性生成）' : source === 'captured' ? '平台捕获的进程输出' : '服务日志文件'] }), _jsx("div", { className: "spacer" }), _jsxs("span", { className: "faint", children: ["ERROR ", counts.ERROR ?? 0, " \u00B7 WARN ", counts.WARN ?? 0] })] })] })] }));
}
