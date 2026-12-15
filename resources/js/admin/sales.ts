import type { Step } from '@/charts/Funnel';
import type { Reported } from './scope';

// The contract of handlers/sales and analytics/checkout.go, choices.go and sales.go.

export type Express = '' | 'express' | 'standard';

/** What the carts chose last; every key narrows the checkout and its tabs, never the money of the whole shop. */
export type CheckoutFilter = { payment: string; shipping: string; coupon: string; express: Express };

/** Carts that ran into something, and how many of them were bought all the same. */
export type Carts = { count: number; purchased: number };

/**
 * A period's checkouts, one per cart whose checkout began in it, by the furthest step each reached. A step the
 * shop never reports stays zero; express and resumed carts come from storefronts that say so.
 */
export type Checkouts = {
    began: number;
    address: number;
    shipping: number;
    payment: number;
    requested: number;
    purchased: number;
    failed: Carts;
    canceled: Carts;
    refused: Carts;
    express: Carts;
    resumed: Carts;
};

/** The carts that chose one payment method, shipping method or code, and what became of them. */
export type Chosen = { carts: number; purchased: number; failed: number };

/** The failures that clearly grew against the period before: never a handful, never noise. */
export type Rise = {
    failed: boolean;
    refused: boolean;
    method: { key: string; current: Chosen; previous: Chosen } | null;
};

export type Checkout = Reported & { filter: CheckoutFilter; current: Checkouts; previous: Checkouts; rise: Rise };

/** A reason the checkout gave: a payment outcome, a refusal code or a field it rejected, with how often. */
export type Reason = { key: string; events: number };

export type Friction = Reported & { failures: Reason[]; refusals: Reason[]; rejections: Reason[] };

export type Choice = 'payments' | 'shipping' | 'coupons';

/**
 * One payment method, shipping method or code: the carts that chose it last in both periods, whether their
 * payments failed clearly more often, and the orders the ledger booked for them with their money. Codes also count
 * the orders of new and of returning buyers, told apart as on Customers; the rest nobody recognized.
 */
export type ChoiceRow = {
    key: string;
    current: Chosen;
    previous: Chosen;
    rising: boolean;
    orders: number;
    revenue: number;
    discounts: number;
    buyers?: { new: number; returning: number };
};

/**
 * Revenue is net sales once every order and refund of the period split their money. Unchosen are the orders
 * whose cart named no choice of this kind: placed by phone, in an app or with tracking blocked.
 */
export type Choices = Reported & {
    filter: CheckoutFilter;
    by: Choice;
    currency: string;
    netSales: boolean;
    rows: ChoiceRow[];
    unchosen: { orders: number; revenue: number };
};

/** Orders per weekday (Monday first) and hour of the site's own clock. */
export type OrderHours = Reported & { orders: number[][] };

/** Visits and orders by who placed them: people on the storefront or AI agents buying for them. */
export type Surface = {
    key: 'storefront' | 'agent';
    visits: number;
    purchased: number;
    orders: number;
    revenue: number;
};

export type Surfaces = Reported & { currency: string; netSales: boolean; surfaces: Surface[] };

/** Whether two filters ask for the same carts. */
export const sameFilter = (a: CheckoutFilter, b: CheckoutFilter) =>
    a.payment === b.payment && a.shipping === b.shipping && a.coupon === b.coupon && a.express === b.express;

const checkoutSteps: [string, (c: Checkouts) => number][] = [
    ['Started checkout', (c) => c.began],
    ['Address', (c) => c.address],
    ['Shipping', (c) => c.shipping],
    ['Payment', (c) => c.payment],
    ['Submitted order', (c) => c.requested],
    ['Purchased', (c) => c.purchased],
];

/**
 * How many of the period's checkouts reached each step. A step the shop reports in neither period is left out
 * rather than shown as everybody leaving there.
 */
export function checkoutFunnel(checkout: Checkout): Step[] {
    const steps = checkoutSteps.map(([label, count]) => ({
        label,
        value: count(checkout.current),
        previous: count(checkout.previous),
    }));
    const last = steps.length - 1;
    return steps.filter((step, i) => i === 0 || i === last || step.value > 0 || step.previous > 0);
}

const methodNames: Record<string, string> = {
    paypal: 'PayPal',
    apple_pay: 'Apple Pay',
    google_pay: 'Google Pay',
    amazon_pay: 'Amazon Pay',
    card: 'Card',
    credit_card: 'Credit card',
    klarna: 'Klarna',
    sepa: 'SEPA direct debit',
    sepa_debit: 'SEPA direct debit',
    sofort: 'Sofort',
    ideal: 'iDEAL',
    bancontact: 'Bancontact',
    invoice: 'Invoice',
    prepayment: 'Prepayment',
    cash_on_delivery: 'Cash on delivery',
};

// Carriers go by their initials, whatever service of theirs a shop offers.
const carriers = /\b(dhl|dpd|gls|ups|usps)\b/g;

/** A method as merchants know it: the well-known ones by their brand, any other by its key in sentence case. */
export function methodName(key: string) {
    if (methodNames[key]) return methodNames[key];
    const words = key
        .replace(/[_-]+/g, ' ')
        .replace(carriers, (name) => name.toUpperCase())
        .trim();
    return words.charAt(0).toUpperCase() + words.slice(1);
}
