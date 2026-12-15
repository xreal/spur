import { Head } from '@inertiajs/react';
import type { ReactNode } from 'react';
import SourceList from '@/acquisition/SourceList';
import { adminLayout } from '@/admin/AdminShell';
import { DeviceChoice, FilterBar, FilterChip, useFilters } from '@/admin/Filters';
import Loads, { Pending } from '@/admin/Loads';
import { isCurrent, useScope, type AdminProps, type Days } from '@/admin/scope';
import {
    channelName,
    measureName,
    type Breakdown,
    type Source,
    type ChannelRevenue,
    type SourceFilter,
    type Sources,
} from '@/admin/sources';
import PageHeading from '@/components/PageHeading';
import Panel from '@/components/Panel';
import { moneyIn, number, percent } from '@/lib/format';
import { describePeriod } from '@/lib/period';
import { RevenueByChannel } from '@/overview/panels';

type Props = AdminProps & {
    filter: SourceFilter;
    revenue?: ChannelRevenue;
    channels?: Sources;
    referrers?: Sources;
    campaigns?: Sources;
    landings?: Sources;
};

// Every list and the chart follow the filter; nothing else on the page depends on it.
const narrowed = ['revenue', 'channels', 'referrers', 'campaigns', 'landings'];

export default function Acquisition(props: Props) {
    const { site, period } = props;
    const scope = useScope();
    const [filter, change] = useFilters({ acquisition: props.filter.acquisition, device: props.filter.device });
    // Figures read for another period or filter are a late answer; their place waits for the current ones.
    const current = <T extends { period: Days; filter: SourceFilter }>(figures?: T) =>
        figures &&
        isCurrent(figures, period) &&
        figures.filter.acquisition === filter.acquisition &&
        figures.filter.device === filter.device
            ? figures
            : undefined;
    const revenue = current(props.revenue);
    const channels = current(props.channels);

    return (
        <main className="content">
            <Head title={'Acquisition · ' + site.name} />
            <PageHeading report={scope} summary={channels && <Summary channels={channels} />} />
            <FilterBar>
                {filter.acquisition && (
                    <FilterChip name="Channel" clear={() => change({ acquisition: '' }, narrowed)}>
                        {channelName(filter.acquisition)}
                    </FilterChip>
                )}
                <DeviceChoice device={filter.device} choose={(device) => change({ device }, narrowed)} />
            </FilterBar>
            <Loads prop="revenue" title="Revenue by channel" height={262}>
                {revenue ? <RevenueByChannel revenue={revenue} /> : null}
            </Loads>
            <SourcePanel
                title="Channels"
                prop="channels"
                sources={channels}
                select={filter.acquisition ? undefined : (row) => change({ acquisition: row.key }, narrowed)}
            >
                {channels && <Untracked sources={channels} />}
            </SourcePanel>
            <div className="dashboard-grid">
                <SourcePanel title="Referrers" prop="referrers" sources={current(props.referrers)} />
                <SourcePanel title="Campaigns" prop="campaigns" sources={current(props.campaigns)} />
            </div>
            <SourcePanel title="Landing pages" prop="landings" sources={current(props.landings)} />
        </main>
    );
}
Acquisition.layout = adminLayout;

/** One way to look at where visits come from. The full width shows every figure, half of it the first ones. */
function SourcePanel({
    title,
    prop,
    sources,
    select,
    children,
}: {
    title: string;
    prop: Breakdown;
    sources?: Sources;
    select?: (row: Source) => void;
    children?: ReactNode;
}) {
    return (
        <Panel title={title}>
            <Pending prop={prop} ready={!!sources}>
                {sources && <SourceList sources={sources} select={select} />}
                {children}
            </Pending>
        </Panel>
    );
}

function Summary({ channels }: { channels: Sources }) {
    const scope = useScope(channels.period);
    const visits = channels.rows.reduce((sum, row) => sum + row.visits.count, 0);
    if (!visits) return <>No visits {describePeriod(scope)}.</>;
    const [first] = channels.rows;
    const measure = measureName(channels.netSales).toLowerCase();
    if (channels.rows.length === 1) {
        return (
            <>
                <strong>{number(visits)}</strong> visits from {channelName(first.key)} {describePeriod(scope)}
                {first.revenue > 0 && (
                    <>
                        , worth {moneyIn(channels.currency).compactMoney(first.revenue)} in {measure}
                    </>
                )}
                .
            </>
        );
    }
    const earner = channels.rows.toSorted((a, b) => b.revenue - a.revenue)[0];
    return (
        <>
            <strong>{number(visits)}</strong> visits {describePeriod(scope)}. {channelName(first.key)} brought{' '}
            {percent(first.visits.count / visits, 0)} of them
            {earner.revenue > 0 &&
                (earner.key === first.key ? (
                    <> and the most {measure}</>
                ) : (
                    <>
                        , {channelName(earner.key)} the most {measure}
                    </>
                ))}
            .
        </>
    );
}

// Orders the ledger booked without a cart any tracked visit carried: their money is real, their source unknown.
function Untracked({ sources }: { sources: Sources }) {
    const { orders, revenue } = sources.untracked;
    if (!orders && !revenue) return null;
    const { money } = moneyIn(sources.currency);
    return (
        <p className="panel-foot">
            Plus {money(revenue)} from {orders === 1 ? '1 order' : number(orders) + ' orders'} without a tracked visit,
            placed by phone, in an app or with tracking blocked.
        </p>
    );
}
