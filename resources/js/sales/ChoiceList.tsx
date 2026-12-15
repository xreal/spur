import type { ReactNode } from 'react';
import { measureName } from '@/admin/sources';
import { methodName, type Choice, type ChoiceRow, type Choices } from '@/admin/sales';
import BarList from '@/charts/BarList';
import { PanelMessage } from '@/components/Panel';
import { moneyIn, number, percent } from '@/lib/format';
import { ratio } from '@/overview/pulse';

const names: Record<Choice, { name: string; plural: string; empty: string }> = {
    payments: {
        name: 'Payment method',
        plural: 'payment methods',
        empty: 'No cart chose a payment method in this period. Methods show once the storefront reports the choice.',
    },
    shipping: {
        name: 'Shipping method',
        plural: 'shipping methods',
        empty: 'No cart chose a shipping method in this period. Methods show once the storefront reports the choice.',
    },
    coupons: {
        name: 'Code',
        plural: 'codes',
        empty: 'No code was used by two carts or orders in this period.',
    },
};

const rate = (value: number | null) => (value === null ? '–' : percent(value, 0));

function label(by: Choice, row: ChoiceRow): ReactNode {
    return by === 'coupons' ? <span className="code">{row.key}</span> : methodName(row.key);
}

/**
 * What the period's carts chose last, most carts first: how many were bought, how often their payment failed
 * (marked when that clearly rose), and the orders and money the ledger booked for them. Codes show only once two
 * carts or orders used them, so a personal code never points at one buyer.
 */
export default function ChoiceList({ choices, select }: { choices: Choices; select?: (key: string) => void }) {
    const { by, rows, currency, netSales } = choices;
    const { compactMoney } = moneyIn(currency);
    const { name, plural, empty } = names[by];
    // A code's name needs the room on a phone more than its cart count, which its bar already shows.
    const carts = {
        label: 'Carts',
        value: (r: ChoiceRow) => number(r.current.carts),
        needs: by === 'coupons' ? ('full' as const) : undefined,
    };
    const bought = { label: 'Bought', value: (r: ChoiceRow) => rate(ratio(r.current.purchased, r.current.carts)) };
    const orders = { label: 'Orders', value: (r: ChoiceRow) => number(r.orders), needs: 'full' as const };
    const revenue = { label: measureName(netSales), value: (r: ChoiceRow) => compactMoney(r.revenue), strong: true };
    const columns = {
        payments: [carts, bought, { label: 'Failed', value: failed }, orders, revenue],
        shipping: [carts, bought, orders, revenue],
        coupons: [
            carts,
            orders,
            { label: 'Discounts', value: (r: ChoiceRow) => compactMoney(r.discounts) },
            { label: 'New buyers', value: newBuyers },
            revenue,
        ],
    }[by];

    return (
        <>
            {by === 'coupons' && rows.length > 0 && (
                <p className="panel-lead">
                    Codes show once two carts or orders used them. New buyers is their share of the orders whose buyer
                    Spur recognized: a code mostly returning buyers use gives margin away.
                </p>
            )}
            {rows.length ? (
                <BarList
                    caption={name + 's by carts'}
                    name={name}
                    rows={rows}
                    rowKey={(r) => r.key}
                    measure={(r) => Math.max(r.current.carts, r.orders)}
                    label={(r) => label(by, r)}
                    onSelect={select && ((r) => select(r.key))}
                    columns={columns}
                />
            ) : (
                <PanelMessage>{empty}</PanelMessage>
            )}
            {by !== 'coupons' && <Unchosen choices={choices} plural={plural} />}
        </>
    );
}

function newBuyers({ buyers }: ChoiceRow) {
    if (!buyers) return '–';
    const recognized = buyers.new + buyers.returning;
    return (
        <span title={`${number(buyers.new)} of ${number(recognized)} recognized orders`}>
            {rate(ratio(buyers.new, recognized))}
        </span>
    );
}

function failed(row: ChoiceRow) {
    const share = rate(ratio(row.current.failed, row.current.carts));
    if (!row.rising) return share;
    return (
        <span className="status" data-tone="negative" title="Clearly more often than in the period before">
            {share}
        </span>
    );
}

// Orders the ledger booked without a cart that named a method: their money is real, the method unknown. Most
// orders carry no code at all, so codes have no such line.
function Unchosen({ choices, plural }: { choices: Choices; plural: string }) {
    const { orders, revenue } = choices.unchosen;
    if (!orders && !revenue) return null;
    const { money } = moneyIn(choices.currency);
    return (
        <p className="panel-foot">
            Plus {money(revenue)} from {orders === 1 ? '1 order' : number(orders) + ' orders'} whose cart named none of
            these {plural}: placed by phone, in an app or with tracking blocked.
        </p>
    );
}
