import { isoDay, lengthOf, shift, type Period } from '@/lib/period';
import { yesterday } from '@/workspace/report';
import type { Step } from '@/charts/Funnel';
import type { Cohorts, OrderValues } from '@/admin/customers';
import type { PageVitals, Rating, Reading, SpeedBucket, Vitals } from '@/admin/health';
import type { Segments } from '@/admin/audience';
import type { LiveNow } from '@/admin/live';
import type { Breakdown, ChannelRevenue, Sources } from '@/admin/sources';
import type { Pulse, Sales as PulseSales, Totals as PulseTotals, Visits } from './pulse';

// A deterministic, clearly labelled fixture for design work. Every value is a pure function of
// shop and calendar day, so switching periods never reshuffles history. Never a fallback for real data.

type Shop = {
    seed: number;
    visitors: number;
    aov: number;
    countries: [string, string, number][];
    /** p75, share good, share poor */
    vitals: Record<VitalKey, [number, number, number]>;
    speed: number;
};

export const shops: Record<string, Shop> = {
    'Forma Studio': {
        seed: 11,
        visitors: 1650,
        aov: 18_400,
        countries: [
            ['DE', 'Germany', 0.58],
            ['AT', 'Austria', 0.14],
            ['CH', 'Switzerland', 0.11],
            ['NL', 'Netherlands', 0.07],
            ['FR', 'France', 0.05],
            ['DK', 'Denmark', 0.03],
        ],
        vitals: { lcp: [2840, 0.69, 0.09], inp: [168, 0.81, 0.04], cls: [0.04, 0.9, 0.03], ttfb: [620, 0.83, 0.05] },
        speed: 1,
    },
    'Atelier Oslo': {
        seed: 29,
        visitors: 720,
        aov: 26_900,
        countries: [
            ['NO', 'Norway', 0.64],
            ['SE', 'Sweden', 0.15],
            ['DK', 'Denmark', 0.1],
            ['DE', 'Germany', 0.06],
            ['FI', 'Finland', 0.03],
            ['GB', 'United Kingdom', 0.02],
        ],
        vitals: { lcp: [2080, 0.8, 0.05], inp: [236, 0.7, 0.08], cls: [0.12, 0.71, 0.11], ttfb: [710, 0.81, 0.06] },
        speed: 1.15,
    },
    'Nordhaus Home': {
        seed: 47,
        visitors: 118_000,
        aov: 9_600,
        countries: [
            ['DE', 'Germany', 0.47],
            ['NL', 'Netherlands', 0.16],
            ['AT', 'Austria', 0.12],
            ['BE', 'Belgium', 0.1],
            ['PL', 'Poland', 0.09],
            ['CH', 'Switzerland', 0.06],
        ],
        vitals: { lcp: [2310, 0.78, 0.06], inp: [312, 0.62, 0.12], cls: [0.06, 0.86, 0.04], ttfb: [540, 0.86, 0.03] },
        speed: 0.95,
    },
};

export const channels = [
    { key: 'organic_search', share: 0.34, conversion: 1 },
    { key: 'direct', share: 0.22, conversion: 1.35 },
    { key: 'paid_search', share: 0.16, conversion: 1.1 },
    { key: 'email', share: 0.08, conversion: 1.9 },
    { key: 'organic_social', share: 0.14, conversion: 0.55 },
    { key: 'referral', share: 0.06, conversion: 0.8 },
];

export function random(seed: number) {
    let t = (seed + 0x6d2b79f5) | 0;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
}

export const dayNumber = (date: Date) =>
    Math.round(Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()) / 86_400_000);

export type Day = { visitors: number; orders: number; gross: number; refunds: number; campaign: boolean };

export function day(shop: Shop, date: Date): Day {
    const n = dayNumber(date);
    const r = (k: number) => random(n * 31 + k + shop.seed * 1000);
    const weekly = [1.22, 0.9, 0.93, 0.96, 1, 1.02, 1.08][date.getDay()];
    const growth = 1 + (n - 20_400) * 0.0013;
    const burst = [1.7, 1.3, 1.1][n % 45] ?? 1;
    const visitors = Math.round(shop.visitors * weekly * growth * burst * (0.9 + 0.2 * r(1)));
    const orders = Math.round(visitors * (0.018 + 0.006 * r(2) + (burst > 1 ? 0.004 : 0)));
    const gross = Math.round(orders * shop.aov * (0.86 + 0.28 * r(3)));
    return { visitors, orders, gross, refunds: Math.round(gross * (0.03 + 0.04 * r(4))), campaign: burst > 1 };
}

const partOf = (d: Day, part: number): Day => ({
    ...d,
    visitors: Math.round(d.visitors * part),
    orders: Math.round(d.orders * part),
    gross: Math.round(d.gross * part),
    refunds: Math.round(d.refunds * part),
});

function sum(days: Day[]) {
    const total = days.reduce(
        (a, d) => ({
            visitors: a.visitors + d.visitors,
            orders: a.orders + d.orders,
            gross: a.gross + d.gross,
            refunds: a.refunds + d.refunds,
        }),
        { visitors: 0, orders: 0, gross: 0, refunds: 0 },
    );
    return {
        ...total,
        net: total.gross - total.refunds,
        conversion: total.orders / (total.visitors || 1),
        aov: total.gross / (total.orders || 1),
    };
}

export type Totals = ReturnType<typeof sum>;

// The demo shop prices with 19% VAT included, charges about 5% shipping, gives about 8% off and refunds goods,
// never shipping. Its split adds up to the money exactly, as a real shop's must.
function salesOf(gross: number, refunds: number): PulseSales {
    const vat = (amount: number) => Math.round((amount * 19) / 119);
    const shipping = Math.round((gross - vat(gross)) * 0.05);
    const goods = gross - vat(gross) - shipping;
    const discounts = Math.round(goods * 0.08);
    const returns = refunds - vat(refunds);
    return {
        gross: goods + discounts,
        discounts,
        returns,
        net: goods - returns,
        shipping,
        tax: vat(gross) - vat(refunds),
    };
}

// A visitor comes back now and then; every order is a visit that purchased.
export function visitsOf(d: { visitors: number; orders: number }, drift = 1): Visits {
    const count = Math.round(d.visitors * 1.24 * drift);
    const landed = Math.round(count * 0.97);
    return {
        count,
        landed,
        bounced: Math.round((landed * 0.41) / drift ** 2),
        pageViews: Math.round(landed * 3.4 * drift),
        engagedMillis: Math.round(count * 84_000 * drift ** 3),
        viewed: Math.round(count * 0.57 * drift ** 2),
        carted: Math.round((count * 0.104) / drift),
        checkedOut: Math.max(d.orders, Math.round(count * 0.046 * drift)),
        purchased: d.orders,
    };
}

export const figures = (d: { visitors: number; orders: number; gross: number; refunds: number }): PulseTotals => ({
    gross: d.gross,
    refunds: d.refunds,
    revenue: d.gross - d.refunds,
    orders: d.orders,
    visitors: d.visitors,
    converted: d.orders,
    visits: visitsOf(d),
    sales: salesOf(d.gross, d.refunds),
});

// Every funnel is read from the same events, so shared steps agree across funnels:
// "Started checkout" and "Purchased" are the same counts in the store and the checkout funnel.
const funnels = {
    store: {
        steps: ['Visits', 'Viewed a product', 'Added to cart', 'Started checkout', 'Purchased'],
        seconds: [48, 95, 70, 185],
    },
    checkout: {
        steps: ['Started checkout', 'Address', 'Shipping', 'Payment', 'Purchased'],
        seconds: [42, 28, 55, 31],
    },
    search: {
        steps: ['Searched', 'Clicked a result', 'Added to cart', 'Purchased'],
        seconds: [12, 140, 260],
    },
} as const;

/** The visits of a period; how far they got drifts a little from one to the next. */
export const visitsIn = (shop: Shop, period: Period, people: { visitors: number; orders: number }) =>
    visitsOf(people, 0.98 + 0.04 * random(dayNumber(period.to) * 3 + shop.seed));

// The store funnel is the pulse's visits, so the two never disagree.
function funnelCounts(t: Totals, drift: number, visits: Visits) {
    const checkout = visits.checkedOut;
    const address = Math.round(checkout * (0.81 - drift));
    const shipping = Math.round(address * 0.88);
    const payment = Math.max(t.orders, Math.round(shipping * 0.86));
    const searched = Math.round(t.visitors * (0.18 + drift));
    const clicked = Math.round(searched * 0.64);
    const added = Math.round(clicked * (0.21 - drift));
    return {
        store: [visits.count, visits.viewed, visits.carted, checkout, visits.purchased],
        checkout: [checkout, address, shipping, payment, t.orders],
        search: [searched, clicked, added, Math.round(added * 0.38)],
    };
}

// Field data at the 75th percentile, as Google assesses Core Web Vitals. Good and poor are shares of page loads,
// told as counts of a thousand measured loads, the way the server reports them.
export const thresholds = { lcp: [2500, 4000], inp: [200, 500], cls: [0.1, 0.25], ttfb: [800, 1800] };
type VitalKey = keyof typeof thresholds;
const measuredLoads = 1000;

function rate(key: VitalKey, p75: number): Rating {
    const [good, poor] = thresholds[key];
    return p75 <= good ? 'good' : p75 <= poor ? 'needs_improvement' : 'poor';
}

function vitals(shop: Shop, seed: number): Vitals {
    const jitter = (k: number) => 0.95 + 0.1 * random(seed + 120 + k);
    const reading = (key: VitalKey, k: number): Reading => {
        const [p75, goodShare, poorShare] = shop.vitals[key];
        const value = p75 * jitter(k);
        const good = Math.round(Math.min(0.97, goodShare * jitter(k + 20)) * measuredLoads);
        const poor = Math.round(poorShare * jitter(k + 30) * measuredLoads);
        return {
            p50: value * 0.7,
            p75: value,
            p95: value * 1.8,
            good,
            needsImprovement: measuredLoads - good - poor,
            poor,
            rating: rate(key, value),
        };
    };
    const current = {
        lcp: reading('lcp', 0),
        inp: reading('inp', 1),
        cls: reading('cls', 2),
        ttfb: reading('ttfb', 3),
    };
    const core = [current.lcp, current.inp, current.cls];
    return { ...current, assessment: core.every((r) => r.rating === 'good') ? 'passed' : 'failed' };
}

// Conversion by how fast the landing page loaded: what a slow page costs, in orders. The limits are the server's.
const speedBuckets = [
    { above: 0, upTo: 1500, share: 0.24, conversion: 0.031 },
    { above: 1500, upTo: 2500, share: 0.43, conversion: 0.024 },
    { above: 2500, upTo: 4000, share: 0.24, conversion: 0.015 },
    { above: 4000, share: 0.09, conversion: 0.008 },
];

const pages: [string, number, number][] = [
    ['/collections/lighting', 0.21, 3900],
    ['/products/sora-armchair', 0.09, 3400],
    ['/search', 0.12, 2900],
    ['/', 0.38, 2300],
    ['/checkout', 0.05, 1700],
];

// Split a whole into named parts whose shares drift a little per period.
function split<T extends { share: number }>(whole: number, parts: T[], seed: number) {
    const weights = parts.map((p, i) => p.share * (0.9 + 0.2 * random(seed + i)));
    const total = weights.reduce((a, b) => a + b, 0);
    return parts.map((part, i) => ({ ...part, value: Math.round((whole * weights[i]) / total) }));
}

export const hours = [
    0.2, 0.1, 0.05, 0.03, 0.03, 0.05, 0.15, 0.35, 0.55, 0.7, 0.8, 0.85, 0.95, 0.9, 0.85, 0.85, 0.9, 1, 1.1, 1.3, 1.5,
    1.45, 1, 0.5,
];
const weekdays = [0.95, 0.9, 0.92, 0.97, 0.85, 0.95, 1.35];
export const weekdayNames = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

/** Part is how much of the period's last day is over; the same part counts of the period before. */
export function overview(period: Period, shopName: string, part = 1) {
    const shop = shops[shopName] ?? shops['Forma Studio'];
    const length = lengthOf(period);
    const seed = dayNumber(period.from) * 7 + length + shop.seed;
    const dates = Array.from({ length }, (_, i) => shift(period.from, i));
    const until = (date: Date, i: number) => (i === length - 1 ? partOf(day(shop, date), part) : day(shop, date));
    const days = dates.map(until);
    const before = dates.map((date, i) => until(shift(date, -length), i));
    const current = sum(days);
    const previous = sum(before);

    const weight = (c: (typeof channels)[number]) => c.share * c.conversion;
    const weights = channels.reduce((a, c) => a + weight(c), 0);
    const byChannel = split(current.visitors, channels, seed).map((c) => {
        const orders = Math.round((current.orders * weight(c)) / weights);
        return { key: c.key, visitors: c.value, orders, revenue: Math.round((current.net * weight(c)) / weights) };
    });
    // Each day's parts add up to that day's revenue after refunds; email spikes on campaign days.
    const daily = days.map((d, i) => {
        const raw = channels.map((c, k) => {
            const lift = c.key === 'email' && d.campaign ? 2.4 : 1;
            return weight(c) * lift * (0.85 + 0.3 * random(seed + i * 7 + k));
        });
        const total = raw.reduce((a, b) => a + b, 0);
        return raw.map((value) => Math.round(((d.gross - d.refunds) * value) / total));
    });
    const reported = { period: { from: isoDay(period.from), to: isoDay(period.to) }, currency: 'EUR', netSales: false };
    const unfiltered = { acquisition: '', device: '' as const, landing: '' };
    const revenue: ChannelRevenue = {
        ...reported,
        filter: unfiltered,
        channels: channels
            .map((c, k) => {
                const values = daily.map((d) => d[k]);
                return { key: c.key, days: values, total: values.reduce((a, b) => a + b, 0) };
            })
            .toSorted((a, b) => b.total - a.total),
    };
    // A breakdown in the server's shape: each source converts like the shop and its orders bring the shop's AOV.
    type Part = { key: string; value: number; source?: string; medium?: string };
    const breakdown = (by: Breakdown, parts: Part[]): Sources => ({
        ...reported,
        filter: unfiltered,
        by,
        untracked: { orders: 0, revenue: 0 },
        rows: parts
            .map(({ key, value, source, medium }) => {
                const orders = Math.round(value * current.conversion);
                const revenue = Math.round((orders * current.net) / (current.orders || 1));
                return { key, source, medium, visits: visitsOf({ visitors: value, orders }), orders, revenue };
            })
            .toSorted((a, b) => b.visits.count - a.visits.count),
    });

    // An audience report in the server's shape: each part converts at its own rate and brings the shop's AOV.
    type Audience = { key: string; value: number; conversion: number };
    const segments = (by: 'countries' | 'devices', parts: Audience[]): Segments => ({
        ...reported,
        filter: { country: '', region: '', language: '', device: '', os: '', browser: '' },
        narrows: by === 'countries' ? ['country', 'language', 'device'] : ['device', 'os', 'browser'],
        by,
        total: visitsIn(shop, period, current),
        rows: parts.map(({ key, value, conversion }) => {
            const orders = Math.round(value * conversion);
            const revenue = Math.round((orders * current.net) / (current.orders || 1));
            return { key, visits: visitsOf({ visitors: value, orders }), orders, revenue };
        }),
    });

    const now = funnelCounts(current, 0, visitsIn(shop, period, current));
    const then = funnelCounts(
        previous,
        0.02,
        visitsIn(shop, { from: shift(period.from, -length), to: shift(period.to, -length) }, previous),
    );
    const funnel = (key: keyof typeof funnels): Step[] =>
        funnels[key].steps.map((label, i) => ({
            label,
            value: now[key][i],
            previous: then[key][i],
            seconds: i ? funnels[key].seconds[i - 1] * (0.9 + 0.2 * random(seed + 80 + i)) : undefined,
        }));

    const orderShare = current.orders / (weekdays.reduce((a, b) => a + b, 0) * hours.reduce((a, b) => a + b, 0));
    const activity = weekdays.map((w, d) =>
        hours.map((h, hour) => Math.round(orderShare * w * h * (0.8 + 0.4 * random(seed + d * 24 + hour)))),
    );

    // Before returns, without tax and shipping, as the overview counts it.
    const sales = salesOf(current.gross, current.refunds);
    const average = Math.round((sales.net + sales.returns) / (current.orders || 1));
    const median = average * 0.82;
    const bands = Array.from({ length: 11 }, (_, i) => {
        const from = i * 50_00;
        const center = from + 25_00;
        const density = Math.exp(-((Math.log(center / median) / 0.55) ** 2) / 2) / center;
        return { from, to: i === 10 ? 0 : from + 50_00, density: i === 10 ? density * 3 : density };
    });
    const densities = bands.reduce((a, b) => a + b.density, 0);

    const scale = length / 30;
    const pulse: Pulse = {
        currency: 'EUR',
        current: figures(current),
        previous: figures(previous),
        days: dates.map((date, i) => ({ date: isoDay(date), current: figures(days[i]), previous: figures(before[i]) })),
    };
    return {
        current,
        previous,
        pulse,
        dates,
        revenue,
        channels: {
            ...breakdown('channels', []),
            rows: byChannel
                .map((c) => ({ key: c.key, visits: visitsOf(c), orders: c.orders, revenue: c.revenue }))
                .toSorted((a, b) => b.visits.count - a.visits.count),
        },
        referrers: breakdown(
            'referrers',
            split(
                Math.round(current.visitors * 0.31),
                [
                    { key: 'google.com', share: 0.52 },
                    { key: 'instagram.com', share: 0.17 },
                    { key: 'pinterest.com', share: 0.13 },
                    { key: 'chatgpt.com', share: 0.08 },
                    { key: 'houzz.com', share: 0.06 },
                    { key: 'reddit.com', share: 0.04 },
                ],
                seed + 40,
            ),
        ),
        campaigns: breakdown(
            'campaigns',
            split(
                Math.round(current.visitors * 0.24),
                [
                    { key: 'winter-sale', source: 'google', medium: 'cpc', share: 0.41 },
                    { key: 'newsletter-week-49', source: 'newsletter', medium: 'email', share: 0.23 },
                    { key: 'retargeting-lounge', source: 'meta', medium: 'paid_social', share: 0.19 },
                    { key: 'pinterest-living', source: 'pinterest', medium: 'social', share: 0.11 },
                    { key: 'influencer-oslo', source: 'instagram', medium: 'social', share: 0.06 },
                ],
                seed + 50,
            ),
        ),
        countries: segments(
            'countries',
            split(
                current.visitors,
                shop.countries.map(([key, , share]) => ({ key, share, conversion: current.conversion })),
                seed + 60,
            ),
        ),
        devices: segments(
            'devices',
            split(
                current.visitors,
                [
                    { key: 'mobile', share: 0.61, conversion: 0.014 },
                    { key: 'desktop', share: 0.33, conversion: 0.031 },
                    { key: 'tablet', share: 0.06, conversion: 0.022 },
                ],
                seed + 70,
            ),
        ),
        funnels: { store: funnel('store'), checkout: funnel('checkout'), search: funnel('search') },
        vitals: vitals(shop, seed),
        speed: speedBuckets.map(({ above, upTo, share, conversion }, i): SpeedBucket => {
            const visits = Math.round(current.visitors * share);
            const rate = conversion * shop.speed * (0.92 + 0.16 * random(seed + 90 + i));
            return { above, upTo, visits, purchased: Math.round(visits * rate) };
        }),
        pages: pages
            .map(([path, views, lcp], i): PageVitals => ({
                path,
                loads: Math.round(current.visitors * views),
                lcp: Math.round((lcp / shop.speed) * (0.94 + 0.12 * random(seed + 100 + i))),
                inp: null,
                ttfb: null,
            }))
            .toSorted((a, b) => b.lcp - a.lcp),
        activity,
        orderValues: {
            ...reported,
            netSales: true,
            orders: current.orders,
            median: Math.round(median),
            average,
            bands: bands.map(({ from, to, density }) => ({
                from,
                to,
                orders: Math.round((current.orders * density) / densities),
            })),
        } satisfies OrderValues,
        searches: [
            { query: 'outdoor', searches: 141 },
            { query: 'gift card', searches: 96 },
            { query: 'rattan chair', searches: 74 },
            { query: 'velvet sofa green', searches: 52 },
            { query: 'lamp shade', searches: 31 },
        ].map((s) => ({ ...s, searches: Math.max(2, Math.round(s.searches * scale * (shop.visitors / 1650))) })),
    };
}

export type Overview = ReturnType<typeof overview>;

// Cohorts follow the six calendar months before the current one, independent of the reporting period.
export function cohorts(shopName: string): Cohorts {
    const shop = shops[shopName] ?? shops['Forma Studio'];
    const start = new Date(yesterday.getFullYear(), yesterday.getMonth() - 6, 1);
    return {
        period: { from: isoDay(start), to: isoDay(yesterday) },
        months: Array.from({ length: 6 }, (_, m) => {
            const buyers = Math.round(shop.visitors * 0.6 * (0.9 + 0.25 * random(shop.seed + m)));
            return {
                month: isoDay(new Date(start.getFullYear(), start.getMonth() + m, 1)),
                buyers,
                returned: Array.from({ length: 6 - m }, (_, i) =>
                    Math.round(buyers * 0.12 * Math.pow(0.68, i) * (0.85 + 0.3 * random(shop.seed * 7 + m * 5 + i))),
                ),
            };
        }),
    };
}

// The windows of recent orders, shortest first, each cut into twelve buckets, as analytics/live.go chooses them.
// The window follows the shop's usual order volume, never the current one: a broken checkout has to show up as a
// flat line in the familiar window, not as a quieter, longer window.
const windows = [60, 360, 1440];
const bucketsPerWindow = 12;

// The shortest window whose buckets usually hold a few orders, so the curve shows a rhythm, not single orders.
function recentWindow(ordersPerDay: number) {
    return windows.find((minutes) => (ordersPerDay / 1440) * (minutes / bucketsPerWindow) >= 3) ?? windows.at(-1)!;
}

const livePages = ['/', '/sale', '/collections/sofas', '/products/sora-lounge-chair', '/cart', '/journal/linen-care'];

// The last half hour in the server's shape, viewing the products the demo shows elsewhere.
export function live(shopName: string, products: { sku: string }[], now = new Date()): LiveNow {
    const shop = shops[shopName] ?? shops['Forma Studio'];
    const factor = shop.visitors / 1650;
    const minutes = Array.from({ length: 30 }, (_, i) => Math.round((20 + 14 * random(shop.seed + i)) * factor));
    const active = Math.round(38 * factor);
    const visitors = Math.round(141 * factor);
    // Visitors split into parts, most first, as the server ranks them.
    const counts = (whole: number, parts: [string, number][]) =>
        parts
            .map(([key, part]) => ({ key, visitors: Math.max(1, Math.round(whole * part)) }))
            .toSorted((a, b) => b.visitors - a.visitors);

    const ordersPerDay = shop.visitors * 0.021;
    const window = recentWindow(ordersPerDay);
    const bucket = window / bucketsPerWindow;
    const day = hours.reduce((a, b) => a + b, 0);
    const buckets = Array.from({ length: bucketsPerWindow }, (_, i) => {
        const start = new Date(now.getTime() - (window - i * bucket) * 60_000);
        const r = (k: number) => random(Math.floor(start.getTime() / 60_000 / bucket) + k * 7 + shop.seed);
        const usualOrders = ((ordersPerDay * hours[start.getHours()]) / day) * (bucket / 60);
        const orders = Math.round(usualOrders * (0.55 + 0.9 * r(1)));
        return {
            start: start.toISOString(),
            orders,
            money: Math.round(orders * shop.aov * (0.8 + 0.4 * r(2))),
            usualOrders,
            usualMoney: usualOrders * shop.aov,
        };
    });

    return {
        at: now.toISOString(),
        active,
        visitors,
        carts: Math.round(12 * factor),
        minutes,
        pages: counts(
            visitors,
            livePages.map((path, i) => [path, [0.31, 0.18, 0.12, 0.09, 0.06, 0.04][i]]),
        ),
        products: counts(
            active,
            products.slice(0, 5).map((p, i) => [p.sku, [0.34, 0.24, 0.18, 0.14, 0.1][i]]),
        ),
        sources: counts(
            visitors,
            channels.map((c) => [c.key, c.share]),
        ),
        countries: counts(
            visitors,
            shop.countries.map(([code, , part]) => [code, part]),
        ),
        orders: { minutes: window, currency: 'EUR', netSales: false, buckets },
    };
}
