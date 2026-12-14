import { Euro, Percent, Receipt, RotateCcw, ShoppingBag, Users } from 'lucide-react';
import type { Step } from '@/charts/Funnel';
import type { MetricSummary } from '@/charts/MetricsPanel';
import type { TrendDay } from '@/charts/Trend';
import { compact, moneyIn, number, percent } from '@/lib/format';
import { parseDay } from '@/lib/period';

// The Morning Pulse contract. The server and the demo fixture both produce it, so the panels never
// know where their figures come from.

/**
 * A day's or a period's figures. Amounts are minor units of the pulse's currency. Gross is what buyers paid
 * for their orders, tax and shipping included, and refunds the positive amount taken back by refunds and
 * cancellations, so revenue is gross minus refunds. Converted counts the visitors whose tracked session
 * included a purchase. Sales is null unless the shop split every order and refund of the day or period.
 */
export type Totals = {
    gross: number;
    refunds: number;
    revenue: number;
    orders: number;
    visitors: number;
    converted: number;
    visits: Visits;
    sales: Sales | null;
};

/**
 * The visits that began in a day or period, by how far they got. A pause of 30 minutes ends a visit, so one
 * visitor may visit several times a day. Landed counts the visits that saw a page and bounced those that saw no
 * second one. Engaged time is what spur.js measured while the page was visible and focused.
 */
export type Visits = {
    count: number;
    landed: number;
    bounced: number;
    pageViews: number;
    engagedMillis: number;
    viewed: number;
    carted: number;
    checkedOut: number;
    purchased: number;
};

/**
 * Shopify's terms, all excluding tax but tax: gross sales of the orders placed before discounts, the discounts
 * on them, and the returns refunds and cancellations gave back after discounts, so net is gross minus discounts
 * minus returns. Shipping and tax are net of what was given back of them; net plus both is the revenue.
 */
export type Sales = {
    gross: number;
    discounts: number;
    returns: number;
    net: number;
    shipping: number;
    tax: number;
};

export type Pulse = {
    currency: string;
    current: Totals;
    previous: Totals;
    /** Each day of the period with the day at the same position of the period before. */
    days: { date: string; current: Totals; previous: Totals }[];
};

/** Unavailable counts the views while the product was sold out. Units are what browsers reported as bought. */
export type ProductActivity = {
    sku: string;
    name?: string;
    views: number;
    carts: number;
    units: number;
    unavailable: number;
};

/** A query that found nothing, shown only once at least two sessions searched it on a day. */
export type ZeroResultSearch = { query: string; searches: number };

// No orders or no visitors leave a ratio undefined, never zero.
export const ratio = (part: number, whole: number) => (whole > 0 ? part / whole : null);

type Figure = (t: Totals) => number | null;

const shared = {
    orders: (t: Totals) => t.orders,
    // Both from the same browser sessions: orders from untracked sessions never inflate the rate.
    conversion: (t: Totals) => ratio(t.converted, t.visitors),
    visitors: (t: Totals) => t.visitors,
} satisfies Record<string, Figure>;

// Once the shop splits its money, the pulse reads like Shopify's: net sales, its order value (gross sales less
// discounts per order, before returns) and the returns. A day or a period it did not split shows none of them,
// never the money with tax and shipping in their place.
const bySales = {
    ...shared,
    revenue: (t: Totals) => t.sales?.net ?? null,
    aov: (t: Totals) => (t.sales ? ratio(t.sales.gross - t.sales.discounts, t.orders) : null),
    refunds: (t: Totals) => t.sales?.returns ?? null,
} satisfies Record<string, Figure>;

// Until then: what buyers paid, tax and shipping included, less what went back.
const byMoney = {
    ...shared,
    revenue: (t: Totals) => t.revenue,
    aov: (t: Totals) => ratio(t.gross, t.orders),
    refunds: (t: Totals) => t.refunds,
} satisfies Record<string, Figure>;

export type PulseKey = keyof typeof bySales;

const labels = {
    sales: { revenue: 'Net sales', aov: 'Avg. order value', refunds: 'Returns' },
    money: { revenue: 'Revenue after refunds', aov: 'Avg. order total', refunds: 'Refunds' },
};

/** Whether the pulse reads net sales: only when the shop split every order and refund of the period. */
export const itemized = (pulse: Pulse) => pulse.current.sales !== null;

const figuresOf = (pulse: Pulse): Record<PulseKey, Figure> => (itemized(pulse) ? bySales : byMoney);

export function summarize(pulse: Pulse): MetricSummary<PulseKey>[] {
    const { currency, current, previous } = pulse;
    const { money, compactMoney } = moneyIn(currency);
    const figures = figuresOf(pulse);
    const label = labels[itemized(pulse) ? 'sales' : 'money'];
    const metric = (key: PulseKey) => ({ key, current: figures[key](current), previous: figures[key](previous) });
    return [
        { ...metric('revenue'), label: label.revenue, icon: Euro, format: money, axis: compactMoney },
        { ...metric('orders'), label: 'Orders', icon: ShoppingBag, format: number, axis: compact },
        {
            ...metric('conversion'),
            label: 'Conversion rate',
            icon: Percent,
            format: (value) => percent(value),
            axis: (value) => percent(value, 1),
            points: true,
        },
        { ...metric('aov'), label: label.aov, icon: Receipt, format: money, axis: compactMoney },
        { ...metric('visitors'), label: 'Visitors', icon: Users, format: number, axis: compact },
        {
            ...metric('refunds'),
            label: label.refunds,
            icon: RotateCcw,
            format: money,
            axis: compactMoney,
            inverse: true,
        },
    ];
}

export function trends(pulse: Pulse) {
    const { days } = pulse;
    const figures = figuresOf(pulse);
    const keys = Object.keys(figures) as PulseKey[];
    const dates = days.map((day) => parseDay(day.date));
    return Object.fromEntries(
        keys.map((key) => [
            key,
            days.map((day, i) => ({
                date: dates[i],
                value: figures[key](day.current),
                previous: figures[key](day.previous),
            })),
        ]),
    ) as Record<PulseKey, TrendDay[]>;
}

const storeSteps: [string, (v: Visits) => number][] = [
    ['Visits', (v) => v.count],
    ['Viewed a product', (v) => v.viewed],
    ['Added to cart', (v) => v.carted],
    ['Started checkout', (v) => v.checkedOut],
    ['Purchased', (v) => v.purchased],
];

/** How many of the period's visits got to each step of the store, whatever they did before it. */
export function storeFunnel(pulse: Pulse): Step[] {
    return storeSteps.map(([label, count]) => ({
        label,
        value: count(pulse.current.visits),
        previous: count(pulse.previous.visits),
    }));
}
