// Deterministic screenshots for visual review: waits for the shell, then for two
// collector ticks so charts and topology have data.
import { chromium } from 'playwright'
import { mkdirSync } from 'node:fs'

const BASE = process.env.SHOT_BASE ?? 'http://127.0.0.1:8787'
const OUT = process.env.SHOT_DIR ?? '/tmp'
mkdirSync(OUT, { recursive: true })

const targets = [
  ['overview', '/#/', false],
  ['services', '/#/services', false],
  ['topology', '/#/topology', false],
  ['logs', '/#/logs', false],
  ['releases', '/#/releases', false],
  ['events', '/#/events', false],
  ['settings', '/#/settings', false],
]

const browser = await chromium.launch({ args: ['--no-sandbox'] })
const context = await browser.newContext({
  viewport: { width: 1680, height: 1100 },
  deviceScaleFactor: 1,
  colorScheme: 'light',
})

for (const [name, path, fullPage] of targets) {
  const page = await context.newPage()
  await page.goto(`${BASE}${path}`, { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.sidebar', { timeout: 15000 })
  await page.waitForTimeout(6500)
  await page.screenshot({ path: `${OUT}/ui-${name}.png`, fullPage })
  console.log('captured', name)
  await page.close()
}

await browser.close()
