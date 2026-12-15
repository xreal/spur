const integer = new Intl.NumberFormat('en-US');
const short = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 });

export const number = (value: number) => integer.format(value);
export const compact = (value: number) => short.format(value);
export const percent = (ratio: number, digits = 1) => (ratio * 100).toFixed(digits) + '%';
export const formatDay = (date: Date) => date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
export const formatMonth = (date: Date) => date.toLocaleDateString('en-US', { month: 'short', year: 'numeric' });

const date = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
const moment = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
const clock = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' });
const second = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit', second: '2-digit' });

// Moments arrive as ISO strings and show in the reader's own time zone: Dec 15, 2026, then Dec 15, 1:32 PM, then
// the time alone for what happened just now.
export const formatDate = (iso: string) => date.format(Date.parse(iso));
export const formatMoment = (iso: string) => moment.format(Date.parse(iso));
export const formatClock = (iso: string) => clock.format(Date.parse(iso));
export const formatSecond = (iso: string) => second.format(Date.parse(iso));

export const duration = (seconds: number) => {
    const whole = Math.round(seconds);
    return whole < 60 ? whole + 's' : Math.floor(whole / 60) + 'm ' + (whole % 60) + 's';
};

type MoneyFormat = { money: (cents: number) => string; compactMoney: (cents: number) => string };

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
    const minor = 10 ** (exact.resolvedOptions().maximumFractionDigits ?? 2);
    const below = (cents: number) => Math.abs(cents) < 1000 * minor;
    const format = {
        money: (cents: number) => (below(cents) ? exact : whole).format(cents / minor),
        // Compact notation only shortens from a thousand on; below it, it would print €838.7.
        compactMoney: (cents: number) => (below(cents) ? whole : short).format(cents / minor),
    };
    moneyFormats.set(currency, format);
    return format;
}

export const { money, compactMoney } = moneyIn('EUR');
