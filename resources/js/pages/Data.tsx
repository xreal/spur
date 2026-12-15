import { Head } from '@inertiajs/react';
import { FileUp, Plug, Trash2 } from 'lucide-react';
import { adminLayout } from '@/admin/AdminShell';
import Loads from '@/admin/Loads';
import type { AdminProps } from '@/admin/scope';
import Notice from '@/components/Notice';
import PageHeading from '@/components/PageHeading';
import Panel from '@/components/Panel';
import Row from '@/components/Row';
import DatasetPanel from '@/data/DatasetPanel';
import { kinds, span, type Coverage, type Import, type Summary } from '@/data/kinds';
import { formatMoment, moneyIn, number, percent } from '@/lib/format';

type Props = AdminProps & {
    datasets: Summary[];
    imports: Import[];
    maxRows: number;
    /** Deferred: how much of the period's sales carry a unit cost. */
    coverage?: Coverage;
    status?: string;
};

// The shop's own figures next to Spur's: what each dataset holds, how to bring more in, and what came in lately.
export default function Data({ site, manages, datasets, imports, maxRows, coverage, status }: Props) {
    return (
        <main className="content narrow">
            <Head title={'Data · ' + site.name} />
            <PageHeading
                summary={
                    <>
                        Your own figures next to Spur&apos;s: ad spend for ROAS, unit costs for margins, targets for
                        plan against actual. Amounts are in {site.currency}. Numbers only: never import personal data.
                    </>
                }
            />
            <Notice>{status}</Notice>
            {datasets.map((summary) => (
                <DatasetPanel key={summary.kind} siteId={site.id} summary={summary} manages={manages} maxRows={maxRows}>
                    {summary.kind === 'product_costs' && (
                        <Loads prop="coverage" title="Cost coverage" height={64}>
                            {coverage && <CostCoverage coverage={coverage} currency={site.currency} />}
                        </Loads>
                    )}
                </DatasetPanel>
            ))}
            {imports.length > 0 && (
                <Panel title="Latest changes">
                    <ul className="rows">
                        {imports.map((change) => (
                            <Change key={change.id} change={change} />
                        ))}
                    </ul>
                </Panel>
            )}
        </main>
    );
}
Data.layout = adminLayout;

function CostCoverage({ coverage, currency }: { coverage: Coverage; currency: string }) {
    const { money } = moneyIn(currency);
    if (coverage.units === 0) return <p>Nothing sold in this period yet.</p>;
    return (
        <>
            <p>
                Unit costs cover <strong>{percent(coverage.costedUnits / coverage.units, 0)}</strong> of the units sold
                in this period ({number(coverage.costedUnits)} of {number(coverage.units)}). Margins count only those.
            </p>
            {coverage.uncosted.length > 0 && (
                <table className="figures">
                    <caption className="sr-only">Best sellers without a cost</caption>
                    <thead>
                        <tr>
                            <th scope="col">Best sellers without a cost</th>
                            <th scope="col">Units</th>
                            <th scope="col">Revenue</th>
                        </tr>
                    </thead>
                    <tbody>
                        {coverage.uncosted.slice(0, 5).map((sku) => (
                            <tr key={sku.sku}>
                                <th scope="row">{sku.sku}</th>
                                <td>{number(sku.units)}</td>
                                <td>{money(sku.revenue)}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}
        </>
    );
}

const changeIcons = { upload: FileUp, api: Plug, clear: Trash2 };

function Change({ change }: { change: Import }) {
    const what = change.source === 'clear' ? 'Removed rows' : change.name || 'Import';
    return (
        <Row
            icon={changeIcons[change.source]}
            title={kinds[change.dataset].title + ' · ' + what}
            detail={[
                formatMoment(change.createdAt),
                change.by && 'by ' + change.by,
                change.source !== 'clear' && rows(change.lines, 'line'),
                rows(change.changed, 'row') + ' changed',
                change.firstDay && change.lastDay && span(change.firstDay, change.lastDay),
            ]
                .filter(Boolean)
                .join(' · ')}
        />
    );
}

const rows = (count: number, noun: string) => number(count) + ' ' + noun + (count === 1 ? '' : 's');
