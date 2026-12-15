import { ratio } from '@/overview/pulse';
import type { Carts, Checkout, Checkouts, Friction as Reasons, Reason } from '@/admin/sales';
import BarList from '@/charts/BarList';
import Delta from '@/components/Delta';
import Panel, { PanelMessage } from '@/components/Panel';
import { number, percent } from '@/lib/format';

type Line = {
    label: string;
    carts: (c: Checkouts) => Carts;
    /** The carts the share is taken of: those that could have run into it. */
    of: (c: Checkouts) => number;
    /** Whether a rising share is bad news; express and resumed carts are routes, not trouble. */
    trouble: boolean;
};

const lines: Line[] = [
    { label: 'Payment failed', carts: (c) => c.failed, of: (c) => c.payment, trouble: true },
    { label: 'Payment canceled', carts: (c) => c.canceled, of: (c) => c.payment, trouble: true },
    { label: 'Checkout refused', carts: (c) => c.refused, of: (c) => c.began, trouble: true },
    { label: 'Express checkout', carts: (c) => c.express, of: (c) => c.began, trouble: false },
    { label: 'Resumed cart', carts: (c) => c.resumed, of: (c) => c.began, trouble: false },
];

const share = (value: number | null) => (value === null ? '–' : percent(value, 0));

/**
 * The carts that ran into a failed or canceled payment or a refusal, how many were bought all the same, and the
 * carts that took the express route or came back. The reasons below count every time the checkout gave one,
 * across all carts: a rejected field never says which cart it belonged to.
 */
export default function Friction({
    checkout,
    reasons,
    compare,
}: {
    checkout: Checkout;
    reasons?: Reasons;
    compare: boolean;
}) {
    const { current, previous } = checkout;
    const shown = lines.filter((line) => line.carts(current).count || line.carts(previous).count);
    const judged = compare && shown.some((line) => line.trouble);
    const codes = reasons?.refusals ?? [];
    const fields = reasons?.rejections ?? [];
    if (!shown.length && !codes.length && !fields.length) {
        return (
            <Panel title="Friction & recovery">
                <PanelMessage>
                    No payment failed and the checkout refused nothing in this period. Express and resumed carts show
                    once the storefront reports them.
                </PanelMessage>
            </Panel>
        );
    }
    return (
        <Panel title="Friction & recovery">
            {shown.length > 0 && (
                <table className="figures">
                    <thead>
                        <tr>
                            <td />
                            <th scope="col">Carts</th>
                            <th scope="col">Share</th>
                            {judged && (
                                <th scope="col" className="change">
                                    Change
                                </th>
                            )}
                            <th scope="col">Bought</th>
                        </tr>
                    </thead>
                    <tbody>
                        {shown.map(({ label, carts, of, trouble }) => {
                            const now = ratio(carts(current).count, of(current));
                            const before = ratio(carts(previous).count, of(previous));
                            return (
                                <tr key={label}>
                                    <th scope="row">{label}</th>
                                    <td>{number(carts(current).count)}</td>
                                    <td>{share(now)}</td>
                                    {judged && (
                                        <td className="change">
                                            {trouble && now !== null && before !== null && (
                                                <Delta current={now} previous={before} points inverse />
                                            )}
                                        </td>
                                    )}
                                    <td>{share(ratio(carts(current).purchased, carts(current).count))}</td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            )}
            <div className="panel-split">
                <ReasonList caption="Why the checkout refused" name="Code" reasons={codes} />
                <ReasonList caption="Fields it rejected" name="Field" reasons={fields} />
            </div>
        </Panel>
    );
}

function ReasonList({ caption, name, reasons }: { caption: string; name: string; reasons: Reason[] }) {
    if (!reasons.length) return null;
    return (
        <BarList
            caption={caption}
            name={caption}
            rows={reasons}
            rowKey={(r) => r.key}
            measure={(r) => r.events}
            label={(r) =>
                r.key ? <span className="code">{r.key}</span> : <span className="quiet">No {name.toLowerCase()}</span>
            }
            columns={[{ label: 'Times', value: (r) => number(r.events), strong: true }]}
        />
    );
}
