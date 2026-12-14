import type { Visits } from '@/overview/pulse';
import type { Device } from './health';
import type { Days, Reported } from './scope';

// The contract of handlers/audience and analytics/audience.go.

export type Dimension =
    | 'countries'
    | 'regions'
    | 'cities'
    | 'languages'
    | 'devices'
    | 'systems'
    | 'system_versions'
    | 'browsers'
    | 'browser_versions';

export type AudienceFilter = {
    country: string;
    region: string;
    language: string;
    device: Device;
    os: string;
    browser: string;
};

export type FilterKey = keyof AudienceFilter;

/**
 * One row of an audience report: the visits that began in the period from its place, language, device, system or
 * browser, and the orders of carts bought that way with the money they moved in the period.
 */
export type Segment = { key: string; visits: Visits; orders: number; revenue: number };

/**
 * A report names the filters it applied and those its rollup can honour at all (`narrows`); the others in force
 * leave it untouched. Total counts every visit under its filter, rows without a key too: it is the average each
 * row is measured against. Money comes from the order ledger alone, net sales once every entry splits it.
 */
export type Segments = Reported & {
    filter: AudienceFilter;
    narrows: FilterKey[];
    by: Dimension;
    currency: string;
    netSales: boolean;
    total: Visits;
    rows: Segment[];
};

/** A report answers the filters as they stand when it was read for this period and every filter it honours. */
export const answers = (segments: Segments, period: Days, filter: AudienceFilter) =>
    segments.period.from === period.from &&
    segments.period.to === period.to &&
    segments.narrows.every((key) => segments.filter[key] === filter[key]);

/** The filters in force that a report cannot narrow by. */
export const ignored = (segments: Segments, filter: AudienceFilter) =>
    (Object.keys(filter) as FilterKey[]).filter((key) => filter[key] && !segments.narrows.includes(key));

export const filterNames: Record<FilterKey, string> = {
    country: 'country',
    region: 'region',
    language: 'language',
    device: 'device',
    os: 'operating system',
    browser: 'browser',
};

const regions = new Intl.DisplayNames(['en'], { type: 'region', fallback: 'code' });
const languages = new Intl.DisplayNames(['en'], { type: 'language', fallback: 'code' });

/** Names may be unknown to the browser, or not a code at all; then the code is the name. */
function named(names: Intl.DisplayNames, code: string) {
    try {
        return names.of(code) ?? code;
    } catch {
        return code;
    }
}

export const countryName = (code: string) => named(regions, code);
export const languageName = (tag: string) => named(languages, tag);

const devices: Record<string, string> = { mobile: 'Mobile', desktop: 'Desktop', tablet: 'Tablet' };
export const deviceName = (key: string) => devices[key] ?? key;

/**
 * How far a row's purchases stray from what the average predicts, in standard deviations. Counts swing by about
 * √n on their own, so only beyond two of those swings is a difference real. A row that
 * should bring less than one purchase says nothing either way, and one must expect more than four to fall that far.
 */
export function deviation(visits: Visits, average: number | null) {
    const expected = visits.count * (average ?? 0);
    return expected >= 1 ? (visits.purchased - expected) / Math.sqrt(expected) : 0;
}

export const stands = (visits: Visits, average: number | null) => Math.abs(deviation(visits, average)) > 2;
