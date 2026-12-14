import type { CohortRow } from '@/charts/Cohort';
import type { Column } from '@/charts/Columns';
import { formatMonth, moneyIn, number } from '@/lib/format';
import { parseDay } from '@/lib/period';
import { ratio } from '@/overview/pulse';
import type { Reported } from './scope';

// The contract of handlers/customers and analytics/customers.go, order_values.go and journeys.go.

/**
 * What one kind of buyer brought: their orders, how many buyers placed them, the value of those orders as the pulse
 * measures an average order, and the money all their orders' entries moved in the period, refunds of earlier orders
 * included.
 */
export type BuyerFigures = { orders: number; buyers: number; ordered: number; revenue: number };

export type BuyerKind = 'new' | 'returning' | 'unrecognized';

export type BuyerMix = Record<BuyerKind, BuyerFigures>;

/**
 * Buyers are told by the anonymous customer id a shop's order webhooks carry, else by a browser whose visitor
 * consented. Money is net sales once every entry of both periods split it. firstOrder is the oldest order Spur knows:
 * buyers who ordered before it count as new.
 */
export type Customers = Reported & {
    currency: string;
    netSales: boolean;
    firstOrder: string | null;
    current: BuyerMix;
    previous: BuyerMix;
};

/** Buyers of a first-order month and how many ordered again in each month after it that has begun. */
export type Cohort = { month: string; buyers: number; returned: number[] };
export type Cohorts = Reported & { months: Cohort[] };

/** Orders worth at least `from` and less than `to` minor units; the last band is open when `to` is 0. */
export type ValueBand = { from: number; to: number; orders: number };
export type OrderValues = Reported & {
    currency: string;
    netSales: boolean;
    orders: number;
    median: number;
    average: number;
    bands: ValueBand[];
};

/** Buyers whose way to a first purchase took at least `from` and less than `to` days or visits; 0 leaves it open. */
export type JourneyBand = { from: number; to: number; buyers: number };
export type Journeys = Reported & {
    buyers: number;
    medianDays: number;
    medianVisits: number;
    days: JourneyBand[];
    visits: JourneyBand[];
    /** Visits that bought in the period, and those of consented visitors among them. */
    consented: number;
    purchaseVisits: number;
};

export const buyerKinds: { kind: BuyerKind; label: string }[] = [
    { kind: 'new', label: 'New buyers' },
    { kind: 'returning', label: 'Returning buyers' },
    { kind: 'unrecognized', label: 'Not recognized' },
];

export const totalOrders = (mix: BuyerMix) => mix.new.orders + mix.returning.orders + mix.unrecognized.orders;

/** Of the orders whose buyer Spur could tell, the share placed by buyers who had ordered before. */
export const returningShare = (mix: BuyerMix) => ratio(mix.returning.orders, mix.new.orders + mix.returning.orders);

export const averageOrder = (figures: BuyerFigures) => ratio(figures.ordered, figures.orders);

const cohortColumns = 6;

/** Rates of the first-time buyers who ordered again; months that haven't begun stay open, never zero. */
export function cohortRows(cohorts: Cohorts): CohortRow[] {
    return cohorts.months.map(({ month, buyers, returned }) => ({
        label: formatMonth(parseDay(month)),
        size: buyers,
        rates: Array.from({ length: cohortColumns }, (_, i) =>
            i < returned.length && buyers ? returned[i] / buyers : null,
        ),
    }));
}

export const cohortHeadings = Array.from({ length: cohortColumns }, (_, i) => 'M' + (i + 1));

/** Bands as columns, the one holding the median in the accent, and how to read one aloud. */
export function valueColumns(values: OrderValues) {
    const { money, compactMoney } = moneyIn(values.currency);
    const ranges = new Map<string, string>();
    const columns: Column[] = values.bands.map((band) => {
        const label = compactMoney(band.from) + (band.to ? '' : '+');
        ranges.set(label, band.to ? money(band.from) + '–' + money(band.to - 1) : money(band.from) + ' or more');
        return {
            label,
            value: band.orders,
            emphasis: values.median >= band.from && (!band.to || values.median < band.to),
        };
    });
    const describe = (column: Column) =>
        ranges.get(column.label) + ' · ' + number(column.value) + (column.value === 1 ? ' order' : ' orders');
    return { columns, describe };
}

/** A band of days or visits in words: "Same day", "2–7 days", "11+ visits". */
export function journeyLabel(band: JourneyBand, unit: 'day' | 'visit') {
    if (unit === 'day' && band.from === 0 && band.to === 1) return 'Same day';
    const plural = (n: number) => (n === 1 ? unit : unit + 's');
    if (!band.to) return band.from + '+ ' + unit + 's';
    if (band.to - band.from === 1) return band.from + ' ' + plural(band.from);
    return band.from + '–' + (band.to - 1) + ' ' + unit + 's';
}
