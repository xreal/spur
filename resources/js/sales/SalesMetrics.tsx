import { useMemo } from 'react';
import MetricsPanel from '@/charts/MetricsPanel';
import type { PeriodScope } from '@/lib/period';
import { summarize, trends, type Pulse, type PulseKey } from '@/overview/pulse';

// What sold and what went back; visitors and conversion belong to the overview.
const money: PulseKey[] = ['revenue', 'orders', 'aov', 'refunds'];

/** The money figures of the pulse with their shared trend per day. */
export default function SalesMetrics({ pulse, scope, phone }: { pulse: Pulse; scope: PeriodScope; phone: boolean }) {
    const metrics = useMemo(() => summarize(pulse).filter((m) => money.includes(m.key)), [pulse]);
    const days = useMemo(() => trends(pulse), [pulse]);
    return (
        <MetricsPanel
            label="Sales"
            metrics={metrics}
            trends={days}
            period={scope.period}
            compare={scope.compare}
            phone={phone}
        />
    );
}
