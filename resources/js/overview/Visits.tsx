import { Files, Footprints, LogOut, Timer } from 'lucide-react';
import Delta from '@/components/Delta';
import Panel, { PanelMessage } from '@/components/Panel';
import Stats, { type Stat } from '@/components/Stats';
import { duration, number, percent } from '@/lib/format';
import { ratio, type Pulse, type Totals } from './pulse';

type Figure = {
    label: string;
    icon: Stat['icon'];
    value: (t: Totals) => number | null;
    format: (value: number) => string;
    detail: (t: Totals) => string;
    inverse?: boolean;
    points?: boolean;
};

// Shops that send no page views never land a visit, and only spur.js measures engaged time: those figures stay
// empty instead of reading as zero.
const figures: Figure[] = [
    {
        label: 'Visits',
        icon: Footprints,
        value: (t) => t.visits.count,
        format: number,
        detail: (t) => 'from ' + number(t.visitors) + ' visitors',
    },
    {
        label: 'Bounce rate',
        icon: LogOut,
        value: (t) => ratio(t.visits.bounced, t.visits.landed),
        format: (value) => percent(value),
        detail: (t) => number(t.visits.bounced) + ' of ' + number(t.visits.landed) + ' visits',
        inverse: true,
        points: true,
    },
    {
        label: 'Pages',
        icon: Files,
        value: (t) => ratio(t.visits.pageViews, t.visits.landed),
        format: (value) => value.toFixed(1),
        detail: () => 'per visit',
    },
    {
        label: 'Engaged',
        icon: Timer,
        value: (t) => (t.visits.engagedMillis > 0 ? ratio(t.visits.engagedMillis / 1000, t.visits.count) : null),
        format: duration,
        detail: () => 'time per visit',
    },
];

export default function VisitsPanel({ pulse, compare }: { pulse: Pulse; compare: boolean }) {
    const { current, previous } = pulse;
    if (current.visits.count === 0) {
        return (
            <Panel title="Visits">
                <PanelMessage>No visits began in this period.</PanelMessage>
            </Panel>
        );
    }

    return (
        <Panel title="Visits">
            <Stats
                items={figures.map(({ label, icon, value, format, detail, inverse, points }) => {
                    const now = value(current);
                    const before = value(previous);
                    return {
                        label,
                        icon,
                        value: now === null ? '–' : format(now),
                        delta: compare && now !== null && before !== null && (
                            <Delta current={now} previous={before} inverse={inverse} points={points} />
                        ),
                        detail: now === null ? undefined : detail(current),
                    };
                })}
            />
        </Panel>
    );
}
