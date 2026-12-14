import { expect, test } from './shop'

test('coexists with a host that patches history and throws in its own listeners', async ({ page, shop }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))

  const host = `<script>
    const pushState = history.pushState
    history.pushState = function (...args) {
      window.hostPushes = (window.hostPushes || 0) + 1
      return pushState.apply(this, args)
    }
    addEventListener('click', () => { throw new Error('host bug') })
  </script>`
  await page.goto(shop.page('<button data-spur-event="add_to_cart">Add</button>', { head: host }))

  // Another script wrapping history after us must not break either.
  await page.evaluate(() => {
    const ours = history.pushState
    history.pushState = function (...args) {
      return ours.apply(this, args)
    }
  })
  await page.evaluate(() => history.pushState({}, '', '/next'))
  await page.click('button')

  await expect.poll(() => shop.names()).toEqual(['page_view', 'engagement', 'page_view', 'add_to_cart'])
  expect(await page.evaluate(() => (window as unknown as { hostPushes: number }).hostPushes)).toBe(1)
  expect(errors).toEqual(['host bug'])
})

test('degrades quietly when browser APIs are missing or locked down', async ({ page, shop }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.addInitScript(() => {
    Object.defineProperty(history, 'pushState', { value: history.pushState, writable: false })
    Object.assign(window, { PerformanceObserver: undefined })
  })

  await page.goto(shop.page('<h1>Home</h1>'))
  await page.waitForTimeout(100)
  await page.goto(shop.url('/elsewhere'))

  await expect.poll(() => shop.names()).toEqual(['page_view', 'engagement'])
  expect(shop.events('engagement')[0]).not.toHaveProperty('cls')
  expect(errors).toEqual([])
})

test('never writes cookies or browser storage', async ({ page, shop }) => {
  await page.goto(
    shop.page(`
      <div data-spur-view="SKU-1"></div>
      <button data-spur-event="add_to_cart" data-spur-sku="SKU-1">Add</button>
    `),
  )
  await page.click('button')
  await page.evaluate(() => {
    window.spur('consent', 'granted')
    history.pushState({}, '', '/checkout')
    window.spur('purchase', { value: 4990 })
  })
  await expect.poll(() => shop.names()).toContain('purchase')

  const storage = await page.evaluate(async () => ({
    cookie: document.cookie,
    localStorage: localStorage.length,
    sessionStorage: sessionStorage.length,
    indexedDB: (await indexedDB.databases()).length,
  }))
  expect(storage).toEqual({ cookie: '', localStorage: 0, sessionStorage: 0, indexedDB: 0 })
})
