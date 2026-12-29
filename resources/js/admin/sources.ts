import type { Series } from '@/charts/StackedArea';
import { ratio, type Visits } from '@/overview/pulse';
import type { Device } from './health';
import type { Reported } from './scope';

// The contract of handlers/acquisition and analytics/acquisition.go.

export type Breakdown = 'channels' | 'referrers' | 'campaigns' | 'landings';

export type SourceFilter = { acquisition: string; device: Device; landing: string };

/**
 * One row of a breakdown: the visits that began in the period with its channel group, referrer, campaign or
 * landing page, and the orders of carts that arrived that way with the money they moved in the period. Campaigns
 * name the source (or the click id standing in for one) and medium they were tagged with.
 */
export type Source = { key: string; source?: string; medium?: string; visits: Visits; orders: number; revenue: number };

/**
 * Money comes from the order ledger alone. Revenue is net sales once every order and refund of the period split
 * their money, else what buyers paid less what went back. Untracked orders reached the ledger without a cart any
 * tracked visit carried; under a filter nobody knows where they came from, so they count zero.
 */
export type Sources = Reported & {
    filter: SourceFilter;
    by: Breakdown;
    currency: string;
    netSales: boolean;
    rows: Source[];
    untracked: { orders: number; revenue: number };
};

/**
 * A channel group beside what it brought in each earlier stretch, in the order they were asked for. Revenue is null
 * where that stretch measured money differently: net sales never stand against what buyers paid.
 */
export type TopChannel = Source & { against: { visits: number; orders: number; revenue: number | null }[] };

/** All channel groups of a period, the ones that brought the most money first. */
export type Channels = Reported & { currency: string; netSales: boolean; rows: TopChannel[] };

/** A period's money per day and channel group; the orders without a tracked visit have the empty key. */
export type ChannelRevenue = Reported & {
    filter: SourceFilter;
    currency: string;
    netSales: boolean;
    channels: { key: string; total: number; days: number[] }[];
};

const channelNames: Record<string, string> = {
    direct: 'Direct',
    organic_search: 'Organic search',
    paid_search: 'Paid search',
    organic_social: 'Organic social',
    paid_social: 'Paid social',
    ai: 'AI assistants',
    email: 'Email',
    affiliate: 'Affiliates',
    display: 'Display',
    video: 'Video',
    sms: 'SMS',
    referral: 'Referrals',
    '': 'No tracked visit',
};

export const channelName = (key: string) => channelNames[key] ?? key;

export const measureName = (netSales: boolean) => (netSales ? 'Net sales' : 'Revenue');

/** Visits that bought, of all visits; a visit that saw no page can't bounce, so bounces divide landed visits. */
export const conversion = (visits: Visits) => ratio(visits.purchased, visits.count);
export const bounceRate = (visits: Visits) => ratio(visits.bounced, visits.landed);
export const perVisit = (amount: number, visits: Visits) => ratio(amount, visits.count);

/** The source's tags in one line, the way merchants write them: google / cpc. */
export const tags = (row: Source) => [row.source, row.medium].filter(Boolean).join(' / ');

/** Five stacked series at most: the four largest channels as they are, the rest folded into one. */
export function revenueSeries(revenue: ChannelRevenue, most = 5): Series[] {
    const kept = revenue.channels.length > most ? revenue.channels.slice(0, most - 1) : revenue.channels;
    const series = kept.map((c) => ({ key: c.key || 'untracked', label: channelName(c.key), values: c.days }));
    const rest = revenue.channels.slice(kept.length);
    if (rest.length) {
        series.push({
            key: 'other',
            label: 'Other',
            values: rest[0].days.map((_, day) => rest.reduce((sum, c) => sum + c.days[day], 0)),
        });
    }
    return series;
}
