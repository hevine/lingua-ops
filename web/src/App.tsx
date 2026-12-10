import React from 'react'
import { NavLink, Route, Routes, useLocation } from 'react-router-dom'
import { Button } from '@waiyubaodian/ui-kit'
import {
  applyMode, applyTheme, resolveMode, resolveTheme, saveTheme,
  type ColorMode, type ThemeId,
} from '@waiyubaodian/ui-kit/theme'
import { useLive } from './hooks/useLive'
import { Icon } from './components/Icons'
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

const NAV = [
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
  { to: '/releases', label: '发布流水', icon: 'releases' },
  { to: '/deploy', label: '一键上线', icon: 'releases' },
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
  '/releases': { title: '发布流水', sub: '从构建到健康校验的完整交付轨迹' },
  '/deploy': { title: '一键上线', sub: '代码 / SDK / 数据 / 配置四件套，经 SSH 推送到阿里云 ECS' },
  '/events': { title: '事件与告警', sub: '审计事件、异常规则与恢复记录' },
  '/settings': { title: '平台设置', sub: '数据目录、采集频率与访问控制' },
}

export default function App() {
  const { services, overview, connected, refresh } = useLive()
  const location = useLocation()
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

  return (
    <>
      <div className="aurora" aria-hidden>
        <div className="blob b1" /><div className="blob b2" /><div className="blob b3" /><div className="blob b4" />
      </div>
      <div className="grain" aria-hidden />

      <div className="shell">
        <aside className="sidebar glass">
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
                  <Icon name={item.icon} />
                  <span>{item.label}</span>
                  {item.to === '/services' && services.length > 0 && <span className="nav-count">{services.length}</span>}
                  {item.to === '/events' && alertCount > 0 && <span className="nav-count" style={{ color: 'var(--crit)' }}>{alertCount}</span>}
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

          <div className="sidebar-foot">
            <div className="divider" />
            <div className="sidebar-status">
              <span className={`dot ${connected ? 'running' : 'crashed'}`} />
              {connected ? `实时通道已连接 · ${running} 个服务在线` : '实时通道断开，正在重连'}
            </div>
            <div className="sidebar-status">
              <span className="faint mono" style={{ fontSize: 10 }}>{overview?.host}</span>
            </div>
          </div>
        </aside>

        <main className="main">
          <header className="topbar">
            <div className="topbar-title">
              <h1>{meta.title}</h1>
              <p>{meta.sub}</p>
            </div>
            <div className="topbar-actions">
              <span className={`live-pill ${connected ? '' : 'offline'}`}>
                <span className="live-dot" />
                {connected ? '实时' : '已断开'}
              </span>
              <Button variant="ghost" size="sm" icon onClick={() => { void refresh() }} title="刷新" aria-label="刷新">
                <Icon name="refresh" size={15} />
              </Button>
              <Button
                variant="ghost"
                size="sm"
                icon
                onClick={() => setMode(mode === 'light' ? 'dark' : 'light')}
                title="切换明暗"
                aria-label="切换明暗"
              >
                <Icon name={mode === 'light' ? 'moon' : 'sun'} size={15} />
              </Button>
              <div
                title="架构师"
                style={{
                  width: 32, height: 32, borderRadius: 11, marginLeft: 2,
                  background: 'linear-gradient(150deg,#0a84ff,#5e5ce6)',
                  display: 'grid', placeItems: 'center', color: '#fff', fontSize: 12, fontWeight: 700,
                  boxShadow: '0 8px 18px -10px rgba(10,132,255,.8)',
                }}
              >
                Z
              </div>
            </div>
          </header>

          <ErrorBoundary key={location.pathname}>
          <Routes>
            <Route path="/" element={<Overview />} />
            <Route path="/services" element={<Services />} />
            <Route path="/topology" element={<TopologyPage />} />
            <Route path="/pool" element={<Pool />} />
            <Route path="/pool/usage" element={
              <React.Suspense fallback={<div className="page-stack"><div className="glass-panel" style={{ padding: 24, color: 'var(--ink-3)' }}>正在加载消耗分析…</div></div>}>
                <PoolUsage />
              </React.Suspense>
            } />
            <Route path="/logs" element={<Logs />} />
            <Route path="/releases" element={<Releases />} />
            <Route path="/deploy" element={<Deploy />} />
            <Route path="/events" element={<Events />} />
            <Route path="/settings" element={<Settings />} />
          </Routes>
          </ErrorBoundary>
        </main>
      </div>
      <Toasts />
    </>
  )
}
