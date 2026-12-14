// What a product list counts, in the demo and for a real site alike.
export const metrics = {
    views: 'Product views',
    carts: 'Added to cart',
    units: 'Units sold',
    unavailable: 'Out-of-stock views',
};

export type Metric = keyof typeof metrics;
export type Totals = Record<Metric, number>;

/** A product with its period's figures. Real sites know a product by its SKU only. */
export type ProductRow = Totals & { sku: string; name?: string; category?: string };

/** Unavailable counts the views while the product was sold out, so a share of views needs views. */
export const soldOutShare = (row: Pick<Totals, 'views' | 'unavailable'>) =>
    row.views ? row.unavailable / row.views : null;
