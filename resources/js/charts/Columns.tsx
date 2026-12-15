import { barY, defineChart } from '@tanstack/charts';
import { scaleBand } from '@tanstack/charts/scales/band';
import { scaleLinear } from '@tanstack/charts/scales/linear';
import { tooltip } from '@tanstack/charts/tooltip';
import { useMemo } from 'react';
import { number } from '@/lib/format';
import { SpurChart } from './SpurChart';

export type Column = { label: string; value: number; emphasis?: boolean };

type Props = {
    columns: Column[];
    label: string;
    format: (column: Column) => string;
    height?: number;
    /** Show category labels under the bars; sparklines go without. */
    axis?: boolean;
};

// Columns count things, and there is no half an order to label on the axis.
const whole = (value: number) => (Number.isInteger(value) ? number(value) : '');

// Columns in one muted tone; emphasis paints the one that carries the story in the accent.
export default function Columns({ columns, label, format, height = 160, axis = true }: Props) {
    const definition = useMemo(() => {
        const emphasised = columns.some((c) => c.emphasis);
        return defineChart({
            marks: [
                barY(columns, {
                    x: 'label',
                    y: 'value',
                    fill: (c) => (!emphasised || c.emphasis ? 'var(--ts-chart-1)' : 'var(--compare)'),
                    fillOpacity: emphasised ? 1 : 0.9,
                    radius: { end: 3 },
                    maxThickness: 24,
                    key: 'label',
                }),
            ],
            margin: axis ? { top: 6, left: 4 } : { top: 2, right: 0, bottom: 0, left: 0 },
            scales: {
                x: {
                    scale: scaleBand<string>()
                        .domain(columns.map((c) => c.label))
                        .padding(0.22),
                    axis: axis
                        ? {
                              line: false,
                              ticks: { size: 0, padding: 8 },
                              tickLabels: { fontSize: 11, opacity: 1, thin: { minGap: 10 } },
                          }
                        : false,
                },
                y: {
                    scale: scaleLinear,
                    nice: 3,
                    side: 'right',
                    grid: axis ? { stroke: 'var(--line)', strokeOpacity: 1 } : false,
                    axis: axis
                        ? {
                              line: false,
                              ticks: { count: 3, size: 0, padding: 8, format: whole },
                              tickLabels: { fontSize: 11, opacity: 1 },
                          }
                        : false,
                },
            },
            tooltip: { use: tooltip, formatGroup: (points) => format(points[0].datum) },
        });
    }, [columns, format, axis]);
    return <SpurChart definition={definition} label={label} height={height} />;
}
