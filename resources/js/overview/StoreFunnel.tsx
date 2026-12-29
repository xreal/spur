import Panel, { PanelMessage } from '@/components/Panel';
import { casesOf } from '@/lib/change';
import { brief, percent } from '@/lib/format';
import Change from './Change';
import type { Name, Overview } from './overview';
import { More } from './panels';
import { ratio, storeSteps } from './pulse';

// Short enough to stand whole beside their figures in a third of the board.
const labels = ['Visits', 'Product', 'Cart', 'Checkout', 'Purchase'];

/** How far the period's visits got, each step as a share of all of them, against every earlier stretch. */
export default function StoreFunnel({ overview, names, more }: { overview: Overview; names: Name[]; more?: string }) {
    const { visits } = overview.current.totals;
    const earlier = overview.against.map(({ totals }) => totals.visits);
    const aside = <More href={more}>Checkout</More>;
    if (!visits.count) {
        return (
            <Panel title="Store funnel" aside={aside}>
                <PanelMessage>No visits began in this period.</PanelMessage>
            </Panel>
        );
    }
    return (
        <Panel title="Store funnel" aside={aside}>
            <table className="steps">
                <caption className="sr-only">Visits by how far they got, as a share of all visits</caption>
                <thead>
                    <tr>
                        <th scope="col">Step</th>
                        <th scope="col">Visits</th>
                        {names.map(({ name, short }) => (
                            <th key={name} scope="col">
                                {short}
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {storeSteps.map(([, count], i) => {
                        const label = labels[i];
                        const reached = count(visits);
                        const share = reached / visits.count;
                        // The last steps are so few that one decimal would hide how they change.
                        const digits = i === 0 ? 0 : share < 0.1 ? 2 : 1;
                        const before = earlier[0] && ratio(count(earlier[0]), earlier[0].count);
                        return (
                            <tr key={label}>
                                <th scope="row">
                                    {label}
                                    <small>{percent(share, digits)}</small>
                                    <span className="step-track" aria-hidden>
                                        <i style={{ inlineSize: 100 * share + '%' }} />
                                        {i > 0 && before !== undefined && before !== null && (
                                            <u style={{ insetInlineStart: 100 * Math.min(before, 1) + '%' }} />
                                        )}
                                    </span>
                                </th>
                                <td>
                                    <strong>{brief(reached)}</strong>
                                </td>
                                {names.map(({ name, slack }, j) => {
                                    const then = earlier[j];
                                    return (
                                        <td key={name}>
                                            {i === 0 ? (
                                                <Change
                                                    now={reached}
                                                    then={then && count(then)}
                                                    rule={{
                                                        pieces: true,
                                                        cases: then ? count(then) : 0,
                                                        tolerance: slack,
                                                        dense: true,
                                                    }}
                                                    name={name}
                                                />
                                            ) : (
                                                <Change
                                                    now={share}
                                                    then={then && ratio(count(then), then.count)}
                                                    digits={digits}
                                                    rule={{
                                                        points: true,
                                                        cases: then
                                                            ? casesOf(count(then), then.count, visits.count)
                                                            : 0,
                                                    }}
                                                    name={name}
                                                />
                                            )}
                                        </td>
                                    );
                                })}
                            </tr>
                        );
                    })}
                </tbody>
            </table>
        </Panel>
    );
}
