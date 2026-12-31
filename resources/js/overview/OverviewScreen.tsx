import { useMemo, useState, type ReactNode } from 'react';
import Widgets from '@/boards/Grid';
import type { Placed } from '@/boards/layout';
import PageHeading from '@/components/PageHeading';
import { lengthOf } from '@/lib/period';
import { demoProducts } from '@/workspace/catalog';
import type { Report } from '@/workspace/report';
import { cohorts, live, overview } from './demo';
import { chosenFrom, comparisonsOf, demoOverview } from './demoOverview';
import FunnelPanel from './FunnelPanel';
import RightNow from './Now';
import { comparisonName, missesSales, heldAgainst, nameOf, summaryOf } from './overview';
import {
    ActiveHours,
    Countries,
    Devices,
    OrderValues,
    Retention,
    RevenueByChannel,
    SearchesWithoutResults,
    TopChannels,
    TopProducts,
    TopSources,
} from './panels';
import type { PulseKey } from './pulse';
import SoldOut from './SoldOut';
import Statement from './Statement';
import StoreFunnel from './StoreFunnel';
import Tiles from './Tiles';
import TrendPanel, { showTrend } from './TrendPanel';
import VisitsPanel from './Visits';
import Vitals from './Vitals';

// The overview as Spur arranges it, see models/board.go.
const layout = (
    [
        ['performance', 'l'],
        ['trend', 't'],
        ['now', 's'],
        ['products', 's'],
        ['channels', 's'],
        ['funnel', 's'],
        ['statement', 'l'],
        ['visits', 't'],
        ['searches', 's'],
    ] as const
).map(([id, size]): Placed => ({ id, size, least: size, hidden: false }));

/** The demo's one long screen: the overview first, then a look at what the other screens of a real shop hold. */
export default function OverviewScreen({
    report,
    phone,
    children,
}: {
    report: Report;
    phone: boolean;
    children: ReactNode;
}) {
    const { period, shop, comparison, change } = report;
    const today = report.today!;
    const against = useMemo(() => chosenFrom(comparison, period), [comparison, period]);
    const day = useMemo(() => demoOverview(period, shop, against), [period, shop, against]);
    const more = useMemo(() => overview(period, shop, day.part), [period, shop, day.part]);
    // The curves add up to the same money as the channels above them.
    const revenue = {
        ...more.revenue,
        netSales: true,
        channels: more.revenue.channels
            .map((channel) => {
                const total = day.channels.rows.find((row) => row.key === channel.key)!.revenue;
                return { ...channel, total, days: channel.days.map((d) => Math.round((d * total) / channel.total)) };
            })
            .toSorted((a, b) => b.total - a.total),
    };
    const now = useMemo(() => live(shop, demoProducts(period, shop)), [shop, period]);
    const [metric, setMetric] = useState<PulseKey>('revenue');
    const name = useMemo(() => nameOf(period, today), [period, today]);
    const names = useMemo(() => heldAgainst(day.overview, today), [day, today]);
    const products = (stock?: 'out') => change({ view: 'products', stock: stock ?? null, sku: null, sort: null });
    const compare = against.length > 0;
    // Curves by day and the rhythm of a week need days to show.
    const weeks = lengthOf(period) >= 7;
    const scope = {
        ...report,
        comparing: {
            choices: comparisonsOf(period).map((c) => ({ ...c, ...comparisonName(c.key, period, today) })),
            chosen: against,
            most: 2,
            choose: (keys: string[]) => change({ compare: keys.length ? keys.join(',') : 'off' }),
        },
    };

    function choose(key: PulseKey) {
        setMetric(key);
        if (phone) requestAnimationFrame(showTrend);
    }

    const panels: Record<string, ReactNode> = {
        performance: <Tiles overview={day.overview} names={names} chosen={metric} choose={choose} />,
        trend: (
            <TrendPanel overview={day.overview} metric={metric} name={name} names={names} height={phone ? 240 : 296} />
        ),
        now: <RightNow now={now} />,
        products: (
            <TopProducts
                products={day.products}
                names={names}
                more={() => products()}
                open={(sku) => change({ view: 'products', sku })}
            />
        ),
        channels: <TopChannels channels={day.channels} names={names} />,
        funnel: <StoreFunnel overview={day.overview} names={names} />,
        statement: <Statement overview={day.overview} name={name} names={names} />,
        visits: <VisitsPanel overview={day.overview} names={names} />,
        searches: <SearchesWithoutResults searches={more.searches} />,
    };

    return (
        <main className="content">
            {children}
            <PageHeading report={scope} title={name.title} summary={summaryOf(report, day.overview)} />
            <Widgets
                widgets={layout}
                render={({ id }) => panels[id]}
                aside={{
                    after: 'now',
                    node: missesSales(day.overview) && (
                        <SoldOut overview={day.overview} names={names} open={() => products('out')} />
                    ),
                }}
            />
            <h2 className="chapter">Traffic</h2>
            {weeks && <RevenueByChannel revenue={revenue} />}
            <div className="dashboard-grid">
                <TopSources title="Referrers" sources={more.referrers} />
                <TopSources title="Campaigns" sources={more.campaigns} />
                <Countries countries={more.countries} />
                <Devices devices={more.devices} />
            </div>
            <Vitals vitals={more.vitals} speed={more.speed} pages={more.pages} minSamples={100} />
            <h2 className="chapter">Checkout and buyers</h2>
            <div className="dashboard-grid">
                <FunnelPanel title="Checkout funnel" steps={more.funnels.checkout} compare={compare} />
                <FunnelPanel title="Search to purchase" steps={more.funnels.search} compare={compare} />
                <OrderValues values={more.orderValues} />
                {weeks && <ActiveHours data={more} />}
            </div>
            <Retention cohorts={cohorts(shop)} />
        </main>
    );
}
