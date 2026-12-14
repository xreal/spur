import type { ChartValue } from '@tanstack/charts';
import { Chart, type ChartProps } from '@tanstack/charts/react';

type SpurChartProps<TDatum, TX extends ChartValue, TY extends ChartValue> = Pick<
    ChartProps<TDatum, TX, TY>,
    'definition' | 'ariaDescription' | 'onSelect'
> & {
    label: string;
    height?: number;
};

// Every chart goes through here, so sizing, numerals and theme colours stay
// one decision. Memoize the definition at the call site with useMemo.
export function SpurChart<TDatum, TX extends ChartValue, TY extends ChartValue>({
    label,
    height = 240,
    ...props
}: SpurChartProps<TDatum, TX, TY>) {
    return <Chart {...props} ariaLabel={label} height={height} className="min-w-0 tabular-nums" />;
}
