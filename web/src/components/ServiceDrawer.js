import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from '../api/client';
import { useLive } from '../hooks/useLive';
import { bytes, clock, dateTime, MODE_LABEL, relative, shortUptime, uptime } from '../lib/format';
import { Drawer } from './Overlay';
import { Icon } from './Icons';
import { AreaChart } from './Charts';
import { KindChip, StatusDot, StatusText } from './Status';
import { LogView, SourceBadge } from './LogView';
import { Pipeline } from './Pipeline';
import { useNavigate } from 'react-router-dom';
const TABS = [
    { key: 'overview', label: '概览' },
    { key: 'metrics', label: '指标' },
    { key: 'logs', label: '日志' },
    { key: 'deps', label: '依赖' },
    { key: 'releases', label: '发布' },
];
export function ServiceDrawer({ serviceId, onClose }) {
    const { services, pushToast, liveReleases } = useLive();
    const [tab, setTab] = useState('overview');
    const [detail, setDetail] = useState(null);
    const [range, setRange] = useState('1h');
    const [samples, setSamples] = useState([]);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState(null);
    const navigate = useNavigate();
    const live = services.find((s) => s.id === serviceId);
    const load = useCallback(async () => {
        if (!serviceId)
            return;
        try {
            const d = await api.detail(serviceId);
            setDetail(d);
            setError(null);
        }
        catch (err) {
            setError(err.message);
        }
    }, [serviceId]);
    useEffect(() => {
        setDetail(null);
        setTab('overview');
        void load();
    }, [load]);
    useEffect(() => {
        if (!serviceId)
            return;
        let alive = true;
        api.metrics(serviceId, range)
            .then((r) => { if (alive)
            setSamples(r.samples); })
            .catch(() => undefined);
        return () => { alive = false; };
    }, [serviceId, range, detail?.service.runtime.updatedAt]);
    const svc = detail?.service ?? live;
    const rt = svc?.runtime;
    const act = async (action) => {
        if (!serviceId)
            return;
        setBusy(true);
        try {
            await api.action(serviceId, action);
            const label = action === 'start' ? '启动' : action === 'stop' ? '停止' : '重启';
            pushToast(`${svc?.name ?? serviceId} ${label}指令已下发`, 'success');
            window.setTimeout(() => { void load(); }, action === 'restart' ? 2200 : 900);
        }
        catch (err) {
            pushToast(err.message, 'error');
        }
        finally {
            setBusy(false);
        }
    };
    const releases = useMemo(() => {
        const base = detail?.releases ?? [];
        const merged = base.map((r) => liveReleases[r.id] ?? r);
        const extras = Object.values(liveReleases).filter((r) => r.serviceId === serviceId && !base.some((b) => b.id === r.id));
        return [...extras, ...merged].sort((a, b) => +new Date(b.startedAt) - +new Date(a.startedAt));
    }, [detail?.releases, liveReleases, serviceId]);
    return (_jsxs(Drawer, { open: Boolean(serviceId), onClose: onClose, title: _jsxs(_Fragment, { children: [_jsx("span", { style: { fontSize: 17, fontWeight: 660 }, children: svc?.name ?? '加载中…' }), svc && _jsx(KindChip, { kind: svc.kind }), rt && _jsx(StatusDot, { status: rt.status })] }), subtitle: svc ? `${svc.id} · ${svc.group} · ${svc.version}` : undefined, actions: svc && (_jsxs("div", { className: "row", style: { gap: 6 }, children: [_jsxs("button", { className: "btn sm", disabled: busy || rt?.status === 'running', onClick: () => act('start'), children: [_jsx(Icon, { name: "play", size: 12 }), "\u542F\u52A8"] }), _jsxs("button", { className: "btn sm", disabled: busy || rt?.status === 'stopped', onClick: () => act('stop'), children: [_jsx(Icon, { name: "stop", size: 12 }), "\u505C\u6B62"] }), _jsxs("button", { className: "btn sm", disabled: busy, onClick: () => act('restart'), children: [_jsx(Icon, { name: "restart", size: 12 }), "\u91CD\u542F"] })] })), children: [_jsxs("div", { className: "row", style: { marginBottom: 16 }, children: [_jsx("div", { className: "tabs", children: TABS.map((t) => (_jsx("button", { className: `tab ${tab === t.key ? 'on' : ''}`, onClick: () => setTab(t.key), children: t.label }, t.key))) }), _jsx("div", { className: "spacer" }), _jsxs("button", { className: "btn sm ghost", onClick: () => { onClose(); navigate(`/logs?svc=${serviceId}`); }, children: [_jsx(Icon, { name: "logs", size: 13 }), "\u5B8C\u6574\u65E5\u5FD7"] })] }), error && _jsxs("div", { className: "alert-item critical", style: { marginBottom: 12 }, children: [_jsx("span", { className: "sev" }), error] }), !svc ? (_jsx("div", { className: "empty", children: "\u6B63\u5728\u8BFB\u53D6\u670D\u52A1\u8BE6\u60C5\u2026" })) : tab === 'overview' ? (_jsxs("div", { className: "col", style: { gap: 16 }, children: [_jsxs("div", { className: "grid", style: { gridTemplateColumns: 'repeat(4,1fr)', gap: 10 }, children: [_jsx(MiniStat, { label: "\u8FD0\u884C\u65F6\u957F", value: uptime(rt?.uptimeSec) }), _jsx(MiniStat, { label: "CPU", value: `${rt?.cpu.toFixed(1) ?? 0}%` }), _jsx(MiniStat, { label: "\u5185\u5B58", value: bytes(rt?.memBytes), sub: `${rt?.memPercent.toFixed(0) ?? 0}% 配额` }), _jsx(MiniStat, { label: "\u91CD\u542F", value: String(rt?.restarts ?? 0), sub: rt?.dataSource === 'sim' ? '演示数据' : '实测' })] }), (detail?.alerts.length ?? 0) > 0 && (_jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 8 }, children: "\u5F53\u524D\u544A\u8B66" }), detail.alerts.map((a) => (_jsxs("div", { className: `alert-item ${a.severity}`, children: [_jsx("span", { className: "sev" }), _jsxs("div", { children: [_jsx("div", { style: { fontWeight: 600, fontSize: 12.5 }, children: a.title }), _jsx("div", { className: "tiny muted", style: { marginTop: 2 }, children: a.detail })] })] }, a.id)))] })), _jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 8 }, children: "\u670D\u52A1\u6863\u6848" }), _jsxs("dl", { className: "kv", children: [_jsx("dt", { children: "\u670D\u52A1\u72B6\u6001" }), _jsx("dd", { children: rt ? _jsx(StatusText, { status: rt.status }) : '—' }), _jsx("dt", { children: "\u8FD0\u884C\u6A21\u5F0F" }), _jsxs("dd", { children: [MODE_LABEL[svc.mode], rt?.pid ? ` · PID ${rt.pid}` : ''] }), _jsx("dt", { children: "\u9879\u76EE\u76EE\u5F55" }), _jsx("dd", { className: "mono", style: { fontSize: 11.5 }, children: svc.cwd || '—' }), _jsx("dt", { children: "\u4EE3\u7801\u4ED3\u5E93" }), _jsxs("dd", { className: "mono", style: { fontSize: 11.5 }, children: [svc.repoUrl || '—', " ", svc.branch ? `(${svc.branch})` : ''] }), _jsx("dt", { children: "\u76D1\u542C\u7AEF\u53E3" }), _jsx("dd", { className: "mono", children: svc.port ? `${svc.port}${svc.healthPath ?? ''}` : '—' }), _jsx("dt", { children: "\u5065\u5EB7\u68C0\u67E5" }), _jsx("dd", { children: rt?.health.state === 'ok' ? `通过 · ${rt.health.latencyMs}ms` : rt?.health.state === 'fail' ? rt.health.message : '未探活' }), _jsx("dt", { children: "\u8D1F\u8D23\u4EBA" }), _jsx("dd", { children: svc.owner || '—' }), _jsx("dt", { children: "\u7248\u672C" }), _jsxs("dd", { className: "mono", children: [svc.version, svc.prevVersion ? ` ← ${svc.prevVersion}` : ''] }), _jsx("dt", { children: "\u542F\u52A8\u547D\u4EE4" }), _jsx("dd", { className: "mono", style: { fontSize: 11.5 }, children: svc.command || '（演示实例无需真实命令）' })] })] }), _jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 8 }, children: "\u6700\u8FD1\u4E8B\u4EF6" }), (detail?.events.length ?? 0) === 0 ? _jsx("div", { className: "empty", style: { padding: 16 }, children: "\u6682\u65E0\u4E8B\u4EF6" }) : (_jsx("div", { className: "feed", children: detail.events.slice(0, 6).map((e) => (_jsxs("div", { className: "feed-item", children: [_jsx("span", { className: `dot ${e.severity === 'critical' ? 'crashed' : e.severity === 'warning' ? 'degraded' : 'running'}`, style: { marginTop: 5 } }), _jsxs("div", { children: [_jsx("div", { className: "feed-msg", children: e.message }), _jsxs("div", { className: "feed-meta", children: [relative(e.at), " \u00B7 ", e.type] })] })] }, e.id))) }))] })] })) : tab === 'metrics' ? (_jsxs("div", { className: "col", style: { gap: 18 }, children: [_jsxs("div", { className: "row", children: [_jsx("div", { className: "tabs", children: ['30m', '1h', '3h', '6h', '24h'].map((w) => (_jsx("button", { className: `tab ${range === w ? 'on' : ''}`, onClick: () => setRange(w), children: w }, w))) }), _jsx("div", { className: "spacer" }), _jsxs("span", { className: "tiny faint", children: [samples.length, " \u4E2A\u91C7\u6837\u70B9"] })] }), _jsxs("div", { children: [_jsxs("div", { className: "row", style: { marginBottom: 6 }, children: [_jsx("span", { className: "label", children: "CPU \u4F7F\u7528\u7387" }), _jsx("div", { className: "spacer" }), _jsxs("span", { className: "tiny muted", children: ["\u5747\u503C ", avg(samples.map((s) => s.cpu)).toFixed(1), "% \u00B7 \u5CF0\u503C ", Math.max(0, ...samples.map((s) => s.cpu)).toFixed(1), "%"] })] }), _jsx(AreaChart, { samples: samples, metric: "cpu", height: 170, windowLabel: range })] }), _jsxs("div", { children: [_jsxs("div", { className: "row", style: { marginBottom: 6 }, children: [_jsx("span", { className: "label", children: "\u5E38\u9A7B\u5185\u5B58" }), _jsx("div", { className: "spacer" }), _jsxs("span", { className: "tiny muted", children: ["\u5F53\u524D ", bytes(rt?.memBytes)] })] }), _jsx(AreaChart, { samples: samples, metric: "mem", height: 170, color: "var(--indigo)", windowLabel: range })] })] })) : tab === 'logs' ? (_jsxs("div", { className: "col", style: { gap: 12 }, children: [_jsxs("div", { className: "row", children: [_jsx(SourceBadge, { source: detail?.logSource ?? 'synthetic' }), _jsxs("span", { className: "tiny faint", children: ["\u6700\u8FD1 ", detail?.logsPreview.length ?? 0, " \u884C \u00B7 ", dateTime(new Date())] }), _jsx("div", { className: "spacer" }), _jsxs("button", { className: "btn sm", onClick: () => { void load(); }, children: [_jsx(Icon, { name: "refresh", size: 12 }), "\u5237\u65B0"] })] }), _jsx("div", { className: "glass", style: { padding: 12, borderRadius: 16, background: 'var(--glass-lo)' }, children: _jsx(LogView, { lines: detail?.logsPreview ?? [], height: 400 }) })] })) : tab === 'deps' ? (_jsxs("div", { className: "col", style: { gap: 18 }, children: [_jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 8 }, children: "\u4E0A\u6E38\u4F9D\u8D56\uFF08\u672C\u670D\u52A1\u8C03\u7528\uFF09" }), svc.dependsOn.length === 0 ? _jsx("div", { className: "empty", style: { padding: 14 }, children: "\u65E0\u4E0A\u6E38\u4F9D\u8D56\uFF0C\u5C5E\u4E8E\u57FA\u7840\u7EC4\u4EF6" }) : (_jsx("div", { className: "col", style: { gap: 6 }, children: svc.dependsOn.map((id) => {
                                    const dep = services.find((s) => s.id === id);
                                    return (_jsxs("div", { className: "row", style: { padding: '8px 12px', borderRadius: 12, background: 'var(--glass-lo)', border: '1px solid var(--line)' }, children: [_jsx(StatusDot, { status: dep?.runtime.status ?? 'unknown' }), _jsx("span", { style: { fontSize: 12.5 }, children: dep?.name ?? id }), _jsx("span", { className: "mono tiny faint", children: id }), _jsx("div", { className: "spacer" }), _jsx("span", { className: "tiny muted", children: dep ? shortUptime(dep.runtime.uptimeSec) : '—' })] }, id));
                                }) }))] }), _jsxs("div", { children: [_jsx("div", { className: "label", style: { marginBottom: 8 }, children: "\u4E0B\u6E38\u8C03\u7528\u65B9\uFF08\u4F9D\u8D56\u672C\u670D\u52A1\uFF09" }), svc.dependents.length === 0 ? _jsx("div", { className: "empty", style: { padding: 14 }, children: "\u6CA1\u6709\u670D\u52A1\u4F9D\u8D56\u5B83" }) : (_jsx("div", { className: "col", style: { gap: 6 }, children: svc.dependents.map((id) => {
                                    const dep = services.find((s) => s.id === id);
                                    return (_jsxs("div", { className: "row", style: { padding: '8px 12px', borderRadius: 12, background: 'var(--glass-lo)', border: '1px solid var(--line)' }, children: [_jsx(StatusDot, { status: dep?.runtime.status ?? 'unknown' }), _jsx("span", { style: { fontSize: 12.5 }, children: dep?.name ?? id }), _jsx("span", { className: "mono tiny faint", children: id })] }, id));
                                }) }))] }), _jsxs("div", { className: "alert-item warning", children: [_jsx("span", { className: "sev" }), _jsxs("div", { children: [_jsx("div", { style: { fontWeight: 600, fontSize: 12.5 }, children: "\u6545\u969C\u5F71\u54CD\u9762" }), _jsx("div", { className: "tiny muted", style: { marginTop: 2 }, children: svc.dependents.length === 0
                                            ? '该服务不可用时不会阻塞其他服务。'
                                            : `该服务不可用将直接影响 ${svc.dependents.length} 个下游服务：${svc.dependents.join('、')}。` })] })] })] })) : (_jsxs("div", { className: "col", style: { gap: 14 }, children: [_jsxs("div", { className: "row", children: [_jsxs("span", { className: "tiny muted", children: ["\u5171 ", releases.length, " \u6B21\u53D1\u5E03"] }), _jsx("div", { className: "spacer" }), _jsxs("button", { className: "btn sm", onClick: () => { onClose(); navigate('/releases'); }, children: [_jsx(Icon, { name: "plus", size: 12 }), "\u53D1\u8D77\u53D1\u5E03"] })] }), releases.length === 0 && _jsx("div", { className: "empty", children: "\u8BE5\u670D\u52A1\u8FD8\u6CA1\u6709\u53D1\u5E03\u8BB0\u5F55" }), releases.map((r) => (_jsx(ReleaseCard, { release: r, compact: true }, r.id)))] }))] }));
}
function MiniStat({ label, value, sub }) {
    return (_jsxs("div", { className: "glass", style: { padding: '10px 12px', borderRadius: 14, background: 'var(--glass-lo)' }, children: [_jsx("div", { className: "tiny muted", children: label }), _jsx("div", { style: { fontSize: 15, fontWeight: 640, marginTop: 3, letterSpacing: '-0.02em' }, children: value }), sub && _jsx("div", { className: "tiny faint", style: { marginTop: 1 }, children: sub })] }));
}
function ReleaseCard({ release, compact = false }) {
    const statusMap = {
        succeeded: { label: '发布成功', color: 'var(--ok)' },
        running: { label: '发布中', color: 'var(--accent)' },
        queued: { label: '排队中', color: 'var(--ink-3)' },
        failed: { label: '发布失败', color: 'var(--crit)' },
        rolled_back: { label: '已回滚', color: 'var(--warn)' },
    };
    const st = statusMap[release.status] ?? { label: release.status, color: 'var(--ink-3)' };
    return (_jsxs("div", { className: "glass", style: { padding: compact ? 12 : 16, borderRadius: 18, background: 'var(--glass-lo)' }, children: [_jsxs("div", { className: "row", style: { gap: 8 }, children: [_jsx("span", { style: { fontWeight: 620, fontSize: 13 }, children: release.version }), release.prevVersion && _jsxs("span", { className: "tiny faint mono", children: [release.prevVersion, " \u2192"] }), _jsx("span", { className: "chip outline", style: { height: 18 }, children: release.env }), _jsx("div", { className: "spacer" }), _jsx("span", { className: "tiny", style: { color: st.color, fontWeight: 600 }, children: st.label })] }), _jsxs("div", { className: "tiny muted", style: { marginTop: 2 }, children: [release.commit, " \u00B7 ", release.author, " \u00B7 ", clock(release.startedAt)] }), _jsx("div", { style: { marginTop: 10 }, children: _jsx(Pipeline, { steps: release.steps, compact: compact }) })] }));
}
function avg(list) {
    if (list.length === 0)
        return 0;
    return list.reduce((a, b) => a + b, 0) / list.length;
}
