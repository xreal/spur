import { expect, test } from './shop'

test('the landing page view carries url, referrer and ttfb in a text/plain batch', async ({ page, shop }) => {
  const url = `${shop.page('<h1>Home</h1>')}?utm_source=google&gclid=abc`
  await page.goto(url, { referer: 'http://search.example/' })

  await expect.poll(() => shop.names()).toEqual(['page_view'])
  const [beacon] = shop.beacons
  expect(beacon.path).toBe('/e')
  expect(beacon.contentType).toMatch(/^text\/plain/)
  expect(beacon.site).toBe('pk_test')
  expect(Math.abs(beacon.sent - Date.now())).toBeLessThan(10_000)
  expect(beacon).not.toHaveProperty('consent')
  expect(beacon).not.toHaveProperty('channel')

  const [pageView] = beacon.events
  expect(pageView).toMatchObject({ name: 'page_view', url, referrer: 'http://search.example/' })
  expect(pageView.time).toBeLessThanOrEqual(beacon.sent)
  expect(pageView.ttfb).toBeGreaterThan(0)
})

test('spa route changes are page views, hash-only changes are not', async ({ page, shop }) => {
  const landing = shop.page('<h1>App</h1>')
  await page.goto(landing)
  await expect.poll(() => shop.names()).toEqual(['page_view'])

  await page.waitForTimeout(50)
  await page.evaluate(() => history.pushState({}, '', '/app/products?page=2'))
  await page.evaluate(() => {
    history.pushState({}, '', '#reviews')
    location.hash = 'specs'
    history.replaceState({}, '', location.href)
  })
  await page.evaluate(() => history.go(-3))
  await expect.poll(() => shop.events('page_view')).toHaveLength(3)
  await page.evaluate(() => window.spur('sentinel'))
  await expect.poll(() => shop.names()).toContain('sentinel')

  const pageViews = shop.events('page_view')
  expect(pageViews.map((event) => event.url)).toEqual([landing, shop.url('/app/products?page=2'), landing])
  expect(pageViews[1]).not.toHaveProperty('referrer')
  expect(pageViews[1]).not.toHaveProperty('ttfb')

  // The landing page's engagement is closed out before the next page view, under its own url.
  const names = shop.names()
  expect(names.indexOf('engagement')).toBe(names.indexOf('page_view', 1) - 1)
  expect(shop.events('engagement')[0].url).toBe(landing)
})

test('the fragment never leaves the page, where shops keep secrets such as order access codes', async ({ page, shop }) => {
  const checkout = shop.page('<h1>Checkout</h1>')
  await page.goto(`${checkout}#step=address`)
  await page.evaluate(() => history.pushState({}, '', '/orders?order=ord_K#access=SECRET'))
  await page.evaluate(() => window.spur('sentinel'))
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect.poll(() => shop.names()).toContain('sentinel')

  expect(shop.events('page_view').map((event) => event.url)).toEqual([checkout, shop.url('/orders?order=ord_K')])
  expect(JSON.stringify(shop.beacons)).not.toContain('SECRET')
})

test('a page restored from the back-forward cache is a new page view', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>'))
  await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })))

  await expect.poll(() => shop.events('page_view')).toHaveLength(2)
})

test('spur("pageview") records a manual page view', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>'))
  await page.evaluate(() => window.spur('pageview'))

  await expect.poll(() => shop.events('page_view')).toHaveLength(2)
})
