# spur.js

The browser SDK: zero dependencies, never throws into the host page, and stays under a hard **5 KB gzipped** budget (`npm run size` fails the build above 5,120 bytes).

```sh
npm install
npm run build   # type-check, then bundle src/ into dist/spur.js (embedded by the Go ingest)
npm run size    # gzip -9 size check
npm test        # Playwright against a hermetic local shop
```

## Install

```html
<script defer src="https://ingest.example.com/s.js" data-site="pk_live_abc"></script>
```

| Attribute      | Purpose                                                                               |
| -------------- | ------------------------------------------------------------------------------------- |
| `data-site`    | Required site key.                                                                    |
| `data-api`     | Endpoint override, e.g. `/s/e` for a same-origin proxy. Default: script origin + `/e`. |
| `data-channel` | Sales channel or storefront, e.g. `de`.                                               |

## Automatic

- `page_view` on load (with `referrer` and `ttfb`) and on SPA route changes (`pushState`, `replaceState`, `popstate`, back-forward cache restores). Hash-only changes are ignored. UTMs and click ids are parsed server-side from `url`.
- `engagement` when the tab hides, the page unloads, or before the next SPA page view: visible and focused time (`engaged`, ms), max `scroll` depth (%), and once per hard load `lcp`, `inp` (longest interaction) and `cls`.
- `outbound_click` with `props.domain` for http(s) links to another host.
- Nothing at all for unmistakable automation: `navigator.webdriver` (Selenium, Puppeteer, Playwright) or a crawler User-Agent (`Googlebot/`, `HeadlessChrome`, `Lighthouse`, ...). `spur()` stays callable so the shop's own calls never throw. Deliberately narrow: a false positive silently loses a shopper.

## Declarative attributes

```html
<div data-spur-view="SKU-123" data-spur-price="4990" data-spur-currency="EUR" data-spur-stock="1"></div>

<button data-spur-event="add_to_cart" data-spur-sku="SKU-123" data-spur-price="4990">Add to cart</button>
<form data-spur-event="begin_checkout" data-spur-shipping-method="dhl_express">...</form>
```

- `data-spur-view` sends `product_view` with `sku` plus the element's other `data-spur-*` attributes, once per SKU per page view.
- `data-spur-event` sends the named event on click (on submit for a `<form>`). Every other `data-spur-*` attribute becomes a key, kebab-case to snake_case (`data-spur-shipping-method` becomes `shipping_method`). Values are sent as strings.

## JavaScript API

```js
spur('add_to_cart', { sku: 'SKU-123', variant: 'L-BLK', price: 4990, qty: 1 })
spur('newsletter_signup', { placement: 'footer' }) // unknown keys are folded into props by the server
spur('configurator_done', { value: 42.5 })          // a custom event's one measure, in any unit
spur('quote_request', { value: '1250.00', currency: 'EUR' })
spur('pageview')                                   // only for routers that do not use the History API
spur('consent', 'granted')                         // or 'denied'
```

Event names must match `[a-z][a-z0-9_]{0,63}`; anything else is ignored. A payload never overrides `name`, `time` or `url`. A custom event may carry one `value`: with a `currency` it is money (a decimal in major units, an integer in minor units, as for purchases), without one it is kept in hundredths, so `42.5` seconds stays 42.5. A value of `0` counts as none. Each prop of a custom event keeps at most 50 distinct values per day; further values are stored as `(other)`, so free text never becomes a dimension. Calls made before the script loads are replayed when it does:

```html
<script>window.spur = window.spur || function () { (spur.q = spur.q || []).push(arguments) }</script>
```

## Consent

By default the tracker is cookieless (Tier 1): it never touches cookies, `localStorage`, `sessionStorage` or IndexedDB, and keeps consent in memory only. After `spur('consent', 'granted')` every batch carries `consent: true` and the server sets its own `HttpOnly` visitor cookie (Tier 2); `'denied'` sends `consent: false` so the server can expire it. Both flush the queue immediately. Visitors sending Global Privacy Control stay in Tier 1 regardless.

Built-in adapters follow Cookiebot (statistics category) and Shopify Customer Privacy (`analyticsAllowed`) automatically.

## Wire contract

Events are queued and sent as one batch 400 ms after the first, at 25 events, or immediately when the page hides. Each batch is a JSON string sent with `navigator.sendBeacon` (falling back to `fetch` with `keepalive`), so it travels as `text/plain` without a CORS preflight.

```jsonc
{
  "site": "pk_live_abc",
  "sent": 1765400000000,   // client clock at send, for skew correction
  "consent": true,         // only once known
  "channel": "de",         // only with data-channel
  "events": [{ "name": "page_view", "time": 1765399999000, "url": "https://shop.com/p/x", "referrer": "https://google.com/", "ttfb": 120 }]
}
```

Absent fields are omitted. Codename-bearing strings (the `spur` global, the `data-spur-` prefix) live in `src/brand.ts`.
