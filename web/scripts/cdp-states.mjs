// Captures the interactive states that a static page load does not show:
// the service drawer (overview + metrics tabs) and the dark appearance.
import { spawn } from 'node:child_process'
import { writeFileSync, rmSync, mkdirSync } from 'node:fs'

const CHROME = '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const PORT = 9338
const PROFILE = '/tmp/lingua-cdp-states'
const BASE = 'http://127.0.0.1:8787'
const OUT = process.env.SHOT_DIR ?? '/tmp'

rmSync(PROFILE, { recursive: true, force: true })
mkdirSync(OUT, { recursive: true })

const chrome = spawn(CHROME, [
  '--headless=new', '--disable-gpu', '--no-sandbox', '--hide-scrollbars',
  '--remote-debugging-port=' + PORT, '--user-data-dir=' + PROFILE,
  '--window-size=1680,1100', 'about:blank',
], { stdio: 'ignore' })

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

let wsUrl
for (let i = 0; i < 50; i++) {
  try {
    const list = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json()
    const page = list.find((t) => t.type === 'page')
    if (page?.webSocketDebuggerUrl) { wsUrl = page.webSocketDebuggerUrl; break }
  } catch { /* wait */ }
  await sleep(300)
}

const ws = new WebSocket(wsUrl)
await new Promise((r) => ws.addEventListener('open', r, { once: true }))
let seq = 0
const pending = new Map()
ws.addEventListener('message', (e) => {
  const m = JSON.parse(e.data)
  if (m.id && pending.has(m.id)) { pending.get(m.id)(m.result); pending.delete(m.id) }
})
const send = (method, params = {}) => new Promise((res) => {
  const id = ++seq
  pending.set(id, res)
  ws.send(JSON.stringify({ id, method, params }))
})
const evaluate = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
  return r?.result?.value
}
const shot = async (name) => {
  const r = await send('Page.captureScreenshot', { format: 'png', fromSurface: true })
  writeFileSync(`${OUT}/${name}.png`, Buffer.from(r.data, 'base64'))
  console.log('captured', name)
}

await send('Page.enable')
await send('Runtime.enable')
await send('Emulation.setDeviceMetricsOverride', { width: 1680, height: 1100, deviceScaleFactor: 1, mobile: false })

await send('Page.navigate', { url: `${BASE}/#/services` })
await sleep(7000)

// 登记服务模态：Field / Select 都来自 UI Kit，重点验证下拉浮层
// （挂在 body 上）不会被模态的 backdrop-filter 裁掉或错位。
await evaluate("Array.from(document.querySelectorAll('button')).find(b=>b.textContent.includes('登记服务'))?.click()")
await sleep(1200)
await shot('ui-modal-create')
await evaluate("document.querySelector('.ui-select-trigger')?.click()")
await sleep(600)
await shot('ui-modal-select')
await evaluate("document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true}))")
await send('Page.navigate', { url: `${BASE}/?fresh=${Date.now()}#/services` })
await sleep(6000)

// 服务数量会随接入进度变化，固定下标 7 在真实清单里可能不存在；取当前第一行。
await evaluate("document.querySelectorAll('.svc-row')[0]?.click()")
await sleep(1800)
await shot('ui-drawer')

// 抽屉标签已换成 UI Kit 的 Tabs（.uk-tab），并同时兼容旧的 .tab。
const TAB = "Array.from(document.querySelectorAll('.uk-tab, .tab'))"
await evaluate(`${TAB}.find(t=>t.textContent.includes('指标'))?.click()`)
await sleep(2500)
await shot('ui-drawer-metrics')

await evaluate(`${TAB}.find(t=>t.textContent.includes('依赖'))?.click()`)
await sleep(1200)
await shot('ui-drawer-deps')

// v0.2 起明暗由 UI Kit 的 wb-mode / data-mode 控制，不再是 lingua.theme。
// 冷加载（cache-busted URL）才会重新读取持久化值并挂载总览路由。
await evaluate("localStorage.setItem('wb-mode','dark')")
await send('Page.navigate', { url: `${BASE}/?t=${Date.now()}#/` })
await sleep(7000)
await shot('ui-dark-overview')

await evaluate("localStorage.setItem('wb-mode','light')")
ws.close()
chrome.kill()
