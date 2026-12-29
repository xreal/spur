import type { Channels } from '@/admin/sources';
import { isoDay, lengthOf, shift, type Period } from '@/lib/period';
import { demoProducts, total } from '@/workspace/catalog';
import { demoHour, today } from '@/workspace/report';
import { channels, day, dayNumber, figures, hours, random, shops, visitsIn, visitsOf } from './demo';
import type { Comparison, Overview, Slot, Stretch } from './overview';
import type { TopProduct } from './pulse';

// The overview's part of the demo fixture, in the shapes the server answers with. Like the rest of it, every value
// is a function of shop and calendar day, and the running day always stands at the same hour.

type Shop = (typeof shops)[string];

const back: Record<Exclude<Comparison, 'previous'>, number> = { week: 7, month: 28, year: 364 };

/** What a period can be held against, as analytics/comparison.go offers it. */
export function comparisonsOf(period: Period): { key: Comparison; period: Period }[] {
    const days = lengthOf(period);
    const keys: Comparison[] = [
        'previous',
        ...(days === 1 ? (['week'] as const) : []),
        ...(days < 28 ? (['month'] as const) : []),
        'year',
    ];
    return keys.map((key) => {
        const by = key === 'previous' ? days : back[key];
        return { key, period: { from: shift(period.from, -by), to: shift(period.to, -by) } };
    });
}

/** The comparisons a link asks for, the two nearest unless it says otherwise. */
export function chosenFrom(asked: string | null, period: Period): Comparison[] {
    if (asked === 'off') return [];
    const offered = comparisonsOf(period).map((c) => c.key);
    const keys = asked?.split(',') ?? [];
    const wanted = asked ? Math.min(keys.length, 2) : 2;
    const chosen = offered.filter((key) => keys.includes(key)).slice(0, wanted);
    for (const key of offered) if (chosen.length < wanted && !chosen.includes(key)) chosen.push(key);
    return offered.filter((key) => chosen.includes(key));
}

/** How much of each hour's trade a day has seen by its end. */
function rhythm(shop: Shop, date: Date) {
    const weights = hours.map((weight, h) => weight * (0.8 + 0.4 * random(dayNumber(date) * 53 + h + shop.seed)));
    const whole = weights.reduce((a, b) => a + b, 0);
    let sum = 0;
    return weights.map((weight) => (sum += weight / whole));
}

/** How much of the period's last day is over. */
const partOf = (shop: Shop, period: Period, running: boolean) => (running ? rhythm(shop, period.to)[demoHour - 1] : 1);

function hoursOf(shop: Shop, date: Date, until = 24): Slot[] {
    const whole = day(shop, date);
    const over = rhythm(shop, date);
    const between = (h: number, amount: number) =>
        h >= until ? 0 : Math.round(amount * over[h]) - Math.round(amount * (over[h - 1] ?? 0));
    return hours.map((_, h) => {
        const orders = between(h, whole.orders);
        const seen = Math.round(whole.visitors * over[Math.min(h, until - 1)]);
        const visitors = Math.round(between(h, whole.visitors) * 1.1);
        const counts = { visitors, orders, gross: between(h, whole.gross), refunds: between(h, whole.refunds) };
        return {
            ...figures(counts),
            reached: { visitors: seen, converted: Math.round(whole.orders * over[Math.min(h, until - 1)]) },
        };
    });
}

const add = (a: Slot, b: Slot): Slot => ({
    gross: a.gross + b.gross,
    refunds: a.refunds + b.refunds,
    revenue: a.revenue + b.revenue,
    orders: a.orders + b.orders,
    visitors: b.reached.visitors,
    converted: b.reached.converted,
    sales: a.sales &&
        b.sales && {
            gross: a.sales.gross + b.sales.gross,
            discounts: a.sales.discounts + b.sales.discounts,
            returns: a.sales.returns + b.sales.returns,
            net: a.sales.net + b.sales.net,
            shipping: a.sales.shipping + b.sales.shipping,
            tax: a.sales.tax + b.sales.tax,
        },
    reached: b.reached,
});

function stretch(shop: Shop, shopName: string, period: Period, running: boolean, current: boolean): Stretch {
    const days = Array.from({ length: lengthOf(period) }, (_, i) => shift(period.from, i));
    const until = running ? demoHour : 24;
    const stock = total(demoProducts(period, shopName, partOf(shop, period, running)));
    let reached = { visitors: 0, converted: 0 };
    const daily = days.map((date, i) => {
        const sum = hoursOf(shop, date, i === days.length - 1 ? until : 24)
            .slice(0, i === days.length - 1 ? until : 24)
            .reduce(add);
        reached = { visitors: reached.visitors + sum.visitors, converted: reached.converted + sum.converted };
        return { ...sum, reached };
    });
    const { reached: people, ...money } = daily.reduce(add);
    return {
        totals: {
            ...money,
            ...people,
            visits: visitsIn(shop, period, { ...people, orders: money.orders }),
        },
        stock: { views: stock.views, unavailable: stock.unavailable },
        slots: days.length === 1 ? hoursOf(shop, days[0], current ? until : 24) : daily,
    };
}

export function demoOverview(period: Period, shopName: string, against: Comparison[]) {
    const shop = shops[shopName];
    const running = period.to.getTime() === today.getTime();
    const offered = comparisonsOf(period);
    const earlier = against.map((key) => offered.find((c) => c.key === key)!);
    const days = ({ from, to }: Period) => ({ from: isoDay(from), to: isoDay(to) });
    const part = partOf(shop, period, running);

    const overview: Overview = {
        period: days(period),
        currency: 'EUR',
        hourly: lengthOf(period) === 1,
        running: running ? { until: demoHour, complete: demoHour } : null,
        current: stretch(shop, shopName, period, running, true),
        against: earlier.map((c) => ({
            comparison: c.key,
            period: days(c.period),
            ...stretch(shop, shopName, c.period, running, false),
        })),
    };

    // Every channel converts at its own rate, and drifts a little from day to day.
    const split = ({ totals }: Stretch, { from }: Period) => {
        const parts = channels.map((c, i) => {
            const drift = 0.82 + 0.36 * random(dayNumber(from) * 13 + i + shop.seed);
            return { key: c.key, visitors: c.share * drift, money: c.share * c.conversion * drift };
        });
        const people = parts.reduce((a, c) => a + c.visitors, 0);
        const money = parts.reduce((a, c) => a + c.money, 0);
        return parts.map((c) => {
            const orders = Math.round((totals.orders * c.money) / money);
            const visits = visitsOf({ visitors: Math.round((totals.visitors * c.visitors) / people), orders });
            return { key: c.key, visits, orders, revenue: Math.round(((totals.sales?.net ?? 0) * c.money) / money) };
        });
    };
    const before = overview.against.map((s, i) => split(s, earlier[i].period));
    const top: Channels = {
        period: days(period),
        currency: 'EUR',
        netSales: true,
        rows: split(overview.current, period)
            .map((row, i) => ({
                ...row,
                against: before.map((rows) => ({
                    visits: rows[i].visits.count,
                    orders: rows[i].orders,
                    revenue: rows[i].revenue,
                })),
            }))
            .toSorted((a, b) => b.revenue - a.revenue),
    };

    const sold = earlier.map((c) => demoProducts(c.period, shopName, part));
    const products: TopProduct[] = demoProducts(period, shopName, part)
        .map(({ sku, name, views, carts, units, unavailable }, i) => ({
            sku,
            name,
            views,
            carts,
            units,
            unavailable,
            against: sold.map((all) => ({
                views: all[i].views,
                carts: all[i].carts,
                units: all[i].units,
                unavailable: all[i].unavailable,
            })),
        }))
        .toSorted((a, b) => b.units - a.units);

    return { overview, channels: top, products, part };
}
