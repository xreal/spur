import { Link } from '@inertiajs/react';
import { ChevronRight } from 'lucide-react';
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
import {
    channelName,
    conversion,
    measureName,
    revenueSeries,
    type ChannelRevenue,
    type Channels,
    type Sources,
    type TopChannel,
} from '@/admin/sources';
import SegmentList from '@/audience/SegmentList';
import BarList from '@/charts/BarList';
import Cohort from '@/charts/Cohort';
import Heatmap from '@/charts/Heatmap';
import { swatch } from '@/charts/palette';
import SegmentedBar from '@/charts/SegmentedBar';
import Name from '@/components/Name';
import Panel, { PanelMessage } from '@/components/Panel';
import { brief, moneyIn, number, percent } from '@/lib/format';
import { parseDay, shift } from '@/lib/period';
import Change from './Change';
import { weekdayNames, type Overview } from './demo';
import type { Name as NameOf } from './overview';
import type { TopProduct, ZeroResultSearch } from './pulse';

const StackedArea = lazy(() => import('@/charts/StackedArea'));
const Columns = lazy(() => import('@/charts/Columns'));

const rate = (value: number | null) => (value === null ? '–' : percent(value));
const share = (value: number, whole: number) => percent(value / (whole || 1), 0);
const hourLabels = Array.from({ length: 24 }, (_, h) => String(h).padStart(2, '0') + ':00');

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
        <Panel title={title}>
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

/** One way to look at where visits come from, in its first figures. */
export function TopSources({ title, sources }: { title: string; sources: Sources }) {
    return (
        <Panel title={title}>
            <SourceList sources={sources} brief />
        </Panel>
    );
}

/** The earlier stretches that measured any of the rows; a column of nothing but "new" tells nothing. */
function compared<Key extends string>(
    names: NameOf[],
    rows: { against: Partial<Record<Key, number | null>>[] }[],
    ...keys: Key[]
) {
    return names
        .map((name, i) => ({ ...name, i }))
        .filter(({ i, left }) => !left && rows.some(({ against }) => keys.some((key) => against[i]?.[key])));
}

/** The way to the screen with every row; the teaser itself shows only the first few. The demo opens its own views. */
export type Way = string | (() => void);

export function More({ href, children }: { href?: Way; children: ReactNode }) {
    if (!href) return null;
    if (typeof href === 'function') {
        return (
            <button className="panel-link" onClick={href}>
                {children}
                <ChevronRight />
            </button>
        );
    }
    return (
        <Link className="panel-link" href={href}>
            {children}
            <ChevronRight />
        </Link>
    );
}

/** Best sellers beside how each of them sold in every earlier stretch. */
export function TopProducts({
    products,
    names,
    more,
    open,
}: {
    products: TopProduct[];
    names: NameOf[];
    more?: Way;
    open?: (sku: string) => void;
}) {
    const all = products.map((p) => p.name ?? p.sku);
    return (
        <Panel title="Top products" aside={<More href={more}>All products</More>}>
            {products.length ? (
                <BarList
                    caption="Products by units sold, as browsers reported them"
                    name="Product"
                    rows={products}
                    rowKey={(p) => p.sku}
                    measure={(p) => p.units}
                    onSelect={open && ((p) => open(p.sku))}
                    label={(p) => <Name among={all}>{p.name ?? p.sku}</Name>}
                    columns={[
                        { label: 'Views', value: (p) => number(p.views), needs: 'full' },
                        { label: 'Added to cart', value: (p) => number(p.carts), needs: 'full' },
                        { label: 'Units', value: (p) => brief(p.units), strong: true },
                        ...compared(names, products, 'units', 'views').map(({ name, short, slack, i }, place) => ({
                            label: short,
                            // Beside a second one, too little of a long name would be left.
                            needs: place ? ('third' as const) : undefined,
                            value: (p: TopProduct) => (
                                <Change
                                    now={p.units}
                                    then={p.against[i]?.units}
                                    rule={{
                                        pieces: true,
                                        cases: p.against[i]?.units,
                                        tolerance: slack,
                                        dense: true,
                                    }}
                                    name={name}
                                />
                            ),
                        })),
                    ]}
                />
            ) : (
                <PanelMessage>No product was viewed or sold in this period.</PanelMessage>
            )}
        </Panel>
    );
}

/** Where the money came from, beside what each channel brought in every earlier stretch. */
export function TopChannels({
    channels,
    names,
    more,
    open,
}: {
    channels: Channels;
    names: NameOf[];
    more?: string;
    open?: (channel: string) => void;
}) {
    const { rows, currency, netSales } = channels;
    const { briefMoney } = moneyIn(currency);
    const shown = rows.slice(0, 6);
    return (
        <Panel title="Channels" aside={<More href={more}>Acquisition</More>}>
            {shown.length ? (
                <BarList
                    caption={'Channels by ' + measureName(netSales).toLowerCase()}
                    name="Channel"
                    rows={shown}
                    rowKey={(c) => c.key}
                    measure={(c) => Math.max(c.revenue, 0)}
                    onSelect={open && ((c) => open(c.key))}
                    label={(c) => <Name>{channelName(c.key)}</Name>}
                    columns={[
                        { label: 'Visits', value: (c) => number(c.visits.count), needs: 'full' },
                        { label: 'Conv.', value: (c) => rate(conversion(c.visits)), needs: 'full' },
                        { label: measureName(netSales), value: (c) => briefMoney(c.revenue), strong: true },
                        ...compared(names, channels.rows, 'revenue', 'visits').map(({ name, short, slack, i }) => ({
                            label: short,
                            value: (c: TopChannel) => (
                                <Change
                                    now={c.revenue}
                                    then={c.against[i]?.revenue}
                                    rule={{
                                        cases: c.against[i]?.orders ?? 0,
                                        tolerance: slack,
                                        write: briefMoney,
                                        dense: true,
                                    }}
                                    name={name}
                                />
                            ),
                        })),
                    ]}
                />
            ) : (
                <PanelMessage>No visits in this period.</PanelMessage>
            )}
        </Panel>
    );
}

export function Countries({ countries }: { countries: Segments }) {
    return (
        <Panel title="Countries">
            <SegmentList segments={countries} brief />
        </Panel>
    );
}

export function Devices({ devices }: { devices: Segments }) {
    return (
        <Panel title="Devices">
            <SegmentedBar
                label="Visits by device"
                segments={devices.rows.map((d) => ({
                    key: d.key,
                    label: deviceName(d.key),
                    value: d.visits.count,
                    detail: percent(conversion(d.visits) ?? 0) + ' conversion',
                }))}
            />
        </Panel>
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
                more ? <More href={more}>All searches</More> : <span className="panel-note">From 2 sessions a day</span>
            }
        >
            {searches.length ? (
                <BarList
                    caption="Searches without results, most frequent first"
                    name="Search term"
                    rows={searches}
                    rowKey={(s) => s.query}
                    measure={(s) => s.searches}
                    label={(s) => <Name>{s.query}</Name>}
                    columns={[{ label: 'Searches', value: (s) => number(s.searches), strong: true }]}
                />
            ) : (
                <PanelMessage>No search came up empty for 2 or more sessions in a day.</PanelMessage>
            )}
        </Panel>
    );
}

export function Retention({ cohorts }: { cohorts: Cohorts }) {
    // The months before the first recognized buyer have nothing to tell.
    const all = cohortRows(cohorts);
    const first = all.findIndex((row) => row.size > 0);
    if (first < 0) {
        return (
            <Panel title="Repeat buyers">
                <PanelMessage>No recognized buyer placed a first order in these months.</PanelMessage>
            </Panel>
        );
    }
    return (
        <Panel title="Repeat buyers">
            <p className="panel-lead">Share of first-time buyers who ordered again, by month since their first order</p>
            <Cohort
                caption="Repeat purchase rate by first-order month"
                columns={cohortHeadings}
                rows={all.slice(first)}
            />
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
