import { expect, test } from './shop'

const queueStub = `<script>
  window.spur = window.spur || function () { (spur.q = spur.q || []).push(arguments) }
  spur('newsletter_signup', { placement: 'footer' })
  spur('add_to_cart', { sku: 'SKU-123', variant: 'L-BLK', price: 4990, qty: 1, name: 'hijack', time: 1, url: 'https://evil.example/' })
</script>`

test('calls queued before the script loaded are replayed in order', async ({ page, shop }) => {
  const url = shop.page('<h1>Home</h1>', { head: queueStub })
  await page.goto(url)
  await page.evaluate(() => window.spur('search', { query: 'red shoes', results: 0 }))

  await expect.poll(() => shop.names()).toEqual(['page_view', 'newsletter_signup', 'add_to_cart', 'search'])
  const [, signup, addToCart, search] = shop.events()
  expect(signup).toMatchObject({ placement: 'footer', url })
  expect(addToCart).toMatchObject({ name: 'add_to_cart', url, sku: 'SKU-123', price: 4990, qty: 1 })
  expect(addToCart.time).toBeGreaterThan(1)
  expect(search).toMatchObject({ query: 'red shoes', results: 0 })
})

test('invalid calls are ignored silently', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>'))

  await page.evaluate(() => {
    const circular: Record<string, unknown> = {}
    circular.self = circular
    const spur = window.spur as (...args: unknown[]) => unknown
    spur()
    spur(null)
    spur(42)
    spur('Bad Name')
    spur('a'.repeat(65))
    spur('with_circular_payload', circular)
    spur('scalar_payload', 'oops')
    spur('valid_one')
  })

  await expect.poll(() => shop.names()).toEqual(['page_view', 'scalar_payload', 'valid_one'])
  expect(Object.keys(shop.events('scalar_payload')[0]).sort()).toEqual(['name', 'time', 'url'])
})

test('rapid events share one batch, and a full batch goes out at once', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>'))
  await expect.poll(() => shop.beacons).toHaveLength(1)

  await page.evaluate(() => ['one', 'two', 'three'].forEach((name) => window.spur(name)))
  await expect.poll(() => shop.beacons).toHaveLength(2)
  expect(shop.beacons[1].events.map((event) => event.name)).toEqual(['one', 'two', 'three'])

  await page.evaluate(() => {
    for (let i = 0; i < 30; i++) window.spur('burst')
  })
  await expect.poll(() => shop.beacons.slice(2).map((beacon) => beacon.events.length)).toEqual([25, 5])
})

test('the endpoint and channel can be configured on the script tag', async ({ page, shop }) => {
  await page.goto(shop.page('<h1>Home</h1>', { attributes: 'data-api="/s/e" data-channel="de"' }))

  await expect.poll(() => shop.beacons).toHaveLength(1)
  expect(shop.beacons[0]).toMatchObject({ path: '/s/e', channel: 'de' })
})

for (const [scenario, sendBeacon] of [
  ['is missing', 'undefined'],
  ['refuses the payload', '() => false'],
]) {
  test(`falls back to a text/plain fetch when sendBeacon ${scenario}`, async ({ page, shop }) => {
    await page.addInitScript(`Navigator.prototype.sendBeacon = ${sendBeacon}`)
    await page.goto(shop.page('<h1>Home</h1>'))

    await expect.poll(() => shop.names()).toEqual(['page_view'])
    expect(shop.beacons[0].contentType).toMatch(/^text\/plain/)
  })
}

test('loading the script twice does not double count', async ({ page, shop }) => {
  await page.goto(shop.page('<script defer src="/s.js" data-site="pk_test"></script>'))
  await page.evaluate(() => window.spur('sentinel'))

  await expect.poll(() => shop.names()).toEqual(['page_view', 'sentinel'])
})
