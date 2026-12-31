# Working on Spur

Product vision, feature scope and scale targets live in `IDEA.md`, which stays out of the public repository; read it when your checkout has it.

**Spur** *(working codename)* is a self-hostable, e-commerce-first analytics platform built for **maximum business value at minimal infrastructure cost** — running on a €5–10/mo VPS for small shops and handling **5M+ visitors/day on a single Go ingest node + ClickHouse**, without Kubernetes or Kafka.

---

## Skills

- [ai-sdk](https://github.com/laravel/go/blob/v0.7.0/.agents/skills/ai-sdk/SKILL.md) — Use when working with Laravel Go’s AI SDK.
- [upgrading-laravel-go](https://github.com/laravel/go/blob/v0.7.0/.agents/skills/upgrading-laravel-go/SKILL.md) — Use when upgrading `go.laravel.com`.

## Stack & Repository Map

Everything on the backend is **Go** so domain contracts and binary codecs are shared, while the hot ingestion path stays completely isolated from web-framework overhead.

```text
cmd/spur-ingest/    Ingest binary entry (never runs inside laravel.Run)
ingest/             Plain Go event collector (stdlib net/http, zero framework deps)
pkg/events/         Shared Go event contract, validation, privacy helpers, ClickHouse codecs
pkg/brand/          Every string carrying the codename
clickhouse/         SQL migrations, Materialized Views, RAM-tuned config.d/ and users.d/ profiles
main.go, bootstrap/ Laravel Go app entry and options (main.go closes app services on shutdown)
routes/ handlers/   Laravel Go routes and resource handlers
models/ database/   Models, relational migrations (SQLite default, Postgres registered)
services/           App services built once at startup (ClickHouse Analytics pool)
analytics/          ClickHouse rollup reads for the app (clickhouse-go/v2)
resources/js/       Inertia.js React + TypeScript + Tailwind + @tanstack/charts UI
tracker/            Zero-dependency TS source compiled to < 5 KB gzipped spur.js
edge/cloudflare/    Optional Cloudflare Worker (WAF/bot pre-filter, signed GeoIP proxy)
agent/              Server agent in Blood: static binary, no root, no sockets of its own
servers/            Wire format of the agent's reports and what of it is believed
deploy/             Installer, `spur` CLI, Docker Compose, Caddyfile (never Kubernetes)
site/               Cloudflare Worker for spur.ws: landing page, demo, get.spur.ws installer redirect
```

Laravel Go scaffolds at the repo root; `edge/cloudflare/` arrives in a later phase. Load the framework skills in `.agents/skills/` when your checkout has them (and always read the version-matched docs under `go list -m -f '{{.Dir}}/docs' go.laravel.com`) before touching Laravel Go code; never guess its APIs from Laravel PHP.

### Strict Module Boundaries

| Area | Owns | Never |
| --- | --- | --- |
| `ingest/` | HTTP event ingestion, bot filtering, GeoIP, daily-salt hashing, sharded RAM batching, local disk WAL, binary ClickHouse flush | Import Laravel Go, ORM/DB drivers, session middleware, or perform synchronous I/O in request handlers |
| `pkg/events/` | Canonical event enums, structs, validation rules, ClickHouse `Native`/`RowBinary` serialization | HTTP handlers, framework coupling, I/O |
| Laravel Go app (`routes/`, `handlers/`, `services/`, `analytics/`, `database/`) | Dashboard UI (via Inertia), auth, teams, sites, API keys, shop webhooks (orders/refunds), ClickHouse analytical queries, alerts | Sit in front of the browser event ingestion path or expose a duplicate REST API for Inertia pages |
| `resources/js/` | React + TypeScript + Tailwind UI and `@tanstack/charts` components | Direct ClickHouse access, heavy client-side charting/state bloat |
| `tracker/` | Ultra-light browser SDK (`< 5 KB` gz), auto-tracking, two-tier consent API, `data-spur-*` bindings, mini-batching | External runtime deps, setting cookies/localStorage before consent in Tier 1 mode, throwing uncaught errors into host shops |
| `edge/cloudflare/` | Optional edge proxy, WAF/bot filtering, HMAC-signed `request.cf` GeoIP header forwarding | Direct ClickHouse writes, mandatory dependency for self-hosting |

---

## Non-Negotiable Engineering Invariants

### 1. One-Node 5M-Visitor Ingest Rule (Hot Path Purity)
- `ingest/` must sustain **50,000+ events/sec on a single node** with low, predictable memory usage.
- **Go 1.27+ & Laravel Go (`go.laravel.com`):** Single Go toolchain across `ingest/` and the Laravel Go app (`pgx/v5` + pure-Go `modernc.org/sqlite` with zero CGO).
- **Ingest driver:** Use `github.com/ClickHouse/ch-go` (`chpool`, columnar zero-alloc Native protocol, LZ4 on localhost, explicit `async_insert=0` per query to avoid ClickHouse 26.2+ async wait latency). Use `clickhouse-go/v2` native `clickhouse.Open` (not `database/sql`) inside Laravel Go's `services.New(env, app)` behind an `Analytics` interface, and **close the ClickHouse pool explicitly on shutdown** (`App.Close()` only closes framework pools).
- **Never mount ingest inside Laravel Go's router:** `route.Handle` runs global middleware and shares the 8,192-connection cap. Run `ingest/` as a dedicated command/binary (`cmd/spur-ingest` or `spur ingest` bypassing `laravel.Run`), with optional `spur serve --all` running `laravel.New` + ingest under one `errgroup` for mini-VPS convenience.
- **Zero external I/O inside the HTTP request handler:**
  - Accept `Content-Type: text/plain` beacons (no browser CORS preflight `OPTIONS` requests) and deduplicate batches cleanly where client `id` is supplied (e.g. `@orbcommerce/storefront-events`).
  - Validate `site_id` against a periodically refreshed in-memory cache (never query SQLite/Postgres per event).
  - Resolve GeoIP from verified HMAC-signed Cloudflare Worker headers (`request.cf` geo + `asn`/`asOrganization` available on all CF plans; never assume Enterprise `botManagement.score`) or an `mmap` **DB-IP Lite** `.mmdb` file (`maxminddb-golang/v2` using `DecodePath`; atomic file swap on monthly update, never overwrite in place).
  - Filter bots (UA tokens, Cloudflare bot verdicts, and a tiny `navigator.webdriver`/crawler pre-filter in `spur.js`; never block hosting ASNs by default, shoppers browse through VPNs on them), mask accidental emails/phone numbers in `search_query`, and parse user agents in memory (bounded LRU cache for repeated User-Agent strings).
  - Push into **sharded ring buffers** (one goroutine + reused `ch-go` column set per shard, no global mutex) and immediately return `204 No Content` (`< 0.2 ms` p99 target).
- **Never insert single rows into ClickHouse.** Flush batches every 1–2 seconds or 10k–50k rows.
- **Zero-loss restarts without Kafka:** On ClickHouse write failure, spill batches to a bounded local disk WAL (rotating compressed files) and drain automatically on recovery.

### 2. Storage & Cost Discipline (Max Value / Min Euro)
- **Typed ClickHouse schema with bounded extensibility:** Use `event_name LowCardinality(String)` (same 1-byte dictionary encoding as `Enum8` up to 256 values, zero `ALTER TABLE` pain, supports both future built-in events and merchant custom events with a per-site cardinality cap in `ingest/`). Keep core e-commerce fields in strict typed columns (`UInt64`, `Int32` cents, `FixedString`, `LowCardinality(String)`, `Delta + ZSTD` codecs). Allow a strictly bounded flat `props Map(LowCardinality(String), String)` (max 8 keys, max 128 chars/value, no nested JSON) for custom event attributes. Target **~30–60 bytes/event** on disk.
- **Materialized Views first:** Every standard dashboard query reads from pre-aggregated `AggregatingMergeTree` / `SummingMergeTree` tables (`< 50 ms`). Only explicit ad-hoc funnel drilldowns may touch raw events, always bounded by `site_id` and date range.
- **Multi-tenant scale on a shared ClickHouse DB:** Never partition by `site_id` (always `PARTITION BY toYYYYMM(...)`). Always put `site_id` first in every `ORDER BY` key so ClickHouse's sparse primary index skips straight to one tenant's granules even when small and 5M/day shops share one database. Every method in `analytics/` MUST require an explicit `siteID uint32` parameter (never unscoped queries). Protect against noisy neighbors with per-site rate limits in `ingest/` and per-query memory/time limits in ClickHouse.
- **Exact revenue idempotency (never RMT → MV):** Never feed Materialized Views from a `ReplacingMergeTree` (MVs trigger before merges and double-count retries). Instead, deduplicate low-volume order/refund webhooks transactionally in SQLite/Postgres (`seen(event_id)` + `outbox`), flush to an append-only `order_ledger` ClickHouse table as **signed deltas** (`+gross_cents` for orders, `-refund_cents` for refunds) with deterministic `insert_deduplication_token`, and run a lightweight nightly count reconciliation.
- **Bound every disk & RAM consumer (4 GB VPS profile):** Raw events must have a configurable `TTL`. Provide `clickhouse/config.d/low-memory.xml` capping `max_server_memory_usage` (~1.8 GB), `max_server_memory_usage_to_ram_ratio` (`0.5`), `mark_cache_size` (`256 MB`), `max_bytes_before_external_group_by/sort` (`256 MB`), and `background_pool_size` (`2`), while disabling noisy system log tables (`trace_log`, `metric_log`, `part_log`, `text_log`, etc.) via `remove="1"` and capping `system.query_log` with a 7-day TTL.

### 3. Two-Tier Privacy & Adblocker Resilience
- **Zero PII in analytics:** Never store raw IPs, emails, names, street addresses, or raw customer identifiers in ClickHouse, logs, error messages, or URLs. Customer retention/LTV uses a one-way `HMAC(site_secret, customer_id)` supplied by server webhooks.
- **Tier 1 (Cookieless Baseline — before/without consent):** Never touch cookies or `localStorage`. Derive anonymous 24h `session_id` server-side as `SipHash64(daily_salt || site_id || ip || user_agent)` (`visitor_id = 0`). Discard the raw IP immediately after GeoIP + hashing; rotate `daily_salt` every 24h in memory and never persist it.
- **Tier 2 (Full Recognition — on `spur('consent', 'granted')` or non-EU site config):** Prefer a **same-origin proxy/Worker route (`shop.com/s/*`)** setting a host-only `Set-Cookie: spur_vid=...; Path=/; Secure; HttpOnly; SameSite=Lax` (omitting `Domain` avoids Safari ITP CNAME/IP-cloaking 7-day caps and WebKit's domain-level tracker blocking; document the 7-day Safari cap for subdomain/JS fallback). Respect `navigator.globalPrivacyControl === true` by staying in Tier 1.
- **Search query privacy:** Mask emails and phone numbers before ClickHouse insertion and apply k-anonymity (≥ 2 distinct sessions/day) before displaying query text in reports.
- **Signed edge & webhook verification:** Never blindly trust `X-Forwarded-For` or `CF-IPCountry` unless verified via trusted proxy or HMAC signature from `edge/cloudflare/`. Verify incoming shop webhooks strictly by provider standard:
  - **OrbCart RFC 9421:** `ecdsa-p256-sha256` signatures use **raw 64-byte IEEE-P1363 `r||s`** (not ASN.1 DER — split and call `ecdsa.Verify`, never `ecdsa.VerifyASN1`), verbatim RFC 8941 `@signature-params`, verified against `/.well-known/jwks.json`. Normalize `cart_K` / `ord_K` → `K` for automatic browser↔server joins.
  - **OrbCommerce Admin OAuth 2.1 SSO:** Public PKCE client (`resource=<app origin>`, `iss` callback check), verify `typ="at+jwt"` **EdDSA (Ed25519)** single-string `aud` tokens against `{issuer}/api/auth/jwks`.
  - **Shopify / Shopware / WooCommerce:** Provider HMAC-SHA256 verification.
- **Adblocker-safe defaults:** Avoid trigger words (`analytics`, `tracker`, `track`, `pixel`, `metrics`, `stats`) in default script filenames, ingestion routes, and DOM attributes.

### 4. Simplicity, Craftsmanship & Frontend Standards
Write like Taylor Otwell or DHH: code that reads like prose, obvious from the outside, fast and clean underneath.
- **Laravel Go + Inertia.js (Go):** Use server-driven routing and Inertia page props — specifically `inertia.Defer(fn, "group").Rescue()` for parallel dashboard panels, `usePoll` for Live Pulse (no Reverb WebSocket needed in V1), and `PreserveBigIntegers` for ClickHouse `UInt64` IDs. Keep Inertia SSR off for authenticated dashboards. Remember `public/build` must be packaged beside the Go binary in Docker. Do not build a redundant JSON REST API for internal UI screens.
- **TanStack Charts (`@tanstack/charts@1.5+`):** Pin exact versions and wrap charts behind internal `<SpurChart>` primitives. Use `defineChart` (memoized via `useMemo`), explicit `y1`/`y2` on `areaY` (to avoid implicit stacking), `barX` for horizontal funnels/bars, `focus: 'group-x'` + shifted previous-period dates for crosshair comparisons, and `currentColor` + `--ts-chart-1..6` for dark mode. Keep charts fast, responsive (`min-w-0` + explicit height), accessible, and readable (`tabular-nums`).
- **Tracker SDK (`tracker/`):** Keep the built bundle **strictly under 5 KB gzipped**. Zero runtime dependencies. Wrap every DOM/network hook so `spur.js` can never break or slow down a merchant's storefront.
- **Platform-agnostic core, first-class OrbCommerce adapters:** Never couple Spur's core schema, UI, or auth exclusively to OrbCommerce. Model platform integrations as clean adapters (`webhooks/orbcart`, `webhooks/shopify`, `webhooks/shopware`, `webhooks/woocommerce`, `auth/oauth-orbcommerce`, `ingest/orb-events`) so Spur excels on OrbCommerce (RFC 9421 CloudEvents + `journey`, `@orbcommerce/storefront-events`, OAuth 2.1 Admin SSO) while working identically on any other shop.
- **Design discipline:** Keep the UI calm and sharp — figures first, then actionable leaks/alerts, then trends; tabular numerals (`tabular-nums`), sentence case, colour reserved for state, and every summary metric linking directly to its drilldown.
- **Codename hygiene:** `spur` is a working codename. Keep user-facing brand strings, header prefixes, and default script names centralized in one config/constant so renaming the product later is a small, mechanical change.
- **No unnecessary abstraction:** Prefer idiomatic Go (plain structs, explicit error returns, small interfaces defined at the consumer), one clear job per file, and almost zero boilerplate comments (comment only non-obvious *why* — invariants, concurrency constraints, or ClickHouse quirks).

---

## Architecture & Review Checklist

Before merging any non-trivial change, verify:

1. **Does it protect the 1-node 5M-visitor ingest?** No new locks, allocations, or blocking I/O on the hot path; benchmarked with `go test -bench -benchmem`.
2. **Does it stay cheap on disk & RAM?** New ClickHouse columns use compact types/codecs; dashboard queries hit Materialized Views; small-VPS memory budget holds.
3. **Is it strictly GDPR-safe?** No raw IP or PII ever persisted or logged; webhooks carry only anonymous attribution tokens and financial line items.
4. **Does it work without external cloud lock-in?** `docker compose up` works end-to-end with zero Cloudflare/SaaS dependencies; Cloudflare Worker features degrade gracefully.
5. **Is the UI simpler, not more complex?** Every chart or metric answers a concrete merchant decision; nothing feels like GA4.

---

## Testing & Verification Focus

Test meaningful invariants, not boilerplate:
- **Ingest:** Sharded batch flushing, ClickHouse binary serialization accuracy, disk WAL spill & recovery, GeoIP signed-header verification, bot filtering, and throughput/allocation benchmarks (`go test -bench`).
- **Analytics math:** End-to-end ClickHouse tests verifying Materialized View totals, funnel conversion rates, and **net revenue = gross purchases − refunds** (idempotent on duplicate webhook deliveries!).
- **Privacy:** Explicit tests proving raw IPs never appear in persisted rows or logs, and that daily salt rotation changes session hashes.
- **Tracker:** Automated bundle size check failing CI if `spur.js` exceeds `5 KB` gzipped, plus Playwright/browser verification of Tier 1/Tier 2 consent transitions, `data-spur-*` auto-tracking, and `sendBeacon` batching.

### Running it in a session

`agentic.yaml` runs `.agents/setup` (toolchain, also for Amp), then `.agents/prepare-app` (`.env`, databases, seed). ClickHouse runs as a service on `127.0.0.1:9000`.

- **Shell:** Go lives in `~/.local/bin`; if `go` is not found, run `export PATH="$HOME/.local/bin:$PATH"`.
- **All checks:** `.agents/test`. **Lint and types:** `go vet ./...`, `npm run check`, `npm run types:check`.
- **One Go test:** `DATABASE_URL=sqlite:storage/database.sqlite go test ./tests/feature -run TestName`. ClickHouse tests skip silently without `SPUR_TEST_CLICKHOUSE_URL=clickhouse://default:local@127.0.0.1:9000/default`.
- **One tracker test:** `cd tracker && npx playwright test tests/consent.spec.ts`. If nearly all fail with no beacons received, Chromium is the cloud stand-in: remove `~/.cache/ms-playwright` and run `.agents/setup` again.
- **Preview:** `/demo` has sample data without signing in; `/login` takes `test@example.com` / `password` and opens an empty shop. Assets are rebuilt on save, so reload the page. The collector is not part of it: `go run ./cmd/spur-ingest`.
