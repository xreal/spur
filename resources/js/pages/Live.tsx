import { Head, router, usePoll } from '@inertiajs/react';
import { RotateCw } from 'lucide-react';
import type { ReactNode } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import { countryName } from '@/admin/audience';
import { pollEvery, windowName, type LiveCount, type LiveNow } from '@/admin/live';
import type { AdminProps } from '@/admin/scope';
import { channelName } from '@/admin/sources';
import BarList from '@/charts/BarList';
import Flag from '@/components/Flag';
import Panel, { PanelMessage } from '@/components/Panel';
import { number } from '@/lib/format';
import useRescued from '@/lib/useRescued';
import LivePanel from '@/overview/Live';

type Props = AdminProps & { live?: LiveNow };

const clock = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit', second: '2-digit' });

/**
 * What is happening in the shop right now, apart from the reporting period. Only the live figures reload, every
 * ten seconds while the tab is visible and never before the last answer is in. A failed reload keeps the last
 * figures and says how old they are.
 */
export default function Live({ site, live }: Props) {
    usePoll(pollEvery, { only: ['live'] }, { background: 'pause', mode: 'rest' });
    const failed = useRescued('live');

    return (
        <main className="content">
            <Head title={'Live · ' + site.name} />
            <div className="page-heading">
                <p className="summary">{live ? <Summary live={live} /> : ' '}</p>
                {live && (
                    <p className="live-updated" data-stale={failed || undefined}>
                        {failed ? 'Could not refresh · as of ' : 'Updated '}
                        <time dateTime={live.at}>{clock.format(new Date(live.at))}</time>
                    </p>
                )}
            </div>
            {live ? (
                <LivePanel live={live} />
            ) : (
                <section className="panel live-waiting" aria-label="Live">
                    <PanelMessage>
                        {failed ? (
                            <>
                                <span role="alert">The live figures could not be loaded.</span>
                                <button className="control" onClick={() => router.reload({ only: ['live'] })}>
                                    <RotateCw />
                                    Try again
                                </button>
                            </>
                        ) : (
                            <span role="status">Loading live figures…</span>
                        )}
                    </PanelMessage>
                </section>
            )}
            <div className="dashboard-grid thirds">
                <Ranking
                    title="Pages"
                    name="Page"
                    rows={live?.pages}
                    label={(row) => row.key}
                    empty="No page views in the last 30 minutes."
                />
                <Ranking
                    title="Sources"
                    name="Channel"
                    rows={live?.sources}
                    label={(row) => channelName(row.key)}
                    empty="No visitors in the last 30 minutes."
                />
                <Ranking
                    title="Countries"
                    name="Country"
                    rows={live?.countries}
                    label={(row) => (
                        <>
                            <Flag code={row.key} />
                            {countryName(row.key)}
                        </>
                    )}
                    empty="No visitor with a known country in the last 30 minutes."
                />
            </div>
        </main>
    );
}
Live.layout = adminLayout;

function Summary({ live }: { live: LiveNow }) {
    const orders = live.orders.buckets.reduce((sum, bucket) => sum + bucket.orders, 0);
    return (
        <>
            <strong>{number(live.active)}</strong> {live.active === 1 ? 'visitor' : 'visitors'} right now,{' '}
            <strong>{number(orders)}</strong> {orders === 1 ? 'order' : 'orders'} in the{' '}
            {windowName(live.orders.minutes).toLowerCase()}.
        </>
    );
}

// A list keeps the height of a full one, so a poll that brings fewer rows never moves what lies below.
function Ranking({
    title,
    name,
    rows,
    label,
    empty,
}: {
    title: string;
    name: string;
    rows?: LiveCount[];
    label: (row: LiveCount) => ReactNode;
    empty: string;
}) {
    return (
        <Panel title={title} className="live-list" aside={<span className="panel-note">Last 30 minutes</span>}>
            {!rows ? null : rows.length ? (
                <BarList
                    caption={title + ' by visitors in the last 30 minutes'}
                    name={name}
                    rows={rows}
                    rowKey={(row) => row.key}
                    measure={(row) => row.visitors}
                    label={label}
                    columns={[{ label: 'Visitors', value: (row) => number(row.visitors), strong: true }]}
                />
            ) : (
                <PanelMessage>{empty}</PanelMessage>
            )}
        </Panel>
    );
}
