<div align="center">

<img src="public/mark.svg" width="72" height="72" alt="">

# Spur

**Shop analytics from the first click to the last refund.**

Self-hosted, cookieless by default, and fast on a €5 server.

[Website](https://spur.ws) · [Live demo](https://spur.ws/demo) · [Install](#install) · [API](#rest-api) · [Security](SECURITY.md)

<br>

<img src=".github/assets/overview-light.png" alt="Spur's overview: net sales, orders, conversion rate and visitors for the last 30 days, compared with the 30 days before" width="100%">

</div>

<br>

Most analytics tools count what the browser reports. Spur counts what your shop confirms. It joins the visitor's path through the storefront with signed order and refund events from your shop system, so the number on top is the money that actually stayed: **100 € ordered, 30 € refunded, 70 € net.** Even when the buyer never saw the thank-you page.

## Why Spur

|     |     |
| --- | --- |
| 💶 **Revenue from the shop, not the browser** | Orders and refunds arrive as signed server events and are booked exactly once, however often the shop retries. Ad blockers can't lose a sale. |
| 🔎 **Demand you would otherwise miss** | Searches that found nothing, sold-out products people keep opening, and the steps where carts get abandoned, with the revenue each one costs. |
| 🍪 **Cookieless until consent** | The baseline never touches cookies or local storage and never stores an IP address. With consent, a first-party cookie recognizes returning customers. Global Privacy Control is respected. |
| 🖥️ **Your server, your data** | One command installs everything on a Linux server you own. No external analytics service, no Kafka, no Kubernetes. Nothing calls home. |
| ⚡ **Small server, big shop** | A plain Go collector answers in well under a millisecond and writes to ClickHouse in batches. One node handles 5 million visitors a day; a 4 GB server runs a busy shop. |
| 🔔 **Told when it matters** | Uptime and certificate checks, missing orders, conversion drops. Alerts go to email, Slack or your own signed webhook, plus a weekly digest. |
| 🧩 **Open to your tools** | A REST API, an MCP server for AI assistants, CSV imports for ad spend and costs, and read-only share links for people outside the team. |

<br>

<div align="center">
<img src=".github/assets/products-dark.png" alt="Spur's products screen in dark mode: product views, add-to-carts and sales, with the share of views that hit sold-out stock" width="100%">
</div>

## Install

On a fresh Linux server with a [domain pointing at it](#point-a-domain-at-your-server):

```shell
sudo bash -c "$(curl -fsSL https://get.spur.ws)"
```

The installer checks the server, installs Docker if needed, verifies DNS, generates every secret, sets up both databases, gets an HTTPS certificate and prints a one-time setup code. Open the address it shows, create the first account, add your shop and paste one script tag. The page turns green when the first visit arrives.

<details>
<summary><b>What you need</b></summary>

<br>

- A Linux server with Docker support (Ubuntu 22.04, 24.04 and 26.04 and Debian 12 and 13 are tested), x86-64 or ARM64.
- 4 GB of memory for a busy shop (2 GB works), 20 GB of disk or more.
- A domain or subdomain such as `insights.myshop.com` with an A record pointing at the server. Behind Cloudflare, set it to *DNS only* so the certificate can be issued.
- Ports 80 and 443 reachable and free.

Piped into `bash`, the installer can't ask questions, so name the domain. For provisioning scripts, pass everything up front and it never asks:

```shell
curl -fsSL https://get.spur.ws | sudo bash -s -- --domain insights.myshop.com --yes
```

`--version`, `--image`, `--dir` and `--skip-dns` change what and where it installs. Running it again is safe. Read it first: [deploy/install.sh](deploy/install.sh).

</details>

### Point a domain at your server

Spur needs its own address, usually a subdomain of your shop such as `insights.myshop.com`. Where your domain's DNS is managed, add one record:

| Type | Name | Value |
| --- | --- | --- |
| `A` | `insights` (the part before your domain) | your server's public IPv4 address |

The installer prints exactly these values when the record is missing. Most providers apply it within minutes; some take up to an hour.

| Provider | Where to add it |
| --- | --- |
| Cloudflare | *DNS → Records → Add record*. Set the proxy status to **DNS only** (grey cloud), or the certificate can't be issued. [Guide](https://developers.cloudflare.com/dns/manage-dns-records/how-to/create-dns-records/) |
| IONOS | *Domains →* gear icon at the domain *→ DNS → Add record*. [Guide](https://www.ionos.de/hilfe/domains/ip-adresse-konfigurieren/domain-mit-statischer-ip-adresse-verbinden/) |
| STRATO | *Domains → Domainverwaltung →* gear icon at the domain *→ DNS → A-Record*. [Guide](https://www.strato.de/faq/domains/wie-kann-ich-bei-strato-meine-dns-eintraege-verwalten/) |
| Hetzner | *Hetzner Console →* your project *→ DNS →* your zone *→ Add record*. [Guide](https://docs.hetzner.com/networking/dns/getting-started/adding-records/) |
| GoDaddy | *Domain Portfolio →* your domain *→ DNS → Add New Record*. [Guide](https://www.godaddy.com/help/add-an-a-record-19238) |
| Namecheap | *Domain List → Manage → Advanced DNS → Add New Record*. [Guide](https://www.namecheap.com/support/knowledgebase/article.aspx/319/2237/how-can-i-set-up-an-a-address-record-for-my-domain/) |

Check it from your own computer with `dig +short insights.myshop.com`: it should answer with the server's address.

<details>
<summary><b>Looking after it</b></summary>

<br>

```text
$ spur status

  Spur 1.0.0
  https://insights.myshop.com

  ● App             Healthy
  ● Ingest          Healthy
  ● ClickHouse      Healthy
  ● Worker          Running
  ● Scheduler       Running
  ● HTTPS           Healthy
```

| Command | Does |
| --- | --- |
| `spur status` | What runs, how much it counts, whether an update waits |
| `spur doctor` | Checks services, DNS, HTTPS, disk, buffered events, GeoIP, clock, email and backups, and names the next step for every problem |
| `spur update [version]` | Backs up, then moves to the latest or the given version. Major versions only with `--major`. |
| `spur backup` / `spur restore [name]` | Settings, accounts and analytics in one backup, and back to any of them |
| `spur logs [service]` | Follows `app`, `ingest`, `worker`, `scheduler`, `clickhouse`, `caddy` or `migrate` |
| `spur setup-code` | Shows the first account's setup address and code again |
| `spur agent [--remove]` | Installs or updates the [server agent](#watch-your-servers) on this server |
| `spur console <command>` | Runs an app command, such as `user:password you@shop.com` |

Everything lives in `/opt/spur`. All services run from one image (`ghcr.io/xreal/spur`), so the app and the collector are always the same version. Email is optional: set `MAIL_*` in `/opt/spur/.env` (SMTP, Resend, SES or Cloudflare) and run `spur restart`.

</details>

### Connect a shop

Put the script from the shop's *Connect shop* page into the `<head>` of every page:

```html
<script defer src="https://insights.myshop.com/s.js" data-site="pk_..."></script>
```

It is under 5 KB, loads after the page, can never throw into your storefront and sets nothing until a visitor consents. Page views, engagement, Core Web Vitals and outbound clicks are tracked on their own. Products and actions take one attribute or one call:

```html
<div data-spur-view="SKU-123" data-spur-price="4990" data-spur-currency="EUR"></div>
<button data-spur-event="add_to_cart" data-spur-sku="SKU-123">Add to cart</button>
```

```js
spur('add_to_cart', { sku: 'SKU-123', price: 4990, qty: 1 })
spur('consent', 'granted') // or 'denied'; Cookiebot and Shopify Customer Privacy are followed automatically
```

Revenue comes from signed webhooks. **OrbCart** is supported today (RFC 9421 signatures verified against your shop's JWKS), and the storefront of **OrbCommerce** speaks Spur out of the box. The full tracker reference is in [tracker/README.md](tracker/README.md).

### Watch your servers

A small agent tells Spur how the servers behind your shop are doing: CPU, load and steal, memory, swap and OOM kills, pressure stalls, disk and network traffic, the space left on every filesystem, what each Docker container uses, and systemd services that failed. It measures every 5 seconds and reports once a minute. It is one static binary without root rights, and it never reads process lists, command lines or user names.

On the server Spur itself runs on:

```shell
sudo spur agent
```

On any other Linux server with systemd and `curl`, add it under *Servers & jobs* (or with `spur console server:add web-1`) to get its token, then:

```shell
curl -fsSL https://github.com/xreal/spur/releases/latest/download/spur-agent-$(uname -m).tar.gz | tar -xz
sudo ./spur-agent/install.sh https://insights.myshop.com
```

*Servers & jobs* shows how each server does now, its last 24 hours to 30 days, its containers, and when its disks will be full. Alerts tell you when a server goes silent, runs out of disk or memory, stalls, has a failed service or a container that keeps restarting, or sends far more data than it ever does at that time of day. That last one sees volume only: a new backup looks the same as a leak.

<details>
<summary><b>Container names and root</b></summary>

<br>

Only Docker knows what its containers are called and how often they restarted, and access to its socket is as good as root. So the agent never gets it. Where Docker runs, the installer adds a second systemd unit, `spur-agent-containers`, which as root asks Docker that one question once a minute, without network access, and leaves the answer in `/run/spur-agent/containers` for the agent to read. Install with `--no-container-names` to go without: containers then appear by their short IDs, and restarts stay unknown. Per-container figures need cgroup v2, the default since Debian 11 and Ubuntu 22.04.

</details>

### Watch cron jobs, queues and backups

Add a job under *Servers & jobs* and have it call its address when it is done. When the call stays away, you get an alert. This needs no agent:

```shell
0 3 * * *  /opt/backup.sh && curl -fsS -m 10 --retry 5 -o /dev/null https://insights.myshop.com/ping/TOKEN
```

`?value=42` sends a number along, such as the length of a queue, and alerts when it leaves the limits you set. `/start` before the work shows how long it took, and `/fail` reports a failure at once. Whoever knows an address can call it, so treat it like a password.

## How it works

```mermaid
flowchart LR
    browser["🛍️ Storefront<br><code>spur.js</code>"] -- "text/plain beacons" --> ingest["⚡ spur-ingest<br>plain Go, 204 before any I/O"]
    shop["🧾 Shop system"] -- "signed order and refund webhooks" --> app
    ingest -- "batches every second<br>disk buffer while down" --> ch[("ClickHouse<br>events and rollups")]
    app["📊 Spur app<br>Laravel Go + Inertia + React"] -- "reads rollups" --> ch
    app -- "exactly-once ledger" --> ch
    app --- db[("SQLite or Postgres<br>accounts, sites, settings")]
```

- **The collector stays out of the app.** `spur-ingest` is a separate binary with no framework, no database and no I/O in the request. It validates the site from memory, resolves the country, hashes the visit with a salt that changes daily and is never written down, drops the IP address and answers `204`. Sharded buffers flush to ClickHouse every second; while ClickHouse is down, batches go to a compressed write-ahead log and replay on recovery.
- **Every screen reads a rollup.** Materialized views keep hourly and daily aggregates per site, so dashboards answer in milliseconds and raw events can expire on their own schedule.
- **Money is booked once.** Webhooks are deduplicated in the app database inside one transaction, then appended to an `order_ledger` as signed amounts with a deterministic deduplication token. Net revenue is gross minus refunds, whatever the shop retries.

## REST API

`/api/v1` answers with the same figures the screens show. Create a key under *Account → API keys* and send it as a bearer token:

```shell
curl -H "Authorization: Bearer $KEY" https://insights.myshop.com/api/v1/sites
curl -H "Authorization: Bearer $KEY" "https://insights.myshop.com/api/v1/sites/1/summary?from=2026-11-01&to=2026-11-30"
curl -H "Authorization: Bearer $KEY" "https://insights.myshop.com/api/v1/sites/1/sources?by=campaigns&limit=20"
```

<details>
<summary><b>Routes, limits and imports</b></summary>

<br>

| Route | Answers |
| --- | --- |
| `GET /api/v1/sites` | The key's shops with currency, time zone and role |
| `GET /api/v1/metrics` | The metric catalog: ids, units, dimensions and longest period |
| `GET /api/v1/sites/{id}/…` | `summary`, `sources`, `pages`, `searches`, `events`, `audience`, `products`, `sales`, `live` and `metric` |
| `PUT /api/v1/sites/{id}/datasets/{dataset}` | Imports `ad_spend`, `product_costs` or `targets` |
| `DELETE /api/v1/sites/{id}/datasets/{dataset}?from=&to=` | Removes a dataset's rows for a range of days |

Reports take `from` and `to` as days in the shop's time zone (the last 30 completed days by default, at most 90). Money is in minor units of the shop's currency. A key sees exactly the shops its user belongs to; only keys made to import, owned by a shop admin, may write. Each key may ask 600 times a minute, `X-RateLimit-Remaining` counts down and `429` comes with `Retry-After`.

</details>

### MCP

`POST /mcp` lets AI assistants read your shop over the Model Context Protocol, with the same key:

```shell
claude mcp add --transport http spur https://insights.myshop.com/mcp --header "Authorization: Bearer $KEY"
```

The tools mirror the API (`get_summary`, `get_sources`, `get_products`, `get_sales`, `query_metric` and more) and are all read-only.

## Develop

You need Go, Node and Docker.

```shell
cp .env.example .env
go run . key:generate
go run . migrate                 # SQLite at storage/database.sqlite
npm install
docker compose up -d clickhouse
go run . clickhouse:migrate
laravel dev                      # app, queue worker and Vite on http://127.0.0.1:8000
go run ./cmd/spur-ingest         # collector on 127.0.0.1:8088
```

With `APP_LANDING=true` (the default in `.env.example`) `/` shows the landing page and `/demo` the demo. A self-hosted server opens the dashboard instead.

```shell
go test ./... && go vet ./...                          # contract, collector, write-ahead log, feature tests
go test -run '^$' -bench . -benchmem ./ingest ./pkg/events
docker build --target agent .                          # server agent: its tests, then the binary
npm run check && npm run types:check                   # format, lint and types
cd tracker && npm run build && npm run size && npm test # tracker under its 5 KB budget
```

Set `SPUR_TEST_CLICKHOUSE_URL=clickhouse://default:local@127.0.0.1:9000/default` to run the ClickHouse tests for every rollup and read. Before changing code, read [AGENTS.md](AGENTS.md): it holds the rules the collector, the schema and the privacy guarantees must keep.

Amp orbs run [`.agents/setup`](.agents/setup) before taking a reusable snapshot. The script prepares Go, both npm installs, and Playwright's headless Chromium using the orb's Node.js. It does not create an `.env` file or start services. For app development or ClickHouse integration tests, use the relevant steps above.

<details>
<summary><b>Repository layout</b></summary>

<br>

| Path | Holds |
| --- | --- |
| `cmd/spur-ingest/`, `ingest/` | The collector: plain Go, never inside the app's router |
| `pkg/events/` | The shared event contract, validation and ClickHouse codecs |
| `clickhouse/` | Migrations, materialized views and memory-capped server settings |
| `main.go`, `bootstrap/`, `routes/`, `handlers/`, `analytics/` | The Laravel Go app and its ClickHouse reads |
| `resources/js/` | Inertia + React + TypeScript screens and charts |
| `tracker/` | `spur.js`, the zero-dependency browser script |
| `agent/`, `servers/` | The server agent, written in [Blood](https://blood-lang.org), and what Spur accepts from it |
| `webhooks/` | Signed order and refund events from shop systems |
| `deploy/` | Installer, `spur` command, Compose file and Caddyfile |
| `site/` | The Cloudflare Worker behind spur.ws: landing page, demo and installer address |

</details>

## Releases

A tag `vX.Y.Z` runs every check, builds the image for x86-64 and ARM64, pushes it to `ghcr.io/xreal/spur` and publishes a GitHub release with the installer and the server agent attached. Servers move to it with `spur update`.

## Security

Found a vulnerability? Please report it privately as described in [SECURITY.md](SECURITY.md), not in a public issue.

<br>

<div align="center">
<sub>Built for merchants who want to know what happened in their shop, not just what the browser saw.</sub>
</div>
