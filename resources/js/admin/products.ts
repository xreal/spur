import type { Reported } from './scope';
import type { Totals } from '@/workspace/metrics';

// The product contract of analytics/products.go.

export type StockViews = { views: number; unavailable: number };

/** A site's product views, and those that found the product sold out, in a period and the period before. */
export type Stock = Reported & { current: StockViews; previous: StockViews };

export type ProductFilter = {
    outOfStock: boolean;
    search: string;
    sort: 'views' | 'carts' | 'units' | 'unavailable';
    ascending: boolean;
    page: number;
    perPage: number;
};

/** One page of a product list, with the filter the server applied and how many products match it in all. */
export type ProductPage = { filter: ProductFilter; products: (Totals & { sku: string })[]; matches: number };

/** One product's period, day by day, beside the shop's stock. */
export type ProductDetail = Reported & {
    sku: string;
    current: Totals;
    previous: Totals;
    days: { date: string; current: Totals; previous: Totals }[];
    shop: Stock;
};
