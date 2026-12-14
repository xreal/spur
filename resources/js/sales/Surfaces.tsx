import { measureName } from '@/admin/sources';
import type { Surface, Surfaces as Split } from '@/admin/sales';
import BarList from '@/charts/BarList';
import { moneyIn, number, percent } from '@/lib/format';
import { ratio } from '@/overview/pulse';

const names: Record<Surface['key'], string> = { storefront: 'Storefront', agent: 'AI agents' };

/** Whether agents visited or ordered at all; until then the split says nothing. */
export const agentsShowedUp = (split: Split) => split.surfaces.some((s) => s.key === 'agent' && (s.visits || s.orders));

/** People on the storefront next to AI agents shopping for them: visits, how many bought, and what they ordered. */
export default function Surfaces({ split }: { split: Split }) {
    const { compactMoney } = moneyIn(split.currency);
    const orders = split.surfaces.reduce((sum, s) => sum + s.orders, 0);
    const agent = split.surfaces.find((s) => s.key === 'agent');
    return (
        <>
            {agent && orders > 0 && (
                <p className="panel-lead">
                    AI agents placed <strong>{percent(agent.orders / orders, 0)}</strong> of the orders.
                </p>
            )}
            <BarList
                caption="Visits and orders by who placed them"
                name="Placed by"
                rows={split.surfaces}
                rowKey={(s) => s.key}
                measure={(s) => s.orders}
                label={(s) => names[s.key]}
                columns={[
                    { label: 'Visits', value: (s) => number(s.visits) },
                    { label: 'Conv.', value: (s) => conversion(s) },
                    { label: 'Orders', value: (s) => number(s.orders) },
                    { label: measureName(split.netSales), value: (s) => compactMoney(s.revenue), strong: true },
                ]}
            />
        </>
    );
}

function conversion(surface: Surface) {
    const value = ratio(surface.purchased, surface.visits);
    return value === null ? '–' : percent(value);
}
