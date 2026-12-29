import { areaY, defineChart, dot, lineY } from '@tanstack/charts';
import { crosshair } from '@tanstack/charts/crosshair';
import { Chart } from '@tanstack/charts/react/tooltip';
import { scaleLinear } from '@tanstack/charts/scales/linear';
import { scalePoint } from '@tanstack/charts/scales/point';
import { tooltip } from '@tanstack/charts/tooltip';
import { useMemo, type ReactNode } from 'react';

type Point = { tick: string; index: number; value: number | null };

/** The first series is now, the others are what it is held against. Null values leave a gap. */
export type Line = { name: string; values: (number | null)[] };

// Dash and colour tell the lines apart, so neither has to do it alone.
const looks = [
    { stroke: 'var(--ts-chart-1)', strokeWidth: 2.25 },
    { stroke: 'var(--compare)', strokeWidth: 1.75, strokeDasharray: '5 4' },
    { stroke: 'var(--compare-2)', strokeWidth: 2.25, strokeDasharray: '0.1 4.5' },
];

/** One metric now, against up to two earlier stretches on the same axis. */
export default function Lines({
    lines,
    ticks,
    headings,
    label,
    axis,
    format,
    change,
    height,
    filled = true,
    open = false,
}: {
    lines: Line[];
    ticks: string[];
    /** The title of the tooltip at each place of the axis. */
    headings: string[];
    label: string;
    axis: (value: number) => string;
    format: (value: number) => string;
    /** How now compares with another line at one place. */
    change: (now: number, then: number, index: number, line: number) => ReactNode;
    height: number;
    /** Amounts start at zero and are filled; ratios show the range they move in. */
    filled?: boolean;
    /** The first line is still being written: its end is marked. */
    open?: boolean;
}) {
    const definition = useMemo(() => {
        const [now, ...earlier] = lines.map(({ values }) =>
            values.map((value, index): Point => ({ tick: ticks[index], index, value })),
        );
        const last = now.findLast((point) => point.value !== null);
        const line = (data: Point[], look: number) => [
            lineY(data, { x: 'tick', y: 'value', ...looks[look] }),
            // A value between two gaps has no line to be on.
            dot(
                data.filter(({ value }, i) => value !== null && !known(data[i - 1]) && !known(data[i + 1])),
                { x: 'tick', y: 'value', r: 2.5, fill: looks[look].stroke },
            ),
        ];
        const values = lines.flatMap((line) => line.values).filter((value) => value !== null);
        const low = Math.min(...values);
        return defineChart({
            marks: [
                ...earlier.flatMap((data, i) => line(data, i + 1)).toReversed(),
                ...(filled
                    ? [areaY(now, { x: 'tick', y1: 0, y2: 'value', fill: 'var(--ts-chart-1)', fillOpacity: 0.08 })]
                    : []),
                ...line(now, 0),
                ...(open && last
                    ? [
                          dot([last], { x: 'tick', y: 'value', r: 8, fill: 'var(--ts-chart-1)', fillOpacity: 0.18 }),
                          dot([last], {
                              x: 'tick',
                              y: 'value',
                              r: 4,
                              fill: 'var(--ts-chart-1)',
                              stroke: 'var(--surface)',
                              strokeWidth: 2,
                          }),
                      ]
                    : []),
                crosshair({ x: { stroke: 'var(--muted)', strokeOpacity: 0.5 }, y: false }),
            ],
            margin: { top: 10, right: 14 },
            scales: {
                x: {
                    scale: scalePoint<string>,
                    axis: {
                        line: false,
                        ticks: { size: 0, padding: 10, values: spread(ticks) },
                        tickLabels: { fontSize: 11, opacity: 1, thin: { minGap: 20, priority: 'ends' } },
                    },
                },
                y: {
                    // Rounded below zero as well, a refund in the night would cost the chart a fifth of its height.
                    ...(filled && low < 0
                        ? { scale: scaleLinear().domain([low, roundedUp(Math.max(...values, 0))]) }
                        : { scale: scaleLinear, nice: 4 }),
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
                // Read out in place of the drawn body.
                formatGroup: (points) => {
                    const { index } = points[0].datum;
                    const told = lines.flatMap(({ name, values }) => {
                        const value = values[index];
                        return value === null || value === undefined ? [] : [name + ' ' + format(value)];
                    });
                    return headings[index] + ': ' + told.join(', ');
                },
            },
        });
    }, [lines, ticks, headings, axis, format, filled, open]);

    return (
        <Chart
            definition={definition}
            ariaLabel={label}
            height={height}
            className="min-w-0 tabular-nums"
            renderTooltipBody={({ points }) => {
                const { index } = points[0].datum as Point;
                const now = lines[0].values[index];
                return (
                    <div className="lines-tip">
                        <strong>{headings[index]}</strong>
                        {lines.map(({ name, values }, i) => {
                            const value = values[index];
                            if (value === null || value === undefined) return null;
                            return (
                                <p key={name}>
                                    <i className="line-key" data-line={i} />
                                    <span>{name}</span>
                                    <b>{format(value)}</b>
                                    {i > 0 && now !== null && change(now, value, index, i)}
                                </p>
                            );
                        })}
                    </div>
                );
            }}
        />
    );
}

const known = (point?: Point) => point !== undefined && point.value !== null;

const roundedUp = (value: number) => scaleLinear().domain([0, value]).nice(4).domain()[1];

/** Ticks worth a label: hours in threes, days about eight times, always from the start. */
function spread(ticks: string[]) {
    const step = ticks[0]?.includes(':') ? 3 : Math.ceil(ticks.length / 8);
    return ticks.filter((_, i) => i % step === 0);
}
