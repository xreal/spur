import Panel, { PanelMessage } from '@/components/Panel';
import { moneyIn } from '@/lib/format';
import type { Pulse, Sales } from './pulse';

// Shopify's statement, top to bottom: what sold, what came off it, what stays, then what the buyers paid on top.
export const salesLines: { label: string; value: (s: Sales) => number; sign?: '−'; total?: true }[] = [
    { label: 'Gross sales', value: (s) => s.gross },
    { label: 'Discounts', value: (s) => s.discounts, sign: '−' },
    { label: 'Returns', value: (s) => s.returns, sign: '−' },
    { label: 'Net sales', value: (s) => s.net, total: true },
    { label: 'Shipping', value: (s) => s.shipping },
    { label: 'Taxes', value: (s) => s.tax },
    { label: 'Total sales', value: (s) => s.net + s.shipping + s.tax, total: true },
];

export default function SalesBreakdown({ pulse, compare }: { pulse: Pulse; compare: boolean }) {
    const current = pulse.current.sales;
    if (current === null) {
        return (
            <Panel title="Sales">
                <PanelMessage>
                    Net sales, shipping and taxes show once every order and refund of the period carries its split.
                    Orders booked before the shop sent it don't.
                </PanelMessage>
            </Panel>
        );
    }

    const { money } = moneyIn(pulse.currency);
    // A previous period with unsplit orders has nothing to compare with.
    const before = compare ? pulse.previous.sales : null;
    const format = (value: number, sign?: '−') => (sign && value !== 0 ? sign + money(value) : money(value));
    return (
        <Panel title="Sales">
            <table className="figures">
                {before && (
                    <thead>
                        <tr>
                            <td />
                            <th scope="col">This period</th>
                            <th scope="col">Previous</th>
                        </tr>
                    </thead>
                )}
                <tbody>
                    {salesLines.map(({ label, value, sign, total }) => (
                        <tr key={label} data-total={total}>
                            <th scope="row">{label}</th>
                            <td>{format(value(current), sign)}</td>
                            {before && <td className="quiet">{format(value(before), sign)}</td>}
                        </tr>
                    ))}
                </tbody>
            </table>
        </Panel>
    );
}
