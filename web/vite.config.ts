import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import { fileURLToPath } from 'node:url'

// UI Kit 通过 file: 软链安装，Vite 默认会把软链解析回 SDK 的真实目录，
// 而 SDK 自带一份 devDependency 的 React 18。不锁定的话页面会出现两份 React，
// 组件里的 hooks 会抛 "Invalid hook call"。这里把所有 react 入口强制指向宿主这一份。
const reactRoot = fileURLToPath(new URL('./node_modules/react', import.meta.url))
const reactDomRoot = fileURLToPath(new URL('./node_modules/react-dom', import.meta.url))

// Dev server proxies the API so the browser sees a single origin; the production
// build is embedded into the Go binary under internal/webui/dist.
export default defineConfig({
  plugins: [react()],
  resolve: {
    dedupe: ['react', 'react-dom', 'react/jsx-runtime'],
    alias: [
      { find: /^react\/jsx-runtime$/, replacement: `${reactRoot}/jsx-runtime` },
      { find: /^react\/jsx-dev-runtime$/, replacement: `${reactRoot}/jsx-dev-runtime` },
      { find: /^react-dom\/client$/, replacement: `${reactDomRoot}/client` },
      { find: /^react-dom$/, replacement: reactDomRoot },
      { find: /^react$/, replacement: reactRoot },
    ],
  },
  // SDK 是编译产物，不要参与依赖预构建，否则预构建会把它的 react 单独打一份。
  optimizeDeps: {
    exclude: ['@waiyubaodian/ui-kit'],
  },
  server: {
    port: 5173,
    // 允许 dev server 读取软链指向的 SDK 目录（在同级 WorkBuddy 工作区里）。
    fs: { allow: ['..', '../../..'] },
    proxy: {
      '/api': {
        target: process.env.VITE_API_TARGET || 'http://127.0.0.1:8787',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 800,
  },
})
