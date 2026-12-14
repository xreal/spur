import { expect, test } from './shop'

test('data-spur-view reports each product once per page view', async ({ page, shop }) => {
  await page.goto(
    shop.page(`
      <div data-spur-view="SKU-1" data-spur-price="49.90" data-spur-currency="EUR" data-spur-stock="0" data-spur-category="Shoes"></div>
      <div data-spur-view="SKU-1"></div>
      <div data-spur-view="SKU-2" data-spur-variant="L-BLK" data-spur-brand="Acme"></div>
    `),
  )

  await expect.poll(() => shop.events('product_view')).toHaveLength(2)
  const [first, second] = shop.events('product_view')
  expect(first).toMatchObject({ sku: 'SKU-1', price: '49.90', currency: 'EUR', stock: '0', category: 'Shoes' })
  expect(second).toMatchObject({ sku: 'SKU-2', variant: 'L-BLK', brand: 'Acme' })
  expect(first).not.toHaveProperty('view')

  await page.evaluate(() => history.pushState({}, '', '/next'))
  await expect.poll(() => shop.events('product_view')).toHaveLength(4)
})

test('data-spur-event reports clicks with snake_case keys', async ({ page, shop }) => {
  await page.goto(
    shop.page(`
      <button data-spur-event="add_to_cart" data-spur-sku="SKU-1" data-spur-qty="2" data-spur-shipping-method="dhl_express">
        <span>Add to cart</span>
      </button>
    `),
  )
  await page.click('span')

  await expect.poll(() => shop.events('add_to_cart')).toHaveLength(1)
  const [event] = shop.events('add_to_cart')
  expect(event).toMatchObject({ sku: 'SKU-1', qty: '2', shipping_method: 'dhl_express', url: page.url() })
  expect(event).not.toHaveProperty('event')
})

test('data-spur-event on a form reports its submit, not the button click', async ({ page, shop }) => {
  await page.goto(
    shop.page(`
      <form data-spur-event="begin_checkout" data-spur-value="9980" onsubmit="event.preventDefault()">
        <button>Checkout</button>
      </form>
    `),
  )
  await page.click('button')
  await page.evaluate(() => window.spur('sentinel'))

  await expect.poll(() => shop.names()).toContain('sentinel')
  expect(shop.events('begin_checkout')).toEqual([expect.objectContaining({ value: '9980' })])
})

test('outbound link clicks report the foreign domain without holding up navigation', async ({ page, shop }) => {
  await page.goto(
    shop.page(`
      <a id="inside" href="/about" onclick="event.preventDefault()">About</a>
      <a id="mail" href="mailto:hello@example.com" onclick="event.preventDefault()">Mail</a>
      <a id="outside" href="${shop.foreignUrl('/partner')}">Partner</a>
    `),
  )
  await page.click('#inside')
  await page.click('#mail')
  await page.click('#outside')
  await page.waitForURL(shop.foreignUrl('/partner'))

  await expect.poll(() => shop.events('outbound_click')).toHaveLength(1)
  expect(shop.events('outbound_click')[0].props).toEqual({ domain: '127.0.0.1' })
})
