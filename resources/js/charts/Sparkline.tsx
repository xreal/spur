import { areaY, defineChart, lineY } from '@tanstack/charts';
import { crosshair } from '@tanstack/charts/crosshair';
import { d3Curve } from '@tanstack/charts/d3/shape';
import { scaleLinear } from '@tanstack/charts/scales/linear';
import { scalePoint } from '@tanstack/charts/scales/point';
import { tooltip } from '@tanstack/charts/tooltip';
import { curveMonotoneX } from 'd3-shape';
import { useMemo } from 'react';
import { SpurChart } from './SpurChart';

/** `label` is the tooltip text for the point, written by the caller who knows what it measures. */
export type SparkPoint = { key: string; value: number; usual: number; label: string };

const curve = d3Curve(curveMonotoneX);

// A small curve without axes: the shape against the usual dashed line is the message, the tooltip has the figures.
export default function Sparkline({
    points,
    label,
    height = 64,
}: {
    points: SparkPoint[];
    label: string;
    height?: number;
}) {
    const definition = useMemo(
        () =>
            defineChart({
                marks: [
                    lineY(points, {
                        x: 'key',
                        y: 'usual',
                        stroke: 'var(--compare)',
                        strokeWidth: 1.25,
                        strokeDasharray: '3 3',
                        curve,
                    }),
                    areaY(points, { x: 'key', y1: 0, y2: 'value', fill: 'url(#spark)', fillOpacity: 1, curve }),
                    lineY(points, { x: 'key', y: 'value', stroke: 'var(--ts-chart-1)', strokeWidth: 1.75, curve }),
                    crosshair({ x: { stroke: 'var(--muted)', strokeOpacity: 0.5 }, y: false }),
                ],
                margin: { top: 4, right: 1, bottom: 1, left: 1 },
                scales: {
                    x: { scale: scalePoint<string>, axis: false },
                    y: { scale: scaleLinear, axis: false, grid: false },
                },
                gradients: [
                    {
                        id: 'spark',
                        x1: 0,
                        y1: 1,
                        x2: 0,
                        y2: 0,
                        stops: [
                            { offset: 0, color: 'var(--ts-chart-1)', opacity: 0 },
                            { offset: 1, color: 'var(--ts-chart-1)', opacity: 0.14 },
                        ],
                    },
                ],
                focus: 'group-x',
                maxFocusDistance: Infinity,
                tooltip: { use: tooltip, formatGroup: (group) => group[0].datum.label },
            }),
        [points],
    );
    return <SpurChart definition={definition} label={label} height={height} />;
}
