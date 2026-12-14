import { expect, setVisibility, test } from './shop'

const tallPage = '<h1>Long read</h1><div style="height: 5000px"></div>'

test('hiding the tab reports engaged time, scroll depth and web vitals', async ({ page, shop }) => {
  await page.goto(shop.page(tallPage))
  await page.waitForTimeout(1100)
  await page.evaluate(() => scrollTo(0, document.body.scrollHeight))
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  await setVisibility(page, 'hidden')

  await expect.poll(() => shop.events('engagement')).toHaveLength(1)
  const [engagement] = shop.events('engagement')
  expect(engagement.url).toBe(page.url())
  expect(engagement.engaged).toBeGreaterThanOrEqual(1000)
  expect(engagement.scroll).toBe(100)
  expect(engagement.lcp).toBeGreaterThan(0)
  expect(engagement.cls).toBe(0)
})

test('web vitals are reported once, engaged time only since the last report', async ({ page, shop }) => {
  await page.goto(shop.page(tallPage))
  await page.waitForTimeout(300)
  await setVisibility(page, 'hidden')
  await setVisibility(page, 'visible')
  await page.waitForTimeout(300)
  await setVisibility(page, 'hidden')

  await expect.poll(() => shop.events('engagement')).toHaveLength(2)
  const [first, second] = shop.events('engagement')
  expect(first).toHaveProperty('cls')
  expect(second).not.toHaveProperty('cls')
  expect(second).not.toHaveProperty('lcp')
  expect(second.engaged).toBeGreaterThanOrEqual(250)
  expect(second.engaged).toBeLessThan(1000)
  expect(second.scroll).toBeGreaterThan(0)
})

test('leaving the page reports engagement exactly once', async ({ page, shop }) => {
  const landing = shop.page(tallPage)
  await page.goto(landing)
  await page.waitForTimeout(300)
  await page.goto(shop.url('/elsewhere'))

  await expect.poll(() => shop.events('engagement')).toHaveLength(1)
  await page.waitForTimeout(500)
  expect(shop.events('engagement')).toHaveLength(1)
  expect(shop.events('engagement')[0].url).toBe(landing)
})
