import React from 'react'
import { NavLink, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import {
  applyMode, applyTheme, resolveMode, resolveTheme, saveTheme,
  type ColorMode, type ThemeId,
} from '@waiyubaodian/ui-kit/theme'
import { useLive } from './hooks/useLive'
import { Icon, type IconName } from './components/Icons'
import { Toasts } from './components/Overlay'
import { ErrorBoundary } from './components/ErrorBoundary'
import Overview from './pages/Overview'
import Services from './pages/Services'
import TopologyPage from './pages/TopologyPage'
import Logs from './pages/Logs'
import Releases from './pages/Releases'
import Deploy from './pages/Deploy'
import Events from './pages/Events'
import Settings from './pages/Settings'
import Pool from './pages/Pool'

// 消耗分析页带着 ECharts，单独切包，首屏不背这部分体积
const PoolUsage = React.lazy(() => import('./pages/PoolUsage'))
// LanguTV 成本管理同样是图表页，独立切包
const LangutvCost = React.lazy(() => import('./pages/LangutvCost'))

interface NavItem {
  to: string
  label: string
  icon: IconName
  end?: boolean
  children?: { to: string; label: string; end?: boolean }[]
}

const NAV: NavItem[] = [
  { to: '/', label: '总览', icon: 'overview', end: true },
  { to: '/services', label: '服务清单', icon: 'server' },
  { to: '/topology', label: '依赖拓扑', icon: 'topology' },
  {
    to: '/pool', label: '模型池', icon: 'pool',
    children: [
      { to: '/pool', label: '线路与资源包', end: true },
      { to: '/pool/usage', label: '消耗分析' },
    ],
  },
  { to: '/logs', label: '日志中心', icon: 'logs' },
  { to: '/cost/langutv', label: 'LanguTV 成本管理', icon: 'activity' },
  { to: '/releases', label: '发布流水', icon: 'releases' },
  { to: '/deploy', label: '一键上线', icon: 'deploy' },
  { to: '/events', label: '事件与告警', icon: 'events' },
  { to: '/settings', label: '平台设置', icon: 'settings' },
]

const TITLES: Record<string, { title: string; sub: string }> = {
  '/': { title: '服务总览', sub: '外语学习宝典 · 全链路运行态势' },
  '/services': { title: '服务清单', sub: '后台业务、模型推理与语音识别服务统一纳管' },
  '/topology': { title: '依赖拓扑', sub: '调用关系、故障影响面与启动顺序推导' },
  '/pool': { title: '模型池', sub: '线路与资源包的唯一维护入口，各项目共用同一个池' },
  '/pool/usage': { title: '模型池 · 消耗分析', sub: '谁在消耗、用在哪里、烧的是哪类模型' },
  '/logs': { title: '日志中心', sub: '按服务与日期检索，支持级别与关键字过滤' },
  '/cost/langutv': { title: 'LanguTV 成本管理', sub: '按节点 / 语种 / 模型拆开看钱花在哪，等价成本与额度消耗并列' },
  '/releases': { title: '发布流水', sub: '从构建到健康校验的完整交付轨迹 · 外语学习宝典' },
  '/deploy': { title: '一键上线', sub: '代码 / SDK / 数据 / 配置四件套，经 SSH 推送到阿里云 ECS' },
  '/events': { title: '事件与告警', sub: '审计事件、异常规则与恢复记录' },
  '/settings': { title: '平台设置', sub: '数据目录、采集频率与访问控制' },
}

export default function App() {
  const { services, overview, connected, refresh } = useLive()
  const location = useLocation()
  const navigate = useNavigate()
  const meta = TITLES[location.pathname] ?? TITLES['/']
  const alertCount = overview?.alerts.length ?? 0
  const running = overview?.counts.running ?? 0

  // 明暗与主题色是两根正交的轴，都由 UI Kit 的主题 API 写入 DOM：
  //   data-mode  = light | dark        （wb-mode  持久化）
  //   data-theme = blue | pink | teal… （wb-theme 持久化）
  // 设置页修改后派发 lingua:appearance，这里同步顶栏图标状态。
  const [mode, setMode] = React.useState<ColorMode>(() => resolveMode())
  const [palette, setPalette] = React.useState<ThemeId>(() => resolveTheme('en'))
  React.useEffect(() => {
    applyMode(mode)
  }, [mode])
  React.useEffect(() => {
    applyTheme(palette, 'en')
    saveTheme('en', palette)
  }, [palette])
  React.useEffect(() => {
    const sync = () => {
      setMode(resolveMode())
      setPalette(resolveTheme('en'))
    }
    window.addEventListener('lingua:appearance', sync)
    return () => window.removeEventListener('lingua:appearance', sync)
  }, [])

  // 搜索：页面 + 服务一起检索，回车跳第一项；只做导航，不改动任何数据。
  const [query, setQuery] = React.useState('')
  const [openCmd, setOpenCmd] = React.useState(false)
  const hits = React.useMemo(() => {
    const q = query.trim().toLowerCase()
    const pages = NAV.flatMap((n) => [
      { label: n.label, to: n.to, kind: '页面', icon: n.icon },
      ...(n.children ?? []).map((c) => ({ label: c.label, to: c.to, kind: '页面', icon: n.icon })),
    ])
    const svc = services.map((s) => ({ label: s.name, to: `/services?focus=${s.id}`, kind: '服务', icon: 'server' as IconName }))
    const all = [...svc, ...pages]
    if (!q) return all.slice(0, 6)
    return all.filter((h) => h.label.toLowerCase().includes(q) || h.to.includes(q)).slice(0, 8)
  }, [query, services])

  const goto = (to: string) => {
    navigate(to)
    setOpenCmd(false)
    setQuery('')
  }

  // 页面主操作（设计稿把它放在顶栏右侧）
  const primary = React.useMemo(() => {
    if (location.pathname === '/releases') {
      return { label: '发起发布', icon: 'plus' as IconName, run: () => window.dispatchEvent(new Event('lingua:new-release')) }
    }
    if (location.pathname === '/deploy') {
      return { label: '部署目标', icon: 'settings' as IconName, run: () => window.dispatchEvent(new Event('lingua:focus-target')) }
    }
    return null
  }, [location.pathname])

  return (
    <>
      <div className="canvas" aria-hidden>
        <div className="blob b1" /><div className="blob b2" /><div className="blob b3" /><div className="blob b4" />
        <div className="streak" /><div className="streak s2" /><div className="streak s3" />
      </div>

      <div className="app">
        <aside className="rail">
          <div className="brand">
            <div className="brand-mark">L</div>
            <div className="col">
              <span className="brand-name">LinguaOps</span>
              <span className="brand-sub">外语学习宝典 · 服务治理台</span>
            </div>
          </div>

          <nav className="nav">
            {NAV.map((item) => (
              <div className="nav-group" key={item.to}>
                <NavLink
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`}
                >
                  <Icon name={item.icon} size={16} />
                  <span>{item.label}</span>
                  {item.to === '/services' && services.length > 0 && <span className="nav-badge">{services.length}</span>}
                  {item.to === '/events' && alertCount > 0 && <span className="nav-badge hot">{alertCount}</span>}
                </NavLink>
                {item.children && (
                  <div className="nav-sub">
                    {item.children.map((child) => (
                      <NavLink
                        key={child.to}
                        to={child.to}
                        end={child.end}
                        className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`}
                      >
                        <span>{child.label}</span>
                      </NavLink>
                    ))}
                  </div>
                )}
              </div>
            ))}
          </nav>

          <div className="rail-foot">
            <div className="rail-status">
              <span className={`dot ${connected ? 'running' : 'crashed'}`} />
              {connected ? `实时通道已连接 · ${running} 个服务在线` : '实时通道断开，正在重连'}
            </div>
            <div className="rail-host">{overview?.host ?? '—'}</div>
          </div>
        </aside>

        <div className="main">
          <header className="topbar">
            <div className="titles">
              <h1>{meta.title}</h1>
              <p>{meta.sub}</p>
            </div>
            <div className="top-actions">
              <div className="search">
                <Icon name="search" size={14} />
                <input
                  value={query}
                  placeholder="搜索服务 / 版本 / commit"
                  onChange={(e) => { setQuery(e.target.value); setOpenCmd(true) }}
                  onFocus={() => setOpenCmd(true)}
                  onBlur={() => window.setTimeout(() => setOpenCmd(false), 120)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && hits[0]) goto(hits[0].to)
                    if (e.key === 'Escape') { setOpenCmd(false); setQuery('') }
                  }}
                  aria-label="快速搜索"
                />
                <span className="kbd">⌘K</span>
                {openCmd && (
                  <div className="cmd" onMouseDown={(e) => e.preventDefault()}>
                    {hits.length === 0 && <div className="cmd-empty">没有匹配的页面或服务</div>}
                    {hits.map((h) => (
                      <button key={`${h.kind}-${h.to}`} className="cmd-item" onClick={() => goto(h.to)}>
                        <Icon name={h.icon} size={14} />
                        <span className="truncate">{h.label}</span>
                        <span className="kind">{h.kind}</span>
                      </button>
                    ))}
                  </div>
                )}
              </div>

              <span className={`live ${connected ? '' : 'offline'}`}>
                <span className="live-dot" />
                {connected ? '实时' : '已断开'}
              </span>

              <button className="btn icon" onClick={() => { void refresh() }} title="刷新" aria-label="刷新">
                <Icon name="refresh" size={15} />
              </button>
              <button
                className="btn icon"
                onClick={() => setMode(mode === 'light' ? 'dark' : 'light')}
                title={mode === 'light' ? '切换到深色' : '切换到浅色'}
                aria-label="切换明暗"
              >
                <Icon name={mode === 'light' ? 'moon' : 'sun'} size={15} />
              </button>

              {primary && (
                <button className="btn primary" onClick={primary.run}>
                  <Icon name={primary.icon} size={14} />
                  {primary.label}
                </button>
              )}

              <div className="avatar" title="架构师">Z</div>
            </div>
          </header>

          <div className="content">
            <ErrorBoundary key={location.pathname}>
              <Routes>
                <Route path="/" element={<Overview />} />
                <Route path="/services" element={<Services />} />
                <Route path="/topology" element={<TopologyPage />} />
                <Route path="/pool" element={<Pool />} />
                <Route path="/pool/usage" element={
                  <React.Suspense fallback={<div className="page-stack"><div className="card" style={{ padding: 24, color: 'var(--ink3)' }}>正在加载消耗分析…</div></div>}>
                    <PoolUsage />
                  </React.Suspense>
                } />
                <Route path="/logs" element={<Logs />} />
                <Route path="/cost/langutv" element={
                  <React.Suspense fallback={<div className="page-stack"><div className="card" style={{ padding: 24, color: 'var(--ink3)' }}>正在加载成本面板…</div></div>}>
                    <LangutvCost />
                  </React.Suspense>
                } />
                <Route path="/releases" element={<Releases />} />
                <Route path="/deploy" element={<Deploy />} />
                <Route path="/events" element={<Events />} />
                <Route path="/settings" element={<Settings />} />
              </Routes>
            </ErrorBoundary>
          </div>
        </div>
      </div>
      <Toasts />
    </>
  )
}
