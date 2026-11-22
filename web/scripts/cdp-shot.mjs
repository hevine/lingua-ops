// Screenshot driver over the Chrome DevTools Protocol. Uses Node's built-in
// WebSocket so visual review needs no extra dependency.
import { spawn } from 'node:child_process'
import { writeFileSync, mkdirSync, rmSync } from 'node:fs'

const CHROME = '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const PORT = 9333
const PROFILE = '/tmp/lingua-cdp-profile'
const OUT = process.env.SHOT_DIR ?? '/tmp'
const BASE = process.env.SHOT_BASE ?? 'http://127.0.0.1:8787'

const pages = [
  { name: 'overview', path: '/#/', height: 1100 },
  { name: 'overview-full', path: '/#/', height: 2100 },
  { name: 'services', path: '/#/services', height: 1750 },
  { name: 'topology', path: '/#/topology', height: 1150 },
  { name: 'logs', path: '/#/logs', height: 1100 },
  { name: 'releases', path: '/#/releases', height: 1250 },
  { name: 'events', path: '/#/events', height: 1150 },
  { name: 'settings', path: '/#/settings', height: 1400 },
]

rmSync(PROFILE, { recursive: true, force: true })
mkdirSync(OUT, { recursive: true })

const chrome = spawn(CHROME, [
  '--headless=new', '--disable-gpu', '--no-sandbox', '--hide-scrollbars',
  '--remote-debugging-port=' + PORT, '--user-data-dir=' + PROFILE,
  '--window-size=1680,1100', 'about:blank',
], { stdio: 'ignore' })

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function endpoint() {
  for (let i = 0; i < 50; i++) {
    try {
      const res = await fetch(`http://127.0.0.1:${PORT}/json/list`)
      const list = await res.json()
      const page = list.find((t) => t.type === 'page')
      if (page?.webSocketDebuggerUrl) return page.webSocketDebuggerUrl
    } catch { /* not ready */ }
    await sleep(300)
  }
  throw new Error('chrome debug endpoint not ready')
}

const wsUrl = await endpoint()
const ws = new WebSocket(wsUrl)
await new Promise((resolve, reject) => {
  ws.addEventListener('open', resolve, { once: true })
  ws.addEventListener('error', reject, { once: true })
})

let seq = 0
const pending = new Map()
ws.addEventListener('message', (event) => {
  const msg = JSON.parse(event.data)
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id)
    pending.delete(msg.id)
    msg.error ? reject(new Error(msg.error.message)) : resolve(msg.result)
  }
})

function send(method, params = {}) {
  const id = ++seq
  return new Promise((resolve, reject) => {
    pending.set(id, { resolve, reject })
    ws.send(JSON.stringify({ id, method, params }))
  })
}

await send('Page.enable')
await send('Runtime.enable')

for (const target of pages) {
  await send('Emulation.setDeviceMetricsOverride', {
    width: 1680, height: target.height, deviceScaleFactor: 1, mobile: false,
  })
  await send('Page.navigate', { url: BASE + target.path })
  // two collector ticks so charts, sparks and the topology are populated
  await sleep(7200)
  const shot = await send('Page.captureScreenshot', { format: 'png', fromSurface: true })
  writeFileSync(`${OUT}/ui-${target.name}.png`, Buffer.from(shot.data, 'base64'))
  console.log('captured', target.name)
}

ws.close()
chrome.kill()
