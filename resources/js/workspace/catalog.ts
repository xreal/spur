import { lengthOf, shift, type Period } from '@/lib/period';
import type { Totals } from './metrics';
import { yesterday } from './report';

const catalog = [
    {
        name: 'Fjord lounge chair',
        sku: 'FJ-101',
        category: 'Seating',
        views: 1480,
        carts: 264,
        units: 118,
        unavailable: 320,
    },
    {
        name: 'Halo table lamp',
        sku: 'HL-204',
        category: 'Lighting',
        views: 1120,
        carts: 201,
        units: 94,
        unavailable: 180,
    },
    {
        name: 'Orbit coffee table',
        sku: 'OR-305',
        category: 'Tables',
        views: 940,
        carts: 145,
        units: 62,
        unavailable: 0,
    },
    {
        name: 'Sora armchair',
        sku: 'SR-108',
        category: 'Seating',
        views: 800,
        carts: 97,
        units: 36,
        unavailable: 480,
    },
    {
        name: 'Dune pendant',
        sku: 'DN-209',
        category: 'Lighting',
        views: 660,
        carts: 117,
        units: 42,
        unavailable: 220,
    },
];

// Product volume relative to Forma Studio; Atelier Oslo sells a different mix, so its scale varies per product.
const sizes: Record<string, number> = { 'Forma Studio': 1, 'Nordhaus Home': 800 };

export type Product = (typeof catalog)[number] & { daily: Totals[]; previous: Totals[] };

export function total(rows: Totals[]): Totals {
    return rows.reduce(
        (a, b) => ({
            views: a.views + b.views,
            carts: a.carts + b.carts,
            units: a.units + b.units,
            unavailable: a.unavailable + b.unavailable,
        }),
        { views: 0, carts: 0, units: 0, unavailable: 0 },
    );
}

// Split the reference month's exact fixture totals into whole daily counts.
const weights = [
    10, 14, 13, 18, 10, 9, 14, 22, 18, 19, 12, 15, 18, 26, 19, 16, 18, 11, 15, 21, 19, 25, 30, 22, 15, 19, 18, 24, 29,
    26,
];
function distribute(amount: number, offset: number) {
    const sum = weights.reduce((n, value) => n + value, 0);
    let running = 0;
    return weights.map((_, i) => {
        const before = Math.round(running);
        running += (amount * weights[(i + offset) % weights.length]) / sum;
        return Math.round(running) - before;
    });
}

const partOf = (day: Totals, part: number): Totals => ({
    views: Math.round(day.views * part),
    carts: Math.round(day.carts * part),
    units: Math.round(day.units * part),
    unavailable: Math.round(day.unavailable * part),
});

/** Part is how much of the period's last day is over; the same part counts of the period before. */
export function demoProducts(period: Period, shop: string, part = 1): Product[] {
    const length = lengthOf(period);
    const end = lengthOf({ from: period.to, to: yesterday }) - 1;
    return catalog.map((item, index) => {
        const shopScale = sizes[shop] ?? 0.48 + index * 0.12;
        function month(ago: number) {
            const scale = shopScale * (ago === 0 ? 1 : 0.89 + 0.05 * (((index * 3 + ago * 2) % 5) - 2));
            const offset = (index > 2 ? index : 0) + ago * 7;
            const views = distribute(item.views * scale, offset);
            const carts = distribute(item.carts * scale * (ago ? 0.96 : 1), index + ago * 5);
            const units = distribute(item.units * scale * (ago ? 1.05 : 1), index + 2 + ago * 3);
            const unavailable = distribute(item.unavailable * scale * (ago ? 3 / 8 : 1), offset);
            return views.map((value, i) => ({
                views: value,
                carts: carts[i],
                units: units[i],
                unavailable: unavailable[i],
            }));
        }
        const months = new Map<number, Totals[]>();
        const days = Array.from({ length: length * 2 }, (_, i) => {
            const age = end + length * 2 - 1 - i;
            const n = Math.max(0, Math.floor(age / 30));
            if (!months.has(n)) months.set(n, month(n));
            // The running day has no place in the reference month and borrows an ordinary one.
            const day = months.get(n)![age < 0 ? 19 : 29 - (age % 30)];
            return part < 1 && (i + 1) % length === 0 ? partOf(day, part) : day;
        });
        const daily = days.slice(length);
        return { ...item, ...total(daily), daily, previous: days.slice(0, length) };
    });
}

export function series(products: Product[], period: Period) {
    return Array.from({ length: lengthOf(period) }, (_, i) => ({
        date: shift(period.from, i),
        current: total(products.map((p) => p.daily[i])),
        previous: total(products.map((p) => p.previous[i])),
    }));
}
