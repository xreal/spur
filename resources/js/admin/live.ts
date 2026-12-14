// The contract of handlers/live and analytics/live.go.

/**
 * What is happening in the shop at `at`: the visitors active in the last five minutes, those seen in the last
 * thirty, and the carts touched in those thirty minutes that no purchase closed.
 */
export type Activity = { at: string; active: number; visitors: number; carts: number };

/** How many visitors one page, product, channel group or country had in the last thirty minutes. */
export type LiveCount = { key: string; visitors: number };

/** The orders placed from `start` for the bucket's length, and the daily mean of the same minutes before. */
export type OrderBucket = { start: string; orders: number; money: number; usualOrders: number; usualMoney: number };

/**
 * The latest orders from the order ledger, in a window that follows the shop's usual volume: an hour for a busy
 * shop, up to a day for a small one. Money is net sales once every order splits it, else what buyers paid.
 */
export type RecentOrders = { minutes: number; currency: string; netSales: boolean; buckets: OrderBucket[] };

/** The last thirty minutes: visitors per minute, oldest first and the running one last, and what they looked at. */
export type LiveNow = Activity & {
    minutes: number[];
    pages: LiveCount[];
    products: LiveCount[];
    sources: LiveCount[];
    countries: LiveCount[];
    orders: RecentOrders;
};

/** Live reloads its figures this often while the tab is visible. */
export const pollEvery = 10_000;

export function windowName(minutes: number) {
    if (minutes === 60) return 'Last hour';
    return minutes < 120 ? `Last ${minutes} minutes` : `Last ${minutes / 60} hours`;
}
