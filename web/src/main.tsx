import React from 'react'
import ReactDOM from 'react-dom/client'
import { HashRouter } from 'react-router-dom'
import { applyMode, applyTheme, resolveMode, resolveTheme } from '@waiyubaodian/ui-kit/theme'
import App from './App'
import { LiveProvider } from './hooks/useLive'

// 样式顺序：SDK 令牌与组件在前，业务样式在后，业务侧才能覆盖与扩展。
import '@waiyubaodian/ui-kit/styles.css'
import './styles/glass.css'

// v0.1 宿主曾用 data-theme="light|dark" 表达明暗，与 UI Kit 的
// data-theme="blue|pink|..."（强调色）语义冲突。这里做一次性迁移：
// 明暗交给 data-mode + wb-mode，强调色交给 data-theme + wb-theme。
const legacyMode = localStorage.getItem('lingua.theme')
if (legacyMode === 'light' || legacyMode === 'dark') {
  localStorage.setItem('wb-mode', legacyMode)
  localStorage.removeItem('lingua.theme')
}

applyMode(resolveMode())
applyTheme(resolveTheme('en'), 'en')

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <HashRouter>
      <LiveProvider>
        <App />
      </LiveProvider>
    </HashRouter>
  </React.StrictMode>,
)
