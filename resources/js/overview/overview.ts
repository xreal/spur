import type { Days } from '@/admin/scope';
import { formatDay } from '@/lib/format';
import { casesOf, enough, type Rule } from '@/lib/change';
import { dated, formatRange, isToday, lengthOf, parseDay, shift, type Period, type PeriodScope } from '@/lib/period';
import { metricsOf, ratio, type Counts, type Metric, type PulseKey, type Totals } from './pulse';

// The contract of analytics/overview.go and analytics/comparison.go. The demo fixture produces it as well.

/** An earlier stretch of the same length: the one right before, or the same weekdays 1, 4 or 52 weeks earlier. */
export type Comparison = 'previous' | 'week' | 'month' | 'year';

/** One hour or day. Reached counts each visitor once from the start of the stretch, as they cannot be added up. */
export type Slot = Counts & { reached: { visitors: number; converted: number } };

export type Stretch = { totals: Totals; stock: { views: number; unavailable: number }; slots: Slot[] };

export type Earlier = Stretch & { comparison: Comparison; period: Days };

/**
 * A period beside the earlier ones it is held against: a single day by its 24 hours, anything longer by its days.
 * While the last day runs, all totals stop at the hour `until`, which rounds to the nearest; `complete` hours are
 * over. The hours of earlier days go on to midnight, so a chart can show where those days went.
 */
export type Overview = {
    period: Days;
    currency: string;
    hourly: boolean;
    running: { until: number; complete: number } | null;
    current: Stretch;
    against: Earlier[];
};

/** Whether anything at all was measured in a stretch. */
const recorded = ({ slots }: Stretch) => slots.some((slot) => slot.visitors || slot.orders || slot.refunds);

const measured = ({ slots }: Stretch) => slots.filter((slot) => slot.visitors || slot.orders || slot.refunds).length;

/**
 * Whether a stretch was measured on about as many days as the period. A shop that began to measure half way through
 * would otherwise seem to have grown ever since.
 */
const asComplete = (stretch: Stretch, { current, hourly }: Overview) =>
    hourly || Math.abs(measured(current) - measured(stretch)) <= current.slots.length / 5;

/**
 * An overview held only against stretches that can be compared: a shop that is new this year did not sell nothing
 * last year, nobody was counting. Only today may stand empty beside them, as that is how a broken script looks.
 */
export function comparable(overview: Overview): Overview {
    const { current, running } = overview;
    const against = overview.against.filter(
        (stretch) => recorded(stretch) && (recorded(current) || running) && asComplete(stretch, overview),
    );
    return against.length === overview.against.length ? overview : { ...overview, against };
}

export const periodOf = ({ from, to }: Days): Period => ({ from: parseDay(from), to: parseDay(to) });

const weekday = (date: Date, length: 'long' | 'short' = 'long') =>
    date.toLocaleDateString('en-US', { weekday: length });

/** How a period and what it is compared with are called: in full, in a column heading, and inside a sentence. */
export type Name = {
    name: string;
    short: string;
    inText: string;
    /** How much of a change comes from the stretch being cut at a full hour instead of this very minute. */
    slack?: number;
    /** Not measured well enough to hold anything against it. */
    left?: boolean;
};

const longDay = (date: Date) =>
    date.toLocaleDateString('en-US', {
        weekday: 'long',
        month: 'long',
        day: 'numeric',
        year: date.getFullYear() === new Date().getFullYear() ? undefined : 'numeric',
    });

const named = (name: string, short = name, inText = name.charAt(0).toLowerCase() + name.slice(1)): Name => ({
    name,
    short,
    inText,
});

/** A period's own name also heads the page, where a range that ends yesterday counts its days. */
export function nameOf(period: Period, today: Date): Name & { title: string } {
    const range = formatRange(period);
    const days = lengthOf(period);
    const endsYesterday = period.to.getTime() === shift(today, -1).getTime();
    if (isToday({ period, today })) return { ...named('Today'), title: 'Today' };
    if (days > 1) {
        const title = endsYesterday ? `Last ${days} days` : range;
        return { ...named(range, 'This period', 'this period'), title };
    }
    // Against "yesterday" and "day before", a day goes by its date.
    const dayName = dated(period);
    return { ...named(dayName, dayName, dayName), title: endsYesterday ? 'Yesterday' : longDay(period.to) };
}

/** Tells why a stretch that was asked for is not there. */
function unmeasured(overview: Overview, period: Period, today: Date) {
    const { current, running, against } = overview;
    if (!recorded(current) && !running) return ' Nothing was measured, so there is nothing to compare.';
    const partly = against
        .filter((stretch) => recorded(stretch) && !asComplete(stretch, overview))
        .map((stretch) => {
            const { name } = comparisonName(stretch.comparison, period, today);
            const days = current.slots.length;
            return ` ${name} is left out: ${measured(stretch)} of its ${days} days were measured, ${measured(current)} of these.`;
        });
    return partly.join('') + never(overview, period, today);
}

function never(overview: Overview, period: Period, today: Date) {
    const missing = overview.against.filter((stretch) => !recorded(stretch)).map((stretch) => stretch.comparison);
    if (!missing.length) return '';
    const names = namesOf(missing, period, today);
    return ` Nothing was measured ${names.map((name) => unmeasuredIn(name)).join(' or ')}.`;
}

const unmeasuredIn = ({ inText }: Name) => (inText.startsWith('the ') ? 'in ' + inText : inText);

/** What the figures cover, and where the comparisons stop while the last day is still running. */
export function summaryOf({ period, today }: Pick<PeriodScope, 'period' | 'today'>, overview?: Overview) {
    const single = lengthOf(period) === 1;
    const covers = single ? longDay(period.to) : formatRange(period);
    if (!today || period.to.getTime() !== today.getTime()) {
        // What the title says already is not said again.
        const alone = single ? 'All day long' : covers;
        if (!overview) return alone + '.';
        const earlier = comparable(overview).against.map((stretch) => dated(periodOf(stretch.period)));
        const held = earlier.length ? 'gainst ' + earlier.join(' and ') : '';
        const titled = single || nameOf(period, today ?? period.to).title === covers;
        const told = !held ? alone : titled ? 'A' + held : covers + ', a' + held;
        return told + '.' + unmeasured(overview, period, today ?? period.to);
    }
    if (!overview?.running || !overview.against.length) return covers + ', so far.';
    const missing = unmeasured(overview, period, today);
    if (!comparable(overview).against.length) return covers + ', so far.' + missing;
    const { until } = overview.running;
    if (single && until === 0) return covers + '. The day has only just begun, so there is nothing to compare yet.';
    if (single) return `${covers}, so far. Comparisons stop at ${hour(until)}.${missing}`;
    return `Today is still running, so the last day of each comparison stops at ${hour(until)}.${missing}`;
}

/** The share of product views that found the product sold out, where the shop sends its stock. */
export const soldOutViews = ({ stock }: Stretch) => ratio(stock.unavailable, stock.views);

/** Whether that is worth a notice: many such views, or clearly more than before. The usual few are no news. */
export function missesSales({ current, against }: Overview) {
    const share = soldOutViews(current);
    if (share === null || current.stock.unavailable < 10) return false;
    return share >= 0.1 || against.some((stretch) => share > 1.5 * (soldOutViews(stretch) ?? share));
}

export function comparisonName(comparison: Comparison, period: Period, today: Date): Name {
    const days = lengthOf(period);
    switch (comparison) {
        case 'previous':
            if (days > 1) return named(`Previous ${days} days`, `Prev. ${days}`, `the previous ${days} days`);
            if (isToday({ period, today })) return named('Yesterday');
            return named('Day before', formatDay(shift(period.to, -1)), 'the day before');
        case 'week':
            // Seen from today "last Tuesday" is one certain day; seen from an earlier day it could be two.
            return isToday({ period, today })
                ? named('Last ' + weekday(period.to), 'Last ' + weekday(period.to, 'short'))
                : named('Week before', formatDay(shift(period.to, -7)), 'the week before');
        case 'month':
            return named('4 weeks earlier', '4 wk ago');
        case 'year':
            return named('Last year');
    }
}

/** What the earlier stretches of a period are called, in the order they were asked for. */
export const namesOf = (against: Comparison[], period: Period, today: Date) =>
    against.map((comparison) => comparisonName(comparison, period, today));

/** The names of the stretches an overview is held against, with the slack its cut leaves in each. */
export function heldAgainst({ period, hourly, running, against }: Overview, today: Date): Name[] {
    const names = namesOf(
        against.map((stretch) => stretch.comparison),
        periodOf(period),
        today,
    );
    if (!hourly || !running) return names;
    const { until } = running;
    return names.map((name, i) => {
        const { slots, totals } = against[i];
        const around = Math.max(slots[until - 1]?.visitors ?? 0, slots[until]?.visitors ?? 0);
        return { ...name, slack: totals.visitors ? around / 2 / totals.visitors : 0 };
    });
}

const splits = (overview: Overview) => overview.current.totals.sales !== null;

/** The six figures as this overview reads them: in net sales once the shop split all money of the period. */
export const figuresOf = (overview: Overview): Metric[] => metricsOf(overview.currency, splits(overview));

/** Nobody counts the orders that came back; about one in ten does. */
export const returnsBehind = (orders: number) => orders / 10;

/** How a change of the metric is judged, given what was counted on both sides. */
export function ruleOf(metric: Metric, now: Counts, then: Counts, slack = 0): Rule {
    const { key, inverse, points, brief } = metric;
    const cases = {
        revenue: then.orders,
        orders: then.orders,
        conversion: casesOf(then.converted, then.visitors, now.visitors),
        aov: Math.min(now.orders, then.orders),
        visitors: then.visitors,
        refunds: returnsBehind(then.orders),
    }[key];
    return {
        inverse,
        points,
        pieces: key === 'orders' || key === 'visitors',
        cases,
        // A rate or an average hardly depends on when the day is cut.
        tolerance: points || key === 'aov' ? 0 : slack,
        write: brief,
    };
}

const nothing: Counts = {
    gross: 0,
    refunds: 0,
    revenue: 0,
    orders: 0,
    visitors: 0,
    converted: 0,
    sales: { gross: 0, discounts: 0, returns: 0, net: 0, shipping: 0, tax: 0 },
};

function add(a: Counts, slot: Slot): Counts {
    const { sales } = slot;
    return {
        gross: a.gross + slot.gross,
        refunds: a.refunds + slot.refunds,
        revenue: a.revenue + slot.revenue,
        orders: a.orders + slot.orders,
        visitors: slot.reached.visitors,
        converted: slot.reached.converted,
        // One order without a split leaves every sum it is part of without one.
        sales: a.sales &&
            sales && {
                gross: a.sales.gross + sales.gross,
                discounts: a.sales.discounts + sales.discounts,
                returns: a.sales.returns + sales.returns,
                net: a.sales.net + sales.net,
                shipping: a.sales.shipping + sales.shipping,
                tax: a.sales.tax + sales.tax,
            },
    };
}

/** The counts from the start of the stretch to the end of each slot. */
function runningCounts(slots: Slot[]): Counts[] {
    let sum = nothing;
    return slots.map((slot) => (sum = add(sum, slot)));
}

const hour = (n: number) => String(n).padStart(2, '0') + ':00';

/** One metric over the period and over each earlier one, on the same places of one axis. */
export type Lines = {
    ticks: string[];
    /** What each place covers, in words. */
    headings: string[];
    now: (number | null)[];
    earlier: (number | null)[][];
    /** What was counted at each place, first now and then in the earlier stretches; null where nothing shows. */
    counts: (Counts | null)[][];
};

/**
 * A race goes on for `ahead` hours past the present: enough to see where the earlier days went, not to dwarf this one.
 */
export function linesOf(overview: Overview, metric: Metric, total: boolean, ahead = 3): Lines {
    const [ticks, headings, counts] = countsOf(overview, total, ahead);
    const [now, ...earlier] = counts.map((line) => line.map((slot) => slot && metric.of(slot)));
    return { ticks, headings, now, earlier, counts };
}

function countsOf(overview: Overview, total: boolean, ahead: number): [string[], string[], (Counts | null)[][]] {
    const { hourly, running, current, against, period } = overview;
    const from = parseDay(period.from);
    const stretches = [current, ...against].map(({ slots }) => slots);
    if (!hourly) {
        const days = current.slots.map((_, i) => shift(from, i));
        // Day by day, a running one would end every line in a slump. Added up, all stop at the same hour.
        const over = running && !total ? days.length - 1 : days.length;
        return [
            days.map((day) => day.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })),
            days.map((day) =>
                total
                    ? formatRange({ from, to: day })
                    : day.toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' }),
            ),
            stretches.map((slots) => (total ? runningCounts(slots) : slots).map((slot, i) => (i < over ? slot : null))),
        ];
    }

    // Hour by hour, the running one waits until it is over: a few minutes of it would read as a slump.
    if (!total) {
        const over = running ? Math.max(running.complete, 1) : 24;
        return [
            Array.from({ length: 24 }, (_, i) => hour(i)),
            Array.from({ length: 24 }, (_, i) => `${hour(i)} – ${hour(i + 1)}`),
            stretches.map((slots, line) => slots.map((slot, i) => (line || i < over ? slot : null))),
        ];
    }

    // Added up, the axis marks points in time: everything until 0:00, 1:00 and so on, up to midnight.
    const until = running?.until ?? 24;
    const end = Math.min(24, Math.max(until + ahead, 6));
    const [now, ...earlier] = stretches.map((slots) => [nothing, ...runningCounts(slots)].slice(0, end + 1));
    return [
        Array.from({ length: end + 1 }, (_, i) => hour(i)),
        Array.from({ length: end + 1 }, (_, i) => (running && i === until ? 'Now' : 'Until ' + hour(i))),
        [now.map((sum, i) => (i < until ? sum : i === until ? current.totals : null)), ...earlier],
    ];
}

/** Where an earlier day ended up by midnight, for the metric. */
export const endOf = (metric: Metric, { slots }: Stretch) => metric.of(runningCounts(slots).at(-1) ?? nothing);

/** One thing that moved a figure: what it was and is, and how much of the difference it made. */
export type Reason = Factor & {
    share: number;
    /** The remainder that none of the others explains. */
    rest?: boolean;
};

type Factor = {
    label: string;
    now: number;
    before: number;
    /** Whether the change of this part alone is more than chance. */
    rule: Rule;
    format: (value: number) => string;
    /** Told as a percentage, which may take another decimal to show a difference at all. */
    rate?: boolean;
};

/**
 * Splits the change of a product into what each factor added. Logarithmic shares are the one split that adds up
 * exactly and does not depend on the order of the factors. A factor at zero has no share to give.
 */
function multiplied(now: number, then: number, factors: Factor[]): Reason[] | null {
    if (factors.some((f) => !(f.now > 0 && f.before > 0))) return null;
    const mean = Math.abs(now - then) < 1e-12 ? now : (now - then) / Math.log(now / then);
    return factors.map((factor) => ({ ...factor, share: mean * Math.log(factor.now / factor.before) }));
}

const percentage = (value: number) => (value * 100).toFixed(1) + '%';

/**
 * What moved a figure since `then`, the parts adding up to the whole change. Null where nothing can be told: the
 * earlier stretch did not split its money, a factor is missing, or too few orders stand behind either side.
 */
export function reasonsFor(key: PulseKey, metrics: Metric[], now: Totals, then: Totals, slack = 0): Reason[] | null {
    if (key !== 'visitors' && Math.min(now.orders, then.orders) < enough) return null;
    const metric = (key: PulseKey) => metrics.find((m) => m.key === key)!;
    const figure = (key: PulseKey) => ({
        ...metric(key),
        now: metric(key).of(now),
        before: metric(key).of(then),
        format: metric(key).brief,
        rule: ruleOf(metric(key), now, then, slack),
    });
    const whole = figure(key);
    if (whole.now === null || whole.before === null) return null;

    const aov = figure('aov');
    const visitors: Factor = {
        label: 'Visitors',
        now: now.visitors,
        before: then.visitors,
        format: metric('visitors').brief,
        rule: figure('visitors').rule,
    };
    const buying: Factor = {
        label: 'Orders per visitor',
        now: ratio(now.orders, now.visitors) ?? 0,
        before: ratio(then.orders, then.visitors) ?? 0,
        format: metric('conversion').format,
        rule: figure('conversion').rule,
        rate: true,
    };
    const visits = [now.visits, then.visits];
    const step = (
        label: string,
        part: 'viewed' | 'carted' | 'checkedOut' | 'purchased',
        of: 'count' | 'viewed' | 'carted' | 'checkedOut',
    ): Factor => {
        const [a, b] = visits.map((v) => ratio(v[part], v[of]) ?? 0);
        const cases = casesOf(then.visits[part], then.visits[of], now.visits[of]);
        return { label, now: a, before: b, format: percentage, rule: { points: true, cases }, rate: true };
    };

    switch (key) {
        case 'revenue': {
            const refunds = figure('refunds');
            if (aov.now === null || aov.before === null || refunds.now === null || refunds.before === null) return null;
            const value: Factor = { ...aov, now: aov.now, before: aov.before };
            const sold = multiplied(now.orders * aov.now, then.orders * aov.before, [visitors, buying, value]);
            return (
                sold && [
                    ...sold,
                    { ...refunds, now: refunds.now, before: refunds.before, share: refunds.before - refunds.now },
                ]
            );
        }
        case 'orders':
            return multiplied(now.orders, then.orders, [visitors, buying]);
        case 'conversion': {
            const parts = multiplied(whole.now, whole.before, [
                step('Saw a product', 'viewed', 'count'),
                step('Carts per view', 'carted', 'viewed'),
                step('Checkouts per cart', 'checkedOut', 'carted'),
                step('Buys per checkout', 'purchased', 'checkedOut'),
            ]);
            if (!parts) return null;
            // The steps count visits that bought, the rate visitors who did, and the two never match exactly.
            const rest = whole.now - whole.before - parts.reduce((sum, part) => sum + part.share, 0);
            return [
                ...parts,
                {
                    label: 'Everything else',
                    now: 0,
                    before: 0,
                    format: percentage,
                    share: rest,
                    rule: { neutral: true },
                    rest: true,
                },
            ];
        }
        case 'aov': {
            if (!now.sales || !then.sales) return null;
            const goods = [now.sales.gross / now.orders, then.sales.gross / then.orders];
            const { rule } = whole;
            const off = [now.sales.discounts / now.orders, then.sales.discounts / then.orders];
            return [
                {
                    label: 'Goods per order',
                    now: goods[0],
                    before: goods[1],
                    format: whole.format,
                    share: goods[0] - goods[1],
                    rule,
                },
                {
                    label: 'Discount per order',
                    now: off[0],
                    before: off[1],
                    format: whole.format,
                    share: off[1] - off[0],
                    rule,
                },
            ];
        }
        case 'refunds': {
            if (aov.now === null || aov.before === null) return null;
            const sold = [now.orders * aov.now, then.orders * aov.before];
            return multiplied(whole.now, whole.before, [
                {
                    label: 'Sales before ' + whole.label.toLowerCase(),
                    now: sold[0],
                    before: sold[1],
                    format: whole.format,
                    // More sales bring more returns, which is no bad news.
                    rule: { neutral: true },
                },
                {
                    label: 'Share sent back',
                    now: whole.now / sold[0],
                    before: whole.before / sold[1],
                    format: percentage,
                    rule: whole.rule,
                    rate: true,
                },
            ]);
        }
        case 'visitors':
            return null;
    }
}

/** A difference with its sign, in the metric's own terms. */
export function signed(metric: Pick<Metric, 'format' | 'points'>, change: number) {
    const amount = metric.points ? (Math.abs(change) * 100).toFixed(2) + ' pts' : metric.format(Math.abs(change));
    return (change < 0 ? '−' : '+') + amount;
}
