import { areaY, defineChart, lineY } from '@tanstack/charts';
import { crosshair } from '@tanstack/charts/crosshair';
import { d3Curve } from '@tanstack/charts/d3/shape';
import { scaleLinear } from '@tanstack/charts/scales/linear';
import { scalePoint } from '@tanstack/charts/scales/point';
import { tooltip } from '@tanstack/charts/tooltip';
import { curveMonotoneX } from 'd3-shape';
import { useMemo } from 'react';
import { formatDay } from '@/lib/format';
import { shift } from '@/lib/period';
import { SpurChart } from './SpurChart';

// A null value leaves a gap: an undefined figure is not a zero.
export type TrendDay = { date: Date; value: number | null; previous: number | null };

const curve = d3Curve(curveMonotoneX);

// One metric over time: current period solid, previous period dashed on the same calendar slots.
export default function Trend({
    days,
    label,
    format,
    axis,
    compare,
    height = 220,
    formatDate = formatDay,
    inset = 16,
}: {
    days: TrendDay[];
    label: string;
    format: (value: number) => string;
    axis: (value: number) => string;
    compare: boolean;
    height?: number;
    formatDate?: (day: Date) => string;
    /** Room before the first point; the label of its date is centred on it and needs half its width. */
    inset?: number;
}) {
    const definition = useMemo(() => {
        const show = (value: number | null) => (value === null ? '–' : format(value));
        const data = days.map(({ date, value, previous }) => ({
            date: formatDate(date),
            before: formatDate(shift(date, -days.length)),
            value,
            previous,
        }));
        const tick = Math.ceil(data.length / 8);
        const single = data.length === 1;
        const marks = [
            areaY(data, { x: 'date', y1: 0, y2: 'value', fill: 'url(#trend)', fillOpacity: 1, curve }),
            lineY(data, { x: 'date', y: 'value', stroke: 'var(--ts-chart-1)', strokeWidth: 2, curve, points: single }),
        ];
        if (compare)
            marks.unshift(
                lineY(data, {
                    x: 'date',
                    y: 'previous',
                    stroke: 'var(--compare)',
                    strokeWidth: 1.5,
                    strokeDasharray: '4 4',
                    curve,
                    points: single,
                }),
            );
        return defineChart({
            marks: [...marks, crosshair({ x: { stroke: 'var(--muted)', strokeOpacity: 0.5 }, y: false })],
            margin: { top: 8, left: inset },
            scales: {
                x: {
                    scale: scalePoint<string>,
                    axis: {
                        line: false,
                        ticks: {
                            size: 0,
                            padding: 10,
                            values: data.filter((_, i) => i % tick === 0).map((d) => d.date),
                        },
                        tickLabels: { fontSize: 11, opacity: 1, thin: { minGap: 24, priority: 'ends' } },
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
            gradients: [
                {
                    id: 'trend',
                    x1: 0,
                    y1: 1,
                    x2: 0,
                    y2: 0,
                    stops: [
                        { offset: 0, color: 'var(--ts-chart-1)', opacity: 0 },
                        { offset: 1, color: 'var(--ts-chart-1)', opacity: 0.12 },
                    ],
                },
            ],
            focus: 'group-x',
            maxFocusDistance: Infinity,
            tooltip: {
                use: tooltip,
                formatGroup(points) {
                    const row = points[0].datum;
                    return (
                        row.date +
                        ' · ' +
                        show(row.value) +
                        (compare ? '\n' + row.before + ' · ' + show(row.previous) : '')
                    );
                },
            },
        });
    }, [days, format, axis, compare, formatDate, inset]);
    return <SpurChart definition={definition} label={label} height={height} />;
}
