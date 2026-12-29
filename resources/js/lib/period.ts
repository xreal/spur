import { formatDay } from './format';

// Calendar days are Dates at local midnight, so they print as the day they name.
export type Period = { from: Date; to: Date };

type PeriodChanges = Partial<Record<'from' | 'to' | 'compare', string | null>>;

/**
 * What the period controls read and change. `latest` is the last completed day, where the presets end;
 * `today`, where a report has it, can be picked as well.
 */
export type PeriodScope = {
    period: Period;
    compare: boolean;
    latest: Date;
    today?: Date;
    change: (changes: PeriodChanges) => void;
    /** Where a screen can hold the period against more than the one before it. */
    comparing?: Comparing;
};

/** The earlier periods on offer, the nearest first, and the keys of those in use. */
export type Comparing = {
    choices: { key: string; name: string; inText: string; period: Period }[];
    chosen: string[];
    most: number;
    choose: (keys: string[]) => void;
};

export const maxDays = 90;

export function shift(date: Date, days: number) {
    return new Date(date.getFullYear(), date.getMonth(), date.getDate() + days);
}

export const isoDay = (date: Date) =>
    [date.getFullYear(), String(date.getMonth() + 1).padStart(2, '0'), String(date.getDate()).padStart(2, '0')].join(
        '-',
    );

export const parseDay = (iso: string) => new Date(iso + 'T00:00:00');

export function lengthOf(period: Period) {
    return Math.round((period.to.getTime() - period.from.getTime()) / 86400000) + 1;
}

export const lastDays = (days: number, latest: Date): Period => ({ from: shift(latest, 1 - days), to: latest });

export const isToday = ({ period, today }: Pick<PeriodScope, 'period' | 'today'>) =>
    !!today && period.from.getTime() === today.getTime() && period.to.getTime() === today.getTime();

export function describePeriod(scope: Pick<PeriodScope, 'period' | 'latest' | 'today'>) {
    const { period, latest } = scope;
    const days = lengthOf(period);
    if (isToday(scope)) return 'today';
    if (period.to.getTime() === latest.getTime()) return days === 1 ? 'yesterday' : 'in the last ' + days + ' days';
    if (lengthOf(period) === 1) return 'on ' + formatDay(period.to);
    return 'from ' + formatDay(period.from) + ' to ' + formatDay(period.to);
}

export const formatRange = ({ from, to }: Period) =>
    from.getTime() === to.getTime() ? formatDay(from) : formatDay(from) + ' – ' + formatDay(to);

/** A range with its year where that is not the current one. */
export const dated = (period: Period) => {
    const year = period.to.getFullYear();
    return formatRange(period) + (year === new Date().getFullYear() ? '' : ', ' + year);
};

export function readPeriod(params: URLSearchParams, latest: Date, fallback = lastDays(30, latest)): Period {
    const from = parseDay(params.get('from') ?? '');
    const to = parseDay(params.get('to') ?? '');
    return from <= to && to <= latest && lengthOf({ from, to }) <= maxDays ? { from, to } : fallback;
}
