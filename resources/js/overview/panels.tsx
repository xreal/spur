import { Link } from '@inertiajs/react';
import { ArrowRight } from 'lucide-react';
import { lazy, Suspense, type ReactNode } from 'react';
import SourceList from '@/acquisition/SourceList';
import {
    cohortHeadings,
    cohortRows,
    valueColumns,
    type Cohorts,
    type OrderValues as OrderValueSpread,
} from '@/admin/customers';
import { deviceName, type Segments } from '@/admin/audience';
import { conversion, measureName, revenueSeries, type ChannelRevenue, type Sources } from '@/admin/sources';
import SegmentList from '@/audience/SegmentList';
import BarList from '@/charts/BarList';
import Cohort from '@/charts/Cohort';
import Heatmap from '@/charts/Heatmap';
import { swatch } from '@/charts/palette';
import SegmentedBar from '@/charts/SegmentedBar';
import Panel, { PanelMessage, TabbedPanel } from '@/components/Panel';
import { moneyIn, number, percent } from '@/lib/format';
import { parseDay, shift } from '@/lib/period';
import { weekdayNames, type Overview } from './demo';
import type { ProductActivity, ZeroResultSearch } from './pulse';

const StackedArea = lazy(() => import('@/charts/StackedArea'));
const Columns = lazy(() => import('@/charts/Columns'));

const share = (value: number, whole: number) => percent(value / (whole || 1), 0);
const hourLabels = Array.from({ length: 24 }, (_, h) => (h % 12 || 12) + (h < 12 ? ' AM' : ' PM'));

function ChartSlot({ height, children }: { height: number; children: React.ReactNode }) {
    return <Suspense fallback={<div style={{ height }} role="status" />}>{children}</Suspense>;
}

export function RevenueByChannel({ revenue }: { revenue: ChannelRevenue }) {
    const { money, compactMoney } = moneyIn(revenue.currency);
    const series = revenueSeries(revenue);
    const from = parseDay(revenue.period.from);
    const dates = (series[0]?.values ?? []).map((_, day) => shift(from, day));
    const totals = series.map((s) => s.values.reduce((a, b) => a + b, 0));
    const whole = totals.reduce((a, b) => a + b, 0);
    const title = measureName(revenue.netSales) + ' by channel';
    return (
        <Panel title={title} className="channel-revenue">
            {series.length ? (
                <div className="split-chart">
                    <ChartSlot height={210}>
                        <StackedArea
                            dates={dates}
                            series={series}
                            label={title + ' per day'}
                            format={money}
                            axis={compactMoney}
                            height={210}
                        />
                    </ChartSlot>
                    <ul className="series-legend">
                        {series.toReversed().map((s) => {
                            const index = series.indexOf(s);
                            return (
                                <li key={s.key}>
                                    <i style={{ background: swatch(index) }} />
                                    <span>{s.label}</span>
                                    <strong>{compactMoney(totals[index])}</strong>
                                    <small>{share(totals[index], whole)}</small>
                                </li>
                            );
                        })}
                    </ul>
                </div>
            ) : (
                <PanelMessage>No orders in this period.</PanelMessage>
            )}
        </Panel>
    );
}

export function Acquisition({
    channels,
    referrers,
    campaigns,
}: Record<'channels' | 'referrers' | 'campaigns', Sources>) {
    return (
        <TabbedPanel
            label="Acquisition"
            tabs={[
                { value: 'channels', label: 'Channels', content: <SourceList sources={channels} brief /> },
                { value: 'referrers', label: 'Referrers', content: <SourceList sources={referrers} brief /> },
                { value: 'campaigns', label: 'Campaigns', content: <SourceList sources={campaigns} brief /> },
            ]}
        />
    );
}

/** The way to the screen with every row; the teaser itself shows only the first few. */
export function More({ href, children }: { href?: string; children: ReactNode }) {
    if (!href) return null;
    return (
        <Link className="panel-link" href={href}>
            {children} <ArrowRight />
        </Link>
    );
}

export function TopChannels({
    channels,
    open,
    more,
}: {
    channels: Sources;
    open?: (channel: string) => void;
    more?: string;
}) {
    return (
        <Panel title="Top channels" aside={<More href={more}>All channels</More>}>
            <SourceList sources={channels} brief select={open && ((row) => open(row.key))} />
        </Panel>
    );
}

export function TopProducts({ products, open }: { products: ProductActivity[]; open?: (sku: string) => void }) {
    const ranked = products.toSorted((a, b) => b.views - a.views);
    return (
        <Panel title="Top products" aside={<span className="panel-note">By product views</span>}>
            {ranked.length ? (
                <BarList
                    caption="Products by views"
                    name="Product"
                    rows={ranked}
                    rowKey={(p) => p.sku}
                    measure={(p) => p.views}
                    onSelect={open && ((p) => open(p.sku))}
                    label={(p) => p.name ?? <span className="code">{p.sku}</span>}
                    columns={[
                        { label: 'Views', value: (p) => number(p.views), strong: true },
                        { label: 'Added to cart', value: (p) => number(p.carts) },
                        { label: 'Sold-out views', value: (p) => number(p.unavailable) },
                    ]}
                />
            ) : (
                <PanelMessage>No product views in this period.</PanelMessage>
            )}
        </Panel>
    );
}

/** Who visits, in the server's shape: countries ranked by visits, and the split of devices with their conversion. */
export function Audience({ countries, devices }: { countries: Segments; devices: Segments }) {
    return (
        <TabbedPanel
            label="Audience"
            tabs={[
                { value: 'countries', label: 'Countries', content: <SegmentList segments={countries} brief /> },
                {
                    value: 'devices',
                    label: 'Devices',
                    content: (
                        <SegmentedBar
                            label="Visits by device"
                            segments={devices.rows.map((d) => ({
                                key: d.key,
                                label: deviceName(d.key),
                                value: d.visits.count,
                                detail: percent(conversion(d.visits) ?? 0) + ' conversion',
                            }))}
                        />
                    ),
                },
            ]}
        />
    );
}

export function ActiveHours({ data }: { data: Overview }) {
    return (
        <Panel title="Orders by hour">
            <OrderHeatmap orders={data.activity} />
        </Panel>
    );
}

/** Orders per weekday (Monday first) and hour, with the busiest hour named. */
export function OrderHeatmap({ orders }: { orders: number[][] }) {
    const cells = orders.flat();
    const most = Math.max(0, ...cells);
    if (!most) return <PanelMessage>No orders in this period.</PanelMessage>;
    const peak = cells.indexOf(most);
    return (
        <>
            <p className="panel-lead">
                Busiest:{' '}
                <strong>
                    {weekdayNames[Math.floor(peak / 24)]}, {hourLabels[peak % 24]}
                </strong>{' '}
                with {most === 1 ? '1 order' : number(most) + ' orders'}
            </p>
            <Heatmap
                caption="Orders by weekday and hour"
                rows={weekdayNames}
                columns={hourLabels}
                values={orders}
                ticks={[0, 6, 12, 18]}
                describe={(r, c) => weekdayNames[r] + ', ' + hourLabels[c] + ': ' + number(orders[r][c]) + ' orders'}
            />
        </>
    );
}

// What shoppers wanted and could not find: demand the shop does not serve yet.
export function SearchesWithoutResults({ searches, more }: { searches: ZeroResultSearch[]; more?: string }) {
    return (
        <Panel
            title="Searches without results"
            aside={
                more ? (
                    <More href={more}>All searches</More>
                ) : (
                    <span className="panel-note">Shown from 2 sessions a day</span>
                )
            }
        >
            {searches.length ? (
                <BarList
                    caption="Searches without results, most frequent first"
                    name="Search term"
                    rows={searches}
                    rowKey={(s) => s.query}
                    measure={(s) => s.searches}
                    label={(s) => s.query}
                    columns={[{ label: 'Searches', value: (s) => number(s.searches), strong: true }]}
                />
            ) : (
                <PanelMessage>No search came up empty in this period.</PanelMessage>
            )}
        </Panel>
    );
}

export function Retention({ cohorts }: { cohorts: Cohorts }) {
    const rows = cohortRows(cohorts);
    if (!rows.some((row) => row.size)) {
        return (
            <Panel title="Repeat buyers">
                <PanelMessage>No recognized buyer placed a first order in these months.</PanelMessage>
            </Panel>
        );
    }
    return (
        <Panel title="Repeat buyers">
            <p className="panel-lead">Share of first-time buyers who ordered again, by month since their first order</p>
            <Cohort caption="Repeat purchase rate by first-order month" columns={cohortHeadings} rows={rows} />
        </Panel>
    );
}

export function OrderValues({ values }: { values: OrderValueSpread }) {
    const { money } = moneyIn(values.currency);
    if (!values.orders) {
        return (
            <Panel title="Order value">
                <PanelMessage>No orders in this period.</PanelMessage>
            </Panel>
        );
    }
    const { columns, describe } = valueColumns(values);
    return (
        <Panel title="Order value">
            <p className="panel-lead">
                Median order <strong>{money(values.median)}</strong>, average {money(values.average)} across{' '}
                {values.orders === 1 ? '1 order' : number(values.orders) + ' orders'}
            </p>
            <div className="chart">
                <ChartSlot height={170}>
                    <Columns columns={columns} label="Orders by order value" format={describe} height={170} />
                </ChartSlot>
            </div>
        </Panel>
    );
}
