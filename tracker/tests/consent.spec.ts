import { expect, test } from './shop'

test('consent is unknown until the visitor decides', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>'))

  await expect.poll(() => shop.beacons).toHaveLength(1)
  expect(shop.beacons[0]).not.toHaveProperty('consent')
})

test('granting consent flushes queued events with consent: true', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>'))
  await expect.poll(() => shop.beacons).toHaveLength(1)

  await page.evaluate(() => {
    window.spur('add_to_cart', { sku: 'SKU-1' })
    window.spur('consent', 'granted')
    window.spur('begin_checkout')
  })

  await expect.poll(() => shop.beacons).toHaveLength(3)
  expect(shop.beacons[1]).toMatchObject({ consent: true, events: [{ name: 'add_to_cart' }] })
  expect(shop.beacons[2]).toMatchObject({ consent: true, events: [{ name: 'begin_checkout' }] })
})

test('denying consent sends consent: false', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>'))
  await page.evaluate(() => window.spur('consent', 'denied'))

  await expect.poll(() => shop.beacons).toHaveLength(1)
  expect(shop.beacons[0].consent).toBe(false)
})

test('global privacy control keeps the visitor cookieless even after granting', async ({ page, shop }) => {
  await page.addInitScript(() => Object.defineProperty(Navigator.prototype, 'globalPrivacyControl', { get: () => true }))
  await page.goto(shop.page('<h1>Home</h1>'))
  await page.evaluate(() => {
    window.spur('consent', 'granted')
    window.spur('add_to_cart')
  })

  await expect.poll(() => shop.names()).toEqual(['page_view', 'add_to_cart'])
  for (const beacon of shop.beacons) expect(beacon).not.toHaveProperty('consent')
})

test('consent queued before load applies to the landing page view', async ({ page, shop }) => {
  const stub = `<script>
    window.spur = function () { (spur.q = spur.q || []).push(arguments) }
    spur('consent', 'granted')
  </script>`
  await page.goto(shop.page('<h1>Home</h1>', { head: stub }))

  await expect.poll(() => shop.beacons).toHaveLength(1)
  expect(shop.beacons[0]).toMatchObject({ consent: true, events: [{ name: 'page_view' }] })
})

test('follows Cookiebot statistics consent', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>'))
  await expect.poll(() => shop.beacons).toHaveLength(1)

  await page.evaluate(() => {
    Object.assign(window, { Cookiebot: { hasResponse: true, consent: { statistics: true } } })
    dispatchEvent(new Event('CookiebotOnAccept'))
    window.spur('add_to_cart')
  })
  await expect.poll(() => shop.beacons).toHaveLength(2)
  expect(shop.beacons[1].consent).toBe(true)

  await page.evaluate(() => {
    Object.assign(window, { Cookiebot: { hasResponse: true, consent: { statistics: false } } })
    dispatchEvent(new Event('CookiebotOnDecline'))
    window.spur('add_to_cart')
  })
  await expect.poll(() => shop.beacons).toHaveLength(3)
  expect(shop.beacons[2].consent).toBe(false)
})

test('follows Shopify customer privacy consent', async ({ page, shop }) => {
  const shopify = `<script>
    window.Shopify = { customerPrivacy: { analyticsProcessingAllowed: () => true } }
  </script>`
  await page.goto(shop.page('<h1>Home</h1>', { head: shopify }))
  await expect.poll(() => shop.beacons).toHaveLength(1)
  expect(shop.beacons[0].consent).toBe(true)

  await page.evaluate(() => {
    document.dispatchEvent(new CustomEvent('visitorConsentCollected', { detail: { analyticsAllowed: false } }))
    window.spur('add_to_cart')
  })
  await expect.poll(() => shop.beacons).toHaveLength(2)
  expect(shop.beacons[1].consent).toBe(false)
})
