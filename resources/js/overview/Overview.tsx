import { ArrowUpRight, PackageX } from 'lucide-react';
import { useMemo, type ReactNode } from 'react';
import { channelName } from '@/admin/sources';
import PageHeading from '@/components/PageHeading';
import { number, percent } from '@/lib/format';
import { demoProducts, total } from '@/workspace/catalog';
import type { Report } from '@/workspace/report';
import { cohorts, live, overview, type Overview as Data } from './demo';
import Live from './Live';
import FunnelPanel from './FunnelPanel';
import {
    ActiveHours,
    Countries,
    Devices,
    OrderValues,
    Retention,
    RevenueByChannel,
    SearchesWithoutResults,
    TopProducts,
    TopSources,
} from './panels';
import PulseMetrics, { PulseSummary } from './PulseMetrics';
import SalesBreakdown from './SalesBreakdown';
import Vitals from './Vitals';

function Leader({ data }: { data: Data }) {
    const leader = data.channels.rows.toSorted((a, b) => b.orders - a.orders)[0];
    return <>{channelName(leader.key)} brought the most orders.</>;
}

export default function Overview({ report, phone, children }: { report: Report; phone: boolean; children: ReactNode }) {
    const { period, shop, compare, change } = report;
    const data = useMemo(() => overview(period, shop), [period, shop]);
    const products = useMemo(() => demoProducts(period, shop), [period, shop]);
    const now = useMemo(() => live(shop, products), [shop, products]);
    const stock = total(products);
    const before = total(products.flatMap((p) => p.previous));

    return (
        <main className="content">
            {children}
            <PageHeading
                report={report}
                summary={
                    <PulseSummary pulse={data.pulse} scope={report}>
                        <Leader data={data} />
                    </PulseSummary>
                }
            />
            <PulseMetrics pulse={data.pulse} scope={report} phone={phone} />
            <section className="panel attention" aria-label="Needs attention">
                <span className="attention-icon">
                    <PackageX size={18} />
                </span>
                <p>
                    <strong>
                        {percent(stock.unavailable / stock.views, 0)} of product views were for sold-out items.
                    </strong>
                    <span>
                        {number(stock.unavailable)} of {number(stock.views)} views
                        {compare && <> · previously {percent(before.unavailable / before.views, 0)}</>}
                    </span>
                </p>
                <button
                    className="control"
                    onClick={() => change({ view: 'products', stock: 'out', sku: null, sort: null })}
                >
                    Affected products <ArrowUpRight />
                </button>
            </section>
            <Live live={now} />
            <div className="dashboard-grid">
                <FunnelPanel title="Store funnel" steps={data.funnels.store} compare={compare} />
                <FunnelPanel title="Checkout funnel" steps={data.funnels.checkout} compare={compare} />
            </div>
            <RevenueByChannel revenue={data.revenue} />
            <div className="dashboard-grid thirds">
                <TopSources title="Channels" sources={data.channels} />
                <TopSources title="Referrers" sources={data.referrers} />
                <TopSources title="Campaigns" sources={data.campaigns} />
            </div>
            <div className="dashboard-grid">
                <TopProducts products={products} open={(sku) => change({ view: 'products', sku })} />
                <Countries countries={data.countries} />
                <Devices devices={data.devices} />
                <ActiveHours data={data} />
            </div>
            <Vitals vitals={data.vitals} speed={data.speed} pages={data.pages} minSamples={100} />
            <div className="dashboard-grid">
                <SalesBreakdown pulse={data.pulse} compare={compare} />
                <OrderValues values={data.orderValues} />
                <FunnelPanel title="Search to purchase" steps={data.funnels.search} compare={compare} />
                <SearchesWithoutResults searches={data.searches} />
            </div>
            <Retention cohorts={cohorts(shop)} />
        </main>
    );
}
