import { ChartLine, ChevronDown, type LucideIcon } from 'lucide-react';
import { lazy, Suspense, useState } from 'react';
import Delta from '@/components/Delta';
import { formatRange, lengthOf, shift, type Period } from '@/lib/period';
import type { TrendDay } from './Trend';

const Trend = lazy(() => import('./Trend'));

export type MetricSummary<K extends string> = {
    key: K;
    label: string;
    icon: LucideIcon;
    /** Null when the figure is undefined, such as an order value without orders. */
    current: number | null;
    previous: number | null;
    format: (value: number) => string;
    axis: (value: number) => string;
    inverse?: boolean;
    points?: boolean;
};

type Props<K extends string> = {
    label: string;
    metrics: MetricSummary<K>[];
    trends: Record<K, TrendDay[]>;
    period: Period;
    compare: boolean;
    phone: boolean;
};

// Figures first, then the shared trend for the one the merchant picked. Phones load the trend on demand.
export default function MetricsPanel<K extends string>({ label, metrics, trends, period, compare, phone }: Props<K>) {
    const [selected, setSelected] = useState(metrics[0].key);
    const [expanded, setExpanded] = useState(false);
    const showTrend = !phone || expanded;
    const metric = metrics.find((m) => m.key === selected) ?? metrics[0];
    const before = { from: shift(period.from, -lengthOf(period)), to: shift(period.from, -1) };

    return (
        <section className="panel performance" aria-label={label}>
            <div className="metrics" data-count={metrics.length}>
                {metrics.map((m) => {
                    const Icon = m.icon;
                    return (
                        <button
                            key={m.key}
                            className="metric"
                            aria-pressed={showTrend && metric.key === m.key}
                            onClick={() => {
                                setSelected(m.key);
                                setExpanded(true);
                            }}
                        >
                            <span className="metric-name">
                                <Icon size={15} />
                                {m.label}
                            </span>
                            <span className="metric-value">{m.current === null ? '–' : m.format(m.current)}</span>
                            {compare && m.current !== null && m.previous !== null && (
                                <Delta
                                    current={m.current}
                                    previous={m.previous}
                                    inverse={m.inverse}
                                    points={m.points}
                                    write={m.format}
                                />
                            )}
                        </button>
                    );
                })}
            </div>
            {phone && (
                <button className="toggle-trend" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
                    <ChartLine />
                    {expanded ? 'Hide trend' : 'Show trend'}
                    <ChevronDown className="ms-auto" />
                </button>
            )}
            {showTrend && (
                <div className="chart">
                    <div className="legend">
                        <span>{formatRange(period)}</span>
                        {compare && <span>{formatRange(before)}</span>}
                    </div>
                    <Suspense
                        fallback={
                            <div style={{ height: 220 }} role="status">
                                Loading trend…
                            </div>
                        }
                    >
                        <Trend
                            days={trends[metric.key]}
                            label={metric.label + ' by day'}
                            format={metric.format}
                            axis={metric.axis}
                            compare={compare}
                        />
                    </Suspense>
                </div>
            )}
        </section>
    );
}
