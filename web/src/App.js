import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import React from 'react';
import { NavLink, Route, Routes, useLocation } from 'react-router-dom';
import { useLive } from './hooks/useLive';
import { Icon } from './components/Icons';
import { Toasts } from './components/Overlay';
import Overview from './pages/Overview';
import Services from './pages/Services';
import TopologyPage from './pages/TopologyPage';
import Logs from './pages/Logs';
import Releases from './pages/Releases';
import Events from './pages/Events';
import Settings from './pages/Settings';
const NAV = [
    { to: '/', label: '总览', icon: 'overview', end: true },
    { to: '/services', label: '服务清单', icon: 'server' },
    { to: '/topology', label: '依赖拓扑', icon: 'topology' },
    { to: '/logs', label: '日志中心', icon: 'logs' },
    { to: '/releases', label: '发布流水', icon: 'releases' },
    { to: '/events', label: '事件与告警', icon: 'events' },
    { to: '/settings', label: '平台设置', icon: 'settings' },
];
const TITLES = {
    '/': { title: '服务总览', sub: '外语学习宝典 · 全链路运行态势' },
    '/services': { title: '服务清单', sub: '后台业务、模型推理与语音识别服务统一纳管' },
    '/topology': { title: '依赖拓扑', sub: '调用关系、故障影响面与启动顺序推导' },
    '/logs': { title: '日志中心', sub: '按服务与日期检索，支持级别与关键字过滤' },
    '/releases': { title: '发布流水', sub: '从构建到健康校验的完整交付轨迹' },
    '/events': { title: '事件与告警', sub: '审计事件、异常规则与恢复记录' },
    '/settings': { title: '平台设置', sub: '数据目录、采集频率与访问控制' },
};
export default function App() {
    const { services, overview, connected, refresh } = useLive();
    const location = useLocation();
    const meta = TITLES[location.pathname] ?? TITLES['/'];
    const alertCount = overview?.alerts.length ?? 0;
    const running = overview?.counts.running ?? 0;
    const [theme, setTheme] = React.useState(() => localStorage.getItem('lingua.theme') ?? 'light');
    React.useEffect(() => {
        document.documentElement.dataset.theme = theme;
        localStorage.setItem('lingua.theme', theme);
    }, [theme]);
    return (_jsxs(_Fragment, { children: [_jsxs("div", { className: "aurora", "aria-hidden": true, children: [_jsx("div", { className: "blob b1" }), _jsx("div", { className: "blob b2" }), _jsx("div", { className: "blob b3" }), _jsx("div", { className: "blob b4" })] }), _jsx("div", { className: "grain", "aria-hidden": true }), _jsxs("div", { className: "shell", children: [_jsxs("aside", { className: "sidebar glass", children: [_jsxs("div", { className: "brand", children: [_jsx("div", { className: "brand-mark", children: "L" }), _jsxs("div", { className: "col", children: [_jsx("span", { className: "brand-name", children: "LinguaOps" }), _jsx("span", { className: "brand-sub", children: "\u5916\u8BED\u5B66\u4E60\u5B9D\u5178 \u00B7 \u670D\u52A1\u6CBB\u7406\u53F0" })] })] }), _jsx("nav", { className: "nav", children: NAV.map((item) => (_jsxs(NavLink, { to: item.to, end: item.end, className: ({ isActive }) => `nav-item ${isActive ? 'active' : ''}`, children: [_jsx(Icon, { name: item.icon }), _jsx("span", { children: item.label }), item.to === '/services' && services.length > 0 && _jsx("span", { className: "nav-count", children: services.length }), item.to === '/events' && alertCount > 0 && _jsx("span", { className: "nav-count", style: { color: 'var(--crit)' }, children: alertCount })] }, item.to))) }), _jsxs("div", { className: "sidebar-foot", children: [_jsx("div", { className: "divider" }), _jsxs("div", { className: "sidebar-status", children: [_jsx("span", { className: `dot ${connected ? 'running' : 'crashed'}` }), connected ? `实时通道已连接 · ${running} 个服务在线` : '实时通道断开，正在重连'] }), _jsx("div", { className: "sidebar-status", children: _jsx("span", { className: "faint mono", style: { fontSize: 10 }, children: overview?.host }) })] })] }), _jsxs("main", { className: "main", children: [_jsxs("header", { className: "topbar", children: [_jsxs("div", { className: "topbar-title", children: [_jsx("h1", { children: meta.title }), _jsx("p", { children: meta.sub })] }), _jsxs("div", { className: "topbar-actions", children: [_jsxs("span", { className: `live-pill ${connected ? '' : 'offline'}`, children: [_jsx("span", { className: "live-dot" }), connected ? '实时' : '已断开'] }), _jsx("button", { className: "btn icon", onClick: () => { void refresh(); }, title: "\u5237\u65B0", children: _jsx(Icon, { name: "refresh", size: 15 }) }), _jsx("button", { className: "btn icon", onClick: () => setTheme(theme === 'light' ? 'dark' : 'light'), title: "\u5207\u6362\u5916\u89C2", children: _jsx(Icon, { name: theme === 'light' ? 'moon' : 'sun', size: 15 }) }), _jsx("div", { title: "\u67B6\u6784\u5E08", style: {
                                                    width: 32, height: 32, borderRadius: 11, marginLeft: 2,
                                                    background: 'linear-gradient(150deg,#0a84ff,#5e5ce6)',
                                                    display: 'grid', placeItems: 'center', color: '#fff', fontSize: 12, fontWeight: 700,
                                                    boxShadow: '0 8px 18px -10px rgba(10,132,255,.8)',
                                                }, children: "Z" })] })] }), _jsxs(Routes, { children: [_jsx(Route, { path: "/", element: _jsx(Overview, {}) }), _jsx(Route, { path: "/services", element: _jsx(Services, {}) }), _jsx(Route, { path: "/topology", element: _jsx(TopologyPage, {}) }), _jsx(Route, { path: "/logs", element: _jsx(Logs, {}) }), _jsx(Route, { path: "/releases", element: _jsx(Releases, {}) }), _jsx(Route, { path: "/events", element: _jsx(Events, {}) }), _jsx(Route, { path: "/settings", element: _jsx(Settings, {}) })] })] })] }), _jsx(Toasts, {})] }));
}
