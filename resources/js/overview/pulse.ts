import { Euro, Percent, Receipt, RotateCcw, ShoppingBag, Users } from 'lucide-react';
import type { Step } from '@/charts/Funnel';
import type { MetricSummary } from '@/charts/MetricsPanel';
import type { TrendDay } from '@/charts/Trend';
import { brief, compact, moneyIn, number, percent } from '@/lib/format';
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

/** What every figure of the pulse is worked out from; an hour or a day of the overview has no visits of its own. */
export type Counts = Omit<Totals, 'visits'>;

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

/** A best seller beside what shoppers did with it in each earlier stretch, in the order they were asked for. */
export type TopProduct = ProductActivity & { against: Omit<ProductActivity, 'sku' | 'name'>[] };

/** A query that found nothing, shown only once at least two sessions searched it on a day. */
export type ZeroResultSearch = { query: string; searches: number };

// No orders or no visitors leave a ratio undefined, never zero.
export const ratio = (part: number, whole: number) => (whole > 0 ? part / whole : null);

type Figure = (t: Counts) => number | null;

const shared = {
    orders: (t: Counts) => t.orders,
    // Both from the same browser sessions: orders from untracked sessions never inflate the rate.
    conversion: (t: Counts) => ratio(t.converted, t.visitors),
    visitors: (t: Counts) => t.visitors,
} satisfies Record<string, Figure>;

// Once the shop splits its money, the pulse reads like Shopify's: net sales, its order value (gross sales less
// discounts per order, before returns) and the returns. A day or a period it did not split shows none of them,
// never the money with tax and shipping in their place.
const bySales = {
    ...shared,
    revenue: (t: Counts) => t.sales?.net ?? null,
    aov: (t: Counts) => (t.sales ? ratio(t.sales.gross - t.sales.discounts, t.orders) : null),
    refunds: (t: Counts) => t.sales?.returns ?? null,
} satisfies Record<string, Figure>;

// Until then: what buyers paid, tax and shipping included, less what went back.
const byMoney = {
    ...shared,
    revenue: (t: Counts) => t.revenue,
    aov: (t: Counts) => ratio(t.gross, t.orders),
    refunds: (t: Counts) => t.refunds,
} satisfies Record<string, Figure>;

export type PulseKey = keyof typeof bySales;

const labels = {
    sales: { revenue: 'Net sales', aov: 'Avg. order value', refunds: 'Returns' },
    money: { revenue: 'Revenue after refunds', aov: 'Avg. order total', refunds: 'Refunds' },
};

/** Whether the pulse reads net sales: only when the shop split every order and refund of the period. */
export const itemized = (pulse: Pulse) => pulse.current.sales !== null;

const figuresOf = (split: boolean): Record<PulseKey, Figure> => (split ? bySales : byMoney);

/** One of the six figures: how to read it from any totals, and how to write it. */
export type Metric = Pick<
    MetricSummary<PulseKey>,
    'key' | 'label' | 'icon' | 'format' | 'axis' | 'inverse' | 'points'
> & {
    of: Figure;
    /** As format, but short enough for a place that cannot grow. */
    brief: (value: number) => string;
};

/** The six figures, in Shopify's terms where the shop split its money. */
export function metricsOf(currency: string, split: boolean): Metric[] {
    const { money, briefMoney, compactMoney } = moneyIn(currency);
    const of = figuresOf(split);
    const label = labels[split ? 'sales' : 'money'];
    const metrics: Omit<Metric, 'of' | 'brief'>[] = [
        { key: 'revenue', label: label.revenue, icon: Euro, format: money, axis: compactMoney },
        { key: 'orders', label: 'Orders', icon: ShoppingBag, format: number, axis: compact },
        {
            key: 'conversion',
            label: 'Conversion rate',
            icon: Percent,
            format: (value) => percent(value, 2),
            axis: (value) => percent(value, 1),
            points: true,
        },
        { key: 'aov', label: label.aov, icon: Receipt, format: money, axis: compactMoney },
        { key: 'visitors', label: 'Visitors', icon: Users, format: number, axis: compact },
        {
            key: 'refunds',
            label: label.refunds,
            icon: RotateCcw,
            format: money,
            axis: compactMoney,
            inverse: true,
        },
    ];
    return metrics.map((metric) => {
        const { key, format } = metric;
        return { ...metric, of: of[key], brief: format === money ? briefMoney : format === number ? brief : format };
    });
}

export const summarize = (pulse: Pulse): MetricSummary<PulseKey>[] =>
    metricsOf(pulse.currency, itemized(pulse)).map(({ of, ...metric }) => ({
        ...metric,
        current: of(pulse.current),
        previous: of(pulse.previous),
    }));

export function trends(pulse: Pulse) {
    const { days } = pulse;
    const figures = figuresOf(itemized(pulse));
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

export const storeSteps: [string, (v: Visits) => number][] = [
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
