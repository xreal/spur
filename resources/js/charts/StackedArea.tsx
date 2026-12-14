import { areaY, defineChart } from '@tanstack/charts';
import { crosshair } from '@tanstack/charts/crosshair';
import { d3Curve } from '@tanstack/charts/d3/shape';
import { scaleLinear } from '@tanstack/charts/scales/linear';
import { scalePoint } from '@tanstack/charts/scales/point';
import { tooltip } from '@tanstack/charts/tooltip';
import { curveMonotoneX } from 'd3-shape';
import { useMemo } from 'react';
import { formatDay } from '@/lib/format';
import { swatch } from './palette';
import { SpurChart } from './SpurChart';

export type Series = { key: string; label: string; values: number[] };

const curve = d3Curve(curveMonotoneX);

export default function StackedArea({
    dates,
    series,
    label,
    format,
    axis,
    height = 200,
}: {
    dates: Date[];
    series: Series[];
    label: string;
    format: (value: number) => string;
    axis: (value: number) => string;
    height?: number;
}) {
    const definition = useMemo(() => {
        const days = dates.map(formatDay);
        const rows = series.flatMap((s, index) =>
            days.map((date, i) => {
                const below = series.slice(0, index).reduce((sum, other) => sum + other.values[i], 0);
                return { date, series: s.label, index, low: below, high: below + s.values[i], value: s.values[i] };
            }),
        );
        const tick = Math.ceil(days.length / 6);
        return defineChart({
            marks: [
                ...series.map((s, index) =>
                    areaY(
                        rows.filter((row) => row.index === index),
                        {
                            x: 'date',
                            y1: 'low',
                            y2: 'high',
                            fill: swatch(index),
                            fillOpacity: 0.78,
                            stroke: 'var(--surface)',
                            strokeWidth: 1.5,
                            curve,
                        },
                    ),
                ),
                crosshair({ x: { stroke: 'var(--muted)', strokeOpacity: 0.5 }, y: false }),
            ],
            margin: { top: 8, left: 16 },
            scales: {
                x: {
                    scale: scalePoint<string>,
                    axis: {
                        line: false,
                        ticks: { size: 0, padding: 10, values: days.filter((_, i) => i % tick === 0) },
                        tickLabels: { fontSize: 11, opacity: 1, thin: { minGap: 20, priority: 'ends' } },
                    },
                },
                y: {
                    scale: scaleLinear,
                    nice: 4,
                    side: 'right',
                    grid: { stroke: 'var(--line)', strokeOpacity: 1 },
                    axis: {
                        line: false,
                        ticks: { count: 4, size: 0, padding: 10, format: axis },
                        tickLabels: { fontSize: 11, opacity: 1 },
                    },
                },
            },
            focus: 'group-x',
            maxFocusDistance: Infinity,
            tooltip: {
                use: tooltip,
                formatGroup(points) {
                    const date = points[0].datum.date;
                    const lines = rows
                        .filter((row) => row.date === date)
                        .toReversed()
                        .map((row) => row.series + ' · ' + format(row.value));
                    return [date, ...lines].join('\n');
                },
            },
        });
    }, [dates, series, format, axis]);
    return <SpurChart definition={definition} label={label} height={height} />;
}
