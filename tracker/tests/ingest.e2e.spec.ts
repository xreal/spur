import { test, expect } from '@playwright/test'
import { execFileSync, spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { createServer, type Server } from 'node:http'
import { createServer as createNetServer, type AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { setVisibility } from './shop'

// The whole path for real: spur.js served by spur-ingest, beacons through
// its handlers and sink, rows read back from ClickHouse. Runs only when
// SPUR_E2E_CLICKHOUSE_URL points at a migrated database, e.g.
// clickhouse://default:local@127.0.0.1:9000/default
const clickhouseURL = process.env.SPUR_E2E_CLICKHOUSE_URL
const siteID = 9001
const channel = `e2e${Date.now().toString(36)}`

test.skip(!clickhouseURL, 'set SPUR_E2E_CLICKHOUSE_URL to run against a real ingest and ClickHouse')
test.describe.configure({ mode: 'serial' })

let dir: string
let ingest: ChildProcess
let ingestURL: string
let shop: Server

test.beforeAll(async () => {
  dir = mkdtempSync(join(tmpdir(), 'spur-e2e-'))
  const binary = join(dir, 'spur-ingest')
  execFileSync('go', ['build', '-o', binary, './cmd/spur-ingest'], { cwd: new URL('../..', import.meta.url).pathname })

  const port = await freePort()
  ingestURL = `http://127.0.0.1:${port}`
  ingest = spawn(binary, [], {
    cwd: dir,
    stdio: 'inherit',
    env: {
      PATH: process.env.PATH,
      INGEST_ADDR: `127.0.0.1:${port}`,
      INGEST_SITES: `${siteID}:pk_e2e:localhost:consent:EUR`,
      INGEST_SECRET: 'e2e-secret-e2e-secret-e2e-secret',
      INGEST_WAL_DIR: join(dir, 'wal'),
      CLICKHOUSE_URL: clickhouseURL,
    },
  })
  await expect.poll(() => fetch(`${ingestURL}/healthz`).then((r) => r.status, () => 0), { timeout: 10_000 }).toBe(204)

  shop = createServer((_, response) => {
    response.writeHead(200, { 'content-type': 'text/html' }).end(`<!doctype html><html><head><meta charset="utf-8">
      <script defer src="${ingestURL}/s.js" data-site="pk_e2e" data-channel="${channel}"></script></head><body>
      <div data-spur-view="SKU-E2E" data-spur-price="49.90" data-spur-currency="EUR" data-spur-stock="1">Tee</div>
      <button data-spur-event="add_to_cart" data-spur-sku="SKU-E2E" data-spur-price="4990">Add to cart</button>
      </body></html>`)
  })
  await new Promise<void>((resolve) => shop.listen(0, 'localhost', resolve))
})

test.afterAll(() => {
  ingest?.kill('SIGINT')
  shop?.close()
  rmSync(dir, { recursive: true, force: true })
})

test('a storefront visit lands in ClickHouse, cookieless until consent', async ({ page }) => {
  const { port } = shop.address() as AddressInfo
  const beacon = () => page.waitForRequest((request) => request.url() === `${ingestURL}/e`)

  // A decision applies to events still queued, so let the pre-consent
  // batches leave first.
  let sent = beacon()
  await page.goto(`http://localhost:${port}/shop/tee?utm_source=newsletter&utm_medium=email`)
  await sent

  sent = beacon()
  await page.getByRole('button', { name: 'Add to cart' }).click()
  await page.evaluate(() => window.spur('search', { query: 'mail jane@example.com', results: 0 }))
  await sent

  await page.evaluate(() => {
    window.spur('consent', 'granted')
    window.spur('purchase', { value: 9980, currency: 'EUR', lines: [{ sku: 'SKU-E2E', qty: 2, price: 4990 }] })
  })
  await setVisibility(page, 'hidden')

  await expect
    .poll(async () => (await rows()).map((row) => row.event_name).sort(), { timeout: 15_000 })
    .toEqual(['add_to_cart', 'engagement', 'page_view', 'product_view', 'purchase', 'search'])

  const byName = Object.fromEntries((await rows()).map((row) => [row.event_name, row]))
  const sessions = new Set(Object.values(byName).map((row) => row.session_id))
  expect(sessions.size).toBe(1)
  expect(byName.page_view.session_id).not.toBe('0')

  expect(byName.page_view).toMatchObject({
    path: '/shop/tee',
    landing_path: '/shop/tee',
    utm_source: 'newsletter',
    acquisition: 'email',
    browser: 'Chrome',
    device: 'desktop',
  })
  for (const name of ['page_view', 'product_view', 'add_to_cart', 'search']) {
    expect(byName[name], name).toMatchObject({ consent_level: 'anonymous', visitor_id: '0' })
  }
  expect(Number(byName.page_view.ttfb_ms)).toBeGreaterThan(0)
  expect(byName.product_view).toMatchObject({ sku: 'SKU-E2E', price_cents: 4990, currency: 'EUR', stock: 'in_stock' })
  expect(byName.add_to_cart).toMatchObject({ sku: 'SKU-E2E', price_cents: 4990, quantity: 1 })
  expect(byName.search.search_query).not.toContain('jane@example.com')

  expect(byName.purchase).toMatchObject({ consent_level: 'full', value_cents: '9980', line_skus: ['SKU-E2E'], line_quantities: [2] })
  expect(byName.purchase.visitor_id).not.toBe('0')
  expect(byName.purchase.acquisition).toBe('email')
  expect(byName.engagement).toMatchObject({ consent_level: 'full', visitor_id: byName.purchase.visitor_id })
  expect(Number(byName.engagement.engaged_ms)).toBeGreaterThan(0)
})

type Row = Record<string, unknown> & { event_name: string; session_id: string; visitor_id: string }

async function rows(): Promise<Row[]> {
  const url = new URL(clickhouseURL!)
  const http = new URL(`http://${url.hostname}:${process.env.SPUR_E2E_CLICKHOUSE_HTTP_PORT ?? 8123}/`)
  http.searchParams.set('database', url.pathname.slice(1) || 'default')
  http.searchParams.set('param_site', String(siteID))
  http.searchParams.set('param_channel', channel)
  http.searchParams.set('output_format_json_quote_64bit_integers', '1')

  const response = await fetch(http, {
    method: 'POST',
    headers: { 'X-ClickHouse-User': decodeURIComponent(url.username || 'default'), 'X-ClickHouse-Key': decodeURIComponent(url.password) },
    body: 'SELECT * FROM events WHERE site_id = {site:UInt32} AND channel = {channel:String} FORMAT JSONEachRow',
  })
  if (!response.ok) throw new Error(await response.text())

  return (await response.text()).split('\n').filter(Boolean).map((line) => JSON.parse(line))
}

function freePort() {
  return new Promise<number>((resolve) => {
    const server = createNetServer().listen(0, '127.0.0.1', () => {
      const { port } = server.address() as AddressInfo
      server.close(() => resolve(port))
    })
  })
}
