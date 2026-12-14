import { expect, setVisibility, test } from './shop'

const googlebot = 'Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)'
const headless = 'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/141.0.0.0 Safari/537.36'
const cubotPhone = 'Mozilla/5.0 (Linux; Android 12; CUBOT_X50) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Mobile Safari/537.36'

const queueStub = `<script>
  window.spur = window.spur || function () { (spur.q = spur.q || []).push(arguments) }
  spur('newsletter_signup')
</script>`

for (const [client, setup] of [
  ['a webdriver-controlled browser', { webdriver: true }],
  ['Googlebot', { userAgent: googlebot }],
  ['headless Chrome', { userAgent: headless }],
] as const) {
  test.describe(client, () => {
    if ('userAgent' in setup) test.use({ userAgent: setup.userAgent })

    test(`${client} sends nothing, and the shop's spur() calls still work`, async ({ page, shop }) => {
      const errors: string[] = []
      page.on('pageerror', (error) => errors.push(error.message))
      if ('webdriver' in setup) {
        await page.addInitScript(() => Object.defineProperty(Navigator.prototype, 'webdriver', { get: () => true }))
      }

      await page.goto(shop.page('<button data-spur-event="add_to_cart">Add</button>', { head: queueStub }))
      await page.evaluate(() => window.spur('add_to_cart', { sku: 'SKU-1' }))
      await page.click('button')
      await setVisibility(page, 'hidden')
      // Nothing to wait for when nothing is sent: give a beacon time to show up.
      await page.waitForTimeout(500)

      expect(shop.beacons).toEqual([])
      expect(errors).toEqual([])
    })
  })
}

test.describe('a Cubot phone', () => {
  test.use({ userAgent: cubotPhone })

  test('is a shopper, not a bot', async ({ page, shop }) => {
    await page.goto(shop.page('<h1>Home</h1>'))
    await expect.poll(() => shop.names()).toEqual(['page_view'])
  })
})
