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
    return 'from ' + formatDay(period.from) + ' to ' + formatDay(period.to);
}

export const formatRange = ({ from, to }: Period) =>
    from.getTime() === to.getTime() ? formatDay(from) : formatDay(from) + ' – ' + formatDay(to);

export function readPeriod(params: URLSearchParams, latest: Date): Period {
    const from = parseDay(params.get('from') ?? '');
    const to = parseDay(params.get('to') ?? '');
    return from <= to && to <= latest && lengthOf({ from, to }) <= maxDays ? { from, to } : lastDays(30, latest);
}
