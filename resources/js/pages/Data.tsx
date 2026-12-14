import { Head } from '@inertiajs/react';
import { FileUp, Plug, Trash2 } from 'lucide-react';
import { adminLayout } from '@/admin/AdminShell';
import Loads from '@/admin/Loads';
import type { AdminProps } from '@/admin/scope';
import Panel, { PanelMessage } from '@/components/Panel';
import DatasetPanel from '@/data/DatasetPanel';
import { kinds, span, type Coverage, type Import, type Summary } from '@/data/kinds';
import { moneyIn, number, percent } from '@/lib/format';

type Props = AdminProps & {
    datasets: Summary[];
    imports: Import[];
    maxRows: number;
    /** Deferred: how much of the period's sales carry a unit cost. */
    coverage?: Coverage;
    status?: string;
};

const when = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });

// The shop's own figures next to Spur's: what each dataset holds, how to bring more in, and what came in lately.
export default function Data({ site, manages, datasets, imports, maxRows, coverage, status }: Props) {
    return (
        <main className="content data">
            <Head title={'Data · ' + site.name} />
            <div className="page-heading">
                <p className="summary">
                    Your own figures next to Spur&apos;s: ad spend for ROAS, unit costs for margins, targets for plan
                    against actual. Amounts are in {site.currency}. Numbers only: never import personal data.
                </p>
            </div>
            {status && (
                <p className="settings-status" role="status">
                    {status}
                </p>
            )}
            {datasets.map((summary) => (
                <DatasetPanel key={summary.kind} siteId={site.id} summary={summary} manages={manages} maxRows={maxRows}>
                    {summary.kind === 'product_costs' && (
                        <Loads prop="coverage" title="Cost coverage" height={64}>
                            {coverage && <CostCoverage coverage={coverage} currency={site.currency} />}
                        </Loads>
                    )}
                </DatasetPanel>
            ))}
            <Panel title="Latest changes">
                {imports.length ? (
                    <ul className="share-list">
                        {imports.map((change) => (
                            <Change key={change.id} change={change} />
                        ))}
                    </ul>
                ) : (
                    <PanelMessage>Nothing imported yet.</PanelMessage>
                )}
            </Panel>
        </main>
    );
}
Data.layout = adminLayout;

function CostCoverage({ coverage, currency }: { coverage: Coverage; currency: string }) {
    const { money } = moneyIn(currency);
    if (coverage.units === 0) return <p className="data-coverage">Nothing sold in this period yet.</p>;
    return (
        <div className="data-coverage">
            <p>
                Unit costs cover <strong>{percent(coverage.costedUnits / coverage.units, 0)}</strong> of the units sold
                in this period ({number(coverage.costedUnits)} of {number(coverage.units)}). Margins count only those.
            </p>
            {coverage.uncosted.length > 0 && (
                <>
                    <p>Best sellers without a cost:</p>
                    <ul className="data-uncosted">
                        {coverage.uncosted.map((sku) => (
                            <li key={sku.sku}>
                                <code>{sku.sku}</code>
                                <span>
                                    {number(sku.units)} units · {money(sku.revenue)}
                                </span>
                            </li>
                        ))}
                    </ul>
                </>
            )}
        </div>
    );
}

const changeIcons = { upload: FileUp, api: Plug, clear: Trash2 };

function Change({ change }: { change: Import }) {
    const Icon = changeIcons[change.source];
    const what = change.source === 'clear' ? 'Removed rows' : change.name || 'Import';
    const stretch = change.firstDay && change.lastDay ? span(change.firstDay, change.lastDay) : null;
    return (
        <li className="share-row">
            <Icon className="share-icon" aria-hidden />
            <div className="share-detail">
                <strong>
                    {kinds[change.dataset].title} · {what}
                </strong>
                <span>
                    {[
                        when.format(Date.parse(change.createdAt)),
                        change.by && 'by ' + change.by,
                        change.source !== 'clear' && rows(change.lines, 'line'),
                        rows(change.changed, 'row') + ' changed',
                        stretch,
                    ]
                        .filter(Boolean)
                        .join(' · ')}
                </span>
            </div>
        </li>
    );
}

const rows = (count: number, noun: string) => number(count) + ' ' + noun + (count === 1 ? '' : 's');
