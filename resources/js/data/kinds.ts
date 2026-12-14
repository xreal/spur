/** The merchant's own figures Spur can read next to its own. */
export type Kind = 'ad_spend' | 'product_costs' | 'targets';

/** What one dataset holds: its rows, their campaigns or SKUs and the days they span. */
export type Summary = {
    kind: Kind;
    /** The columns a file names, the required ones first. */
    columns: string[];
    rows: number;
    keys: number;
    firstDay: string | null;
    lastDay: string | null;
};

export type Import = {
    id: number;
    dataset: Kind;
    source: 'upload' | 'api' | 'clear';
    /** The file's name, or the API key's. */
    name: string;
    by: string;
    lines: number;
    changed: number;
    firstDay: string | null;
    lastDay: string | null;
    createdAt: string;
};

/** How much of the period's sales carry a unit cost, and the best sellers that still lack one. */
export type Coverage = {
    period: { from: string; to: string };
    units: number;
    costedUnits: number;
    revenue: number;
    costedRevenue: number;
    uncosted: { sku: string; units: number; revenue: number }[];
};

type About = {
    title: string;
    /** What the dataset lets the boards show. */
    unlocks: string;
    required: number;
    /** What its keys are called, one and many. */
    keys?: [string, string];
    /** A file to start from, in the shape the import reads. */
    sample: string;
};

export const kinds: Record<Kind, About> = {
    ad_spend: {
        title: 'Ad spend',
        unlocks: 'ROAS and cost per order by day, channel and campaign; POAS once unit costs are in.',
        required: 2,
        keys: ['campaign', 'campaigns'],
        sample:
            'date,channel,campaign,spend\n' +
            '2026-11-01,paid_search,black-friday,120.50\n' +
            '2026-11-01,paid_social,,48.00\n',
    },
    product_costs: {
        title: 'Unit costs',
        unlocks: 'Cost of goods, gross profit and margin by day and product.',
        required: 2,
        keys: ['SKU', 'SKUs'],
        sample: 'sku,cost,valid_from\nSKU-123,12.40,\nSKU-123,13.10,2026-12-01\n',
    },
    targets: {
        title: 'Targets',
        unlocks: 'Net sales and orders against their target, spread evenly over each month’s days.',
        required: 1,
        sample: 'month,net_sales,orders\n2026-12,50000,1200\n',
    },
};

/** Spur's channel groups, which ad spend is booked to, paid ones first. */
export const channels = [
    'paid_search',
    'paid_social',
    'display',
    'video',
    'affiliate',
    'email',
    'sms',
    'organic_search',
    'organic_social',
    'referral',
    'ai',
    'direct',
];

const day = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' });

/** A stretch of days in the merchant's words; unit costs that always applied start at the beginning of time. */
export function span(first: string, last: string) {
    const from = first.startsWith('1970-') ? 'always' : day.format(Date.parse(first));
    return first === last ? from : from + ' to ' + day.format(Date.parse(last));
}
