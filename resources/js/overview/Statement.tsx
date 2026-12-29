import Panel, { PanelMessage } from '@/components/Panel';
import { moneyIn } from '@/lib/format';
import Change from './Change';
import { returnsBehind, type Name, type Overview } from './overview';
import { More } from './panels';
import { salesLines } from './SalesBreakdown';

/** Shopify's statement of net sales, each line beside every earlier stretch. */
export default function Statement({
    overview,
    name,
    names,
    more,
}: {
    overview: Overview;
    /** What the period is called. */
    name: Name;
    names: Name[];
    more?: string;
}) {
    const { totals } = overview.current;
    const { sales } = totals;
    const aside = <More href={more}>Sales & checkout</More>;
    if (sales === null) {
        return (
            <Panel title="Sales statement" aside={aside}>
                <PanelMessage>
                    Net sales, shipping and taxes show once every order and refund of the period carries its split.
                    Orders booked before the shop sent it don't.
                </PanelMessage>
            </Panel>
        );
    }

    const { money, briefMoney } = moneyIn(overview.currency);
    const format = (value: number, sign?: '−', write = money) => (sign && value !== 0 ? sign : '') + write(value);
    return (
        <Panel title="Sales statement" aside={aside}>
            <table className="figures statement">
                <caption className="sr-only">Net sales and what they are made of</caption>
                <thead>
                    <tr>
                        <th scope="col">
                            <span className="sr-only">Line</span>
                        </th>
                        <th scope="col">{name.short}</th>
                        {names.map(({ name, short }) => [
                            <th key={name} scope="col" className="before">
                                {name}
                            </th>,
                            <th key={name + ' change'} scope="col">
                                <span className="when-wide">Change</span>
                                <span className="when-narrow">{short}</span>
                            </th>,
                        ])}
                    </tr>
                </thead>
                <tbody>
                    {salesLines.map(({ label, value, sign, total }) => (
                        <tr key={label} data-total={total}>
                            <th scope="row">{label}</th>
                            <td>
                                <span className="when-wide">{format(value(sales), sign)}</span>
                                <span className="when-narrow">{format(value(sales), sign, briefMoney)}</span>
                            </td>
                            {names.map(({ name, slack }, i) => {
                                const before = overview.against[i]?.totals;
                                const then = before?.sales ? value(before.sales) : null;
                                return [
                                    <td key={name} className="before quiet">
                                        {then === null ? '–' : format(then, sign)}
                                    </td>,
                                    <td key={name + ' change'}>
                                        <Change
                                            now={value(sales)}
                                            then={then}
                                            rule={{
                                                inverse: !!sign,
                                                // These follow the sales; on their own they are no news.
                                                neutral: ['Discounts', 'Shipping', 'Taxes'].includes(label),
                                                cases:
                                                    label === 'Returns'
                                                        ? returnsBehind(before?.orders ?? 0)
                                                        : before?.orders,
                                                tolerance: slack,
                                                write: briefMoney,
                                            }}
                                            name={name}
                                        />
                                    </td>,
                                ];
                            })}
                        </tr>
                    ))}
                </tbody>
            </table>
        </Panel>
    );
}
