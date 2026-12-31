const integer = new Intl.NumberFormat('en-US');
const short = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 });

export const number = (value: number) => integer.format(value);
const millions = new Intl.NumberFormat('en-US', {
    notation: 'compact',
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
});
/** In full below a million, where a count would outgrow its place: 998,120, then 1.25M. */
export const brief = (value: number) => (Math.abs(value) < 1e6 ? number(value) : millions.format(value));
export const compact = (value: number) => short.format(value);
export const percent = (ratio: number, digits = 1) => (ratio * 100).toFixed(digits) + '%';

const sizes = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];

/** A size in steps of 1000, the way disks are sold and alerts write them. */
export function bytes(size: number) {
    const step = Math.min(sizes.length - 1, Math.max(0, Math.floor(Math.log10(Math.max(1, Math.abs(size))) / 3)));
    const value = size / 1000 ** step;
    return value.toFixed(step && Math.abs(value) < 100 ? 1 : 0) + ' ' + sizes[step];
}

export const formatDay = (date: Date) => date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
export const formatMonth = (date: Date) => date.toLocaleDateString('en-US', { month: 'short', year: 'numeric' });

const date = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
const time = { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' } as const;
const moment = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', ...time });
const clock = new Intl.DateTimeFormat('en-US', time);
const second = new Intl.DateTimeFormat('en-US', { ...time, second: '2-digit' });

// Moments arrive as ISO strings and show in the reader's own time zone: Dec 15, 2026, then Dec 15, 13:32, then
// the time alone for what happened just now.
export const formatDate = (iso: string) => date.format(Date.parse(iso));
export const formatMoment = (iso: string) => moment.format(Date.parse(iso));
export const formatClock = (iso: string) => clock.format(Date.parse(iso));
export const formatSecond = (iso: string) => second.format(Date.parse(iso));

export const duration = (seconds: number) => {
    const whole = Math.round(seconds);
    return whole < 60 ? whole + 's' : Math.floor(whole / 60) + 'm ' + (whole % 60) + 's';
};

type MoneyFormat = Record<'money' | 'wholeMoney' | 'briefMoney' | 'compactMoney', (cents: number) => string>;

const moneyFormats = new Map<string, MoneyFormat>();

// Amounts arrive in minor units. Those matter below a thousand: a €28.95 order is not a €29 order.
export function moneyIn(currency: string): MoneyFormat {
    const known = moneyFormats.get(currency);
    if (known) return known;
    const exact = new Intl.NumberFormat('en-US', { style: 'currency', currency });
    const whole = new Intl.NumberFormat('en-US', { style: 'currency', currency, maximumFractionDigits: 0 });
    const short = new Intl.NumberFormat('en-US', {
        style: 'currency',
        currency,
        notation: 'compact',
        maximumFractionDigits: 1,
    });
    const millions = new Intl.NumberFormat('en-US', {
        style: 'currency',
        currency,
        notation: 'compact',
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
    });
    const minor = 10 ** (exact.resolvedOptions().maximumFractionDigits ?? 2);
    const below = (cents: number) => Math.abs(cents) < 1000 * minor;
    const money = (cents: number) => (below(cents) ? exact : whole).format(cents / minor);
    const format = {
        money,
        // In full below a million, as `brief` writes counts.
        briefMoney: (cents: number) => (Math.abs(cents) < 1e6 * minor ? money(cents) : millions.format(cents / minor)),
        // Beside larger amounts, for which money drops the minor units anyway.
        wholeMoney: (cents: number) => whole.format(cents / minor),
        // Compact notation only shortens from a thousand on; below it, it would print €838.7.
        compactMoney: (cents: number) => (below(cents) ? whole : short).format(cents / minor),
    };
    moneyFormats.set(currency, format);
    return format;
}

export const { money, compactMoney } = moneyIn('EUR');
