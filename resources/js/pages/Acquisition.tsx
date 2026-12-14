import { Head } from '@inertiajs/react';
import SourceList from '@/acquisition/SourceList';
import { adminLayout } from '@/admin/AdminShell';
import { DeviceChoice, FilterBar, FilterChip, useFilters, useTab } from '@/admin/Filters';
import Loads, { Pending } from '@/admin/Loads';
import { isCurrent, useScope, type AdminProps, type Days } from '@/admin/scope';
import {
    channelName,
    measureName,
    type Breakdown,
    type ChannelRevenue,
    type SourceFilter,
    type Sources,
} from '@/admin/sources';
import PageHeading from '@/components/PageHeading';
import { TabbedPanel } from '@/components/Panel';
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

const breakdowns: { value: Breakdown; label: string }[] = [
    { value: 'channels', label: 'Channels' },
    { value: 'referrers', label: 'Referrers' },
    { value: 'campaigns', label: 'Campaigns' },
    { value: 'landings', label: 'Landing pages' },
];

// Every list and the chart follow the filter; nothing else on the page depends on it.
const narrowed = ['revenue', ...breakdowns.map((b) => b.value)];

export default function Acquisition(props: Props) {
    const { site, period } = props;
    const scope = useScope();
    const [tab, chooseTab] = useTab(breakdowns.map((b) => b.value));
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
        <main className="content acquisition">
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
            <TabbedPanel
                label="Where visits come from"
                className="sources"
                value={tab}
                choose={chooseTab}
                tabs={breakdowns.map(({ value, label }) => {
                    const sources = current(props[value]);
                    return {
                        value,
                        label,
                        content: (
                            <Pending prop={value} ready={!!sources}>
                                {sources && (
                                    <>
                                        <SourceList
                                            sources={sources}
                                            select={
                                                value === 'channels' && !filter.acquisition
                                                    ? (row) => change({ acquisition: row.key }, narrowed)
                                                    : undefined
                                            }
                                        />
                                        {value === 'channels' && <Untracked sources={sources} />}
                                    </>
                                )}
                            </Pending>
                        ),
                    };
                })}
            />
        </main>
    );
}
Acquisition.layout = adminLayout;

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
        <p className="panel-lead sources-note">
            Plus {money(revenue)} from {orders === 1 ? '1 order' : number(orders) + ' orders'} without a tracked visit,
            placed by phone, in an app or with tracking blocked.
        </p>
    );
}
