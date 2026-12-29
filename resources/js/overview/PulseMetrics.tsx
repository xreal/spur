import { useMemo, type ReactNode } from 'react';
import MetricsPanel from '@/charts/MetricsPanel';
import { moneyIn, percent } from '@/lib/format';
import { describePeriod, isToday, lengthOf, type PeriodScope } from '@/lib/period';
import { summarize, trends, type Pulse } from './pulse';

// The figures row with its shared trend, for whichever pulse it is handed.
export default function PulseMetrics({ pulse, scope, phone }: { pulse: Pulse; scope: PeriodScope; phone: boolean }) {
    const metrics = useMemo(() => summarize(pulse), [pulse]);
    const days = useMemo(() => trends(pulse), [pulse]);
    return (
        <MetricsPanel
            label="Shop performance"
            metrics={metrics}
            trends={days}
            period={scope.period}
            compare={scope.compare}
            phone={phone}
        />
    );
}

// The one-sentence answer to "how is it going?". Children add what only their page knows.
export function PulseSummary({ pulse, scope, children }: { pulse: Pulse; scope: PeriodScope; children?: ReactNode }) {
    // The headline is the first metric, named as its tile: net sales once the shop splits its money.
    const [{ label, current, previous }] = summarize(pulse);
    const days = lengthOf(scope.period);
    // Said out loud, as the overview may have been held against another stretch.
    const before = days === 1 ? 'day before' : days + ' days before';
    const change = current !== null && previous !== null && previous > 0 ? current / previous - 1 : null;
    return (
        <>
            <strong>{current === null ? '–' : moneyIn(pulse.currency).money(current)}</strong> {label.toLowerCase()}{' '}
            {describePeriod(scope)}
            {scope.compare && change !== null && (
                <>
                    , {change >= 0 ? 'up' : 'down'} {percent(Math.abs(change))}
                    {isToday(scope) ? ' on the same time yesterday' : ' on the ' + before}
                </>
            )}
            .{children && <> {children}</>}
        </>
    );
}
