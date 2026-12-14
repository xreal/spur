import { test as base, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'

export interface SpurEvent {
  name: string
  time: number
  url: string
  [key: string]: unknown
}

export interface Beacon {
  path: string
  contentType: string
  site: string
  sent: number
  consent?: boolean
  channel?: string
  events: SpurEvent[]
}

interface PageOptions {
  head?: string
  attributes?: string
}

// A hermetic fake shop: serves fixture pages and the built bundle, and records
// every POST the tracker sends.
export class Shop {
  readonly beacons: Beacon[] = []
  private readonly pages = new Map<string, string>()
  private readonly script = readFileSync(new URL('../dist/spur.js', import.meta.url))
  private readonly server = createServer((request, response) => this.handle(request, response))

  async start() {
    await new Promise<void>((resolve) => this.server.listen(0, resolve))
  }

  stop() {
    this.server.close()
  }

  url(path = '/') {
    return `http://localhost:${this.port}${path}`
  }

  // Same server, different host: what the tracker must treat as another site.
  foreignUrl(path = '/') {
    return `http://127.0.0.1:${this.port}${path}`
  }

  private get port() {
    return (this.server.address() as AddressInfo).port
  }

  page(body: string, { head = '', attributes = '' }: PageOptions = {}) {
    const path = `/shop/${this.pages.size + 1}`
    this.pages.set(
      path,
      `<!doctype html><html><head><meta charset="utf-8"><title>Shop</title>${head}` +
        `<script defer src="/s.js" data-site="pk_test" ${attributes}></script></head><body>${body}</body></html>`,
    )
    return this.url(path)
  }

  events(name?: string) {
    const events = this.beacons.flatMap((beacon) => beacon.events)
    return name ? events.filter((event) => event.name === name) : events
  }

  names() {
    return this.events().map((event) => event.name)
  }

  private handle(request: IncomingMessage, response: ServerResponse) {
    const path = request.url!.split('?')[0]

    if (request.method === 'POST') return this.record(request, response, path)
    if (path === '/s.js') return response.writeHead(200, { 'content-type': 'text/javascript' }).end(this.script)

    // A small delay keeps the landing page's ttfb measurably above zero.
    setTimeout(() => {
      response.writeHead(200, { 'content-type': 'text/html' }).end(this.pages.get(path) ?? '<!doctype html><title>Elsewhere</title>')
    }, 20)
  }

  private record(request: IncomingMessage, response: ServerResponse, path: string) {
    let body = ''
    request.on('data', (chunk) => (body += chunk))
    request.on('end', () => {
      this.beacons.push({ path, contentType: request.headers['content-type'] ?? '', ...JSON.parse(body) })
      response.writeHead(204).end()
    })
  }
}

// Headless tabs never really hide, so emulate what the browser reports when they do.
export async function setVisibility(page: Page, state: 'hidden' | 'visible') {
  await page.evaluate((state) => {
    Object.defineProperty(document, 'visibilityState', { value: state, configurable: true })
    document.dispatchEvent(new Event('visibilitychange'))
  }, state)
}

export const test = base.extend<{ shop: Shop }>({
  shop: async ({}, use) => {
    const shop = new Shop()
    await shop.start()
    await use(shop)
    shop.stop()
  },
})

export { expect } from '@playwright/test'

declare global {
  interface Window {
    spur: (...args: unknown[]) => void
  }
}
