import { channelName } from '@/admin/sources';
import { deviceName } from '@/admin/audience';
import type { Days } from '@/admin/scope';
import { compact, duration, formatDay, moneyIn, number, percent } from '@/lib/format';
import { parseDay } from '@/lib/period';
import type { Unit } from './catalog';
import type { Dimension } from './layout';

/** Money arrives in minor units of the site's currency, a percent as a ratio, a duration in seconds. */
export type Format = 'integer' | 'decimal' | 'percent' | 'money' | 'duration';

export type Series = {
    period: Days;
    metric: string;
    unit: Unit;
    format: Format;
    rows: { key: string; value: number }[];
};

/** A widget's rows for the period and, for a KPI or trend while comparing, those of the period before. */
export type Figures = { current: Series; previous?: Series };

export type Formats = { value: (value: number) => string; axis: (value: number) => string };

const decimal = new Intl.NumberFormat('en-US', { maximumFractionDigits: 2 });

export function formatsOf(format: Format, currency: string): Formats {
    switch (format) {
        case 'integer':
            return { value: (value) => number(Math.round(value)), axis: compact };
        case 'percent':
            return { value: (value) => percent(value), axis: (value) => percent(value, 0) };
        case 'duration':
            return { value: duration, axis: duration };
        case 'money':
            return { value: moneyIn(currency).money, axis: moneyIn(currency).compactMoney };
        case 'decimal':
            return { value: (value) => decimal.format(value), axis: compact };
    }
}

/** The name of a row as the merchant knows it: a channel by its name, a day by its date. */
export function keyName(by: Dimension | undefined, key: string) {
    switch (by) {
        case 'day':
            return formatDay(parseDay(key));
        case 'channel':
            return channelName(key);
        case 'device':
            return deviceName(key);
        case 'presence':
            return key === 'with' ? 'With the event' : 'Without';
    }
    return key || 'Not set';
}
