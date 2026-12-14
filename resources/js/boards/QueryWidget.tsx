import { lazy, Suspense } from 'react';
import Loads from '@/admin/Loads';
import { isCurrent, type Days } from '@/admin/scope';
import BarList from '@/charts/BarList';
import Funnel from '@/charts/Funnel';
import type { TrendDay } from '@/charts/Trend';
import Delta from '@/components/Delta';
import Panel, { PanelMessage } from '@/components/Panel';
import { formatRange, isoDay, lengthOf, parseDay, shift } from '@/lib/period';
import { dimensionNames, metricName, missingIsZero, readsBrowserPurchases } from './catalog';
import { formatsOf, keyName, type Figures, type Formats, type Series } from './figures';
import type { Chart, Query, QueryWidget as Widget } from './layout';

const Trend = lazy(() => import('@/charts/Trend'));

/** A query widget as the board shows it: available while the catalog still reads its metric. */
export type ShownWidget = Widget & { available: boolean };

type Props = { widget: ShownWidget; figures?: Figures; currency: string; period: Days };

const heights: Record<Chart, number> = { kpi: 124, trend: 330, bars: 240, table: 240, funnel: 330 };

/** One query widget: its figures once they arrive, a retry if its read failed, a calm word if it cannot be read. */
export default function QueryWidget({ widget, figures, currency, period }: Props) {
    if (!widget.available) return <Unavailable title={widget.title} />;
    return (
        <Loads prop={'widget_' + widget.id} title={widget.title} height={heights[widget.chart]}>
            {figures &&
                // The period picker reaches back at most 90 days, so even a metric capped at 90 days reads all of it.
                (isCurrent(figures.current, period) ? (
                    <Shown widget={widget} figures={figures} formats={formatsOf(figures.current.format, currency)} />
                ) : (
                    <Panel title={widget.title}>
                        <PanelMessage>
                            <span role="status">Loading {widget.title.toLowerCase()}…</span>
                        </PanelMessage>
                    </Panel>
                ))}
        </Loads>
    );
}

function Unavailable({ title }: { title: string }) {
    return (
        <Panel title={title}>
            <PanelMessage>No longer available</PanelMessage>
        </Panel>
    );
}

function Shown({ widget, figures, formats }: { widget: Widget; figures: Figures; formats: Formats }) {
    const { current, previous } = figures;
    const note = readsBrowserPurchases(widget.query.metric) && (
        <span className="panel-note">Purchases the browser saw</span>
    );
    return (
        <Panel title={widget.title} aside={note}>
            {empty(widget, current) ? (
                <PanelMessage>No data in this period</PanelMessage>
            ) : (
                <Drawn widget={widget} current={current} previous={previous} formats={formats} />
            )}
        </Panel>
    );
}

// A funnel always has a row per step; it is empty when nobody took the first one.
const empty = (widget: Widget, current: Series) =>
    widget.chart === 'funnel' ? !current.rows[0]?.value : current.rows.length === 0;

type Drawing = { widget: Widget; current: Series; previous?: Series; formats: Formats };

function Drawn({ widget, current, previous, formats }: Drawing) {
    const { query } = widget;
    switch (widget.chart) {
        case 'kpi':
            return <Kpi current={current} previous={previous} formats={formats} />;
        case 'trend':
            return <DailyTrend widget={widget} current={current} previous={previous} formats={formats} />;
        case 'bars':
            return (
                <BarList
                    rows={current.rows}
                    caption={widget.title}
                    name={dimensionNames[query.by ?? '']}
                    label={(row) => keyName(query.by, row.key)}
                    measure={(row) => Math.max(0, row.value)}
                    columns={[{ label: valueName(query), value: (row) => formats.value(row.value), strong: true }]}
                    rowKey={(row) => row.key}
                />
            );
        case 'table':
            return (
                <table className="query-table">
                    <caption className="sr-only">{widget.title}</caption>
                    <thead>
                        <tr>
                            <th scope="col">{dimensionNames[query.by ?? '']}</th>
                            <th scope="col">{valueName(query)}</th>
                        </tr>
                    </thead>
                    <tbody>
                        {current.rows.map((row) => (
                            <tr key={row.key}>
                                <th scope="row">{keyName(query.by, row.key)}</th>
                                <td>{formats.value(row.value)}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            );
        case 'funnel':
            return (
                <Funnel
                    steps={current.rows.map((row) => ({ label: row.key, value: row.value, previous: 0 }))}
                    compare={false}
                />
            );
    }
}

const joins = { ratio: ' / ', difference: ' − ', percent: ' as % of ' };

function valueName({ metric, combine }: Query) {
    if (!combine) return metricName(metric);
    return metricName(metric) + joins[combine.op] + metricName(combine.metric).toLowerCase();
}

// A merchant's own metric has no direction Spur could judge, so its change shows without a verdict.
function Kpi({ current, previous, formats }: Omit<Drawing, 'widget'>) {
    const value = current.rows[0].value;
    const before = previous?.rows[0]?.value;
    return (
        <div className="kpi">
            <p className="stat-value">
                {formats.value(value)}
                {before !== undefined && (
                    <Delta current={value} previous={before} points={current.format === 'percent'} neutral />
                )}
            </p>
            {previous && (
                <p className="stat-detail">
                    {before === undefined ? 'No figure for the period before' : 'Previously ' + formats.value(before)}
                </p>
            )}
        </div>
    );
}

function DailyTrend({ widget, current, previous, formats }: Drawing) {
    const period = { from: parseDay(current.period.from), to: parseDay(current.period.to) };
    const days = daysOf(current, previous, missingIsZero(widget.query));
    return (
        <div className="chart">
            <div className="legend">
                <span>{formatRange(period)}</span>
                {previous && (
                    <span>
                        {formatRange({ from: parseDay(previous.period.from), to: parseDay(previous.period.to) })}
                    </span>
                )}
            </div>
            <Suspense
                fallback={
                    <div style={{ height: 220 }} role="status">
                        Loading trend…
                    </div>
                }
            >
                <Trend
                    days={days}
                    label={widget.title + ' by day'}
                    format={formats.value}
                    axis={formats.axis}
                    compare={previous !== undefined}
                />
            </Suspense>
        </div>
    );
}

/** Every day of the period, each beside the same day of the period before. */
function daysOf(current: Series, previous: Series | undefined, zero: boolean): TrendDay[] {
    const from = parseDay(current.period.from);
    const length = lengthOf({ from, to: parseDay(current.period.to) });
    const now = new Map(current.rows.map((row) => [row.key, row.value]));
    const before = new Map(previous?.rows.map((row) => [row.key, row.value]));
    const missing = zero ? 0 : null;
    return Array.from({ length }, (_, i) => {
        const date = shift(from, i);
        return {
            date,
            value: now.get(isoDay(date)) ?? missing,
            previous: previous ? (before.get(isoDay(shift(date, -length))) ?? missing) : null,
        };
    });
}
