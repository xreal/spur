import { Files, Footprints, LogOut, Timer } from 'lucide-react';
import Panel, { PanelMessage } from '@/components/Panel';
import Stats, { type Stat } from '@/components/Stats';
import { casesOf } from '@/lib/change';
import { duration, number, percent } from '@/lib/format';
import Change from './Change';
import type { Name, Overview } from './overview';
import { ratio, type Totals } from './pulse';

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

/** What a figure rests on: the visits, the fewer of both sides for an average, or those that bounced. */
function casesBehind({ visits: then }: Totals, label: string, { visits: now }: Totals) {
    if (label === 'Visits') return then.count;
    if (label === 'Bounce rate') return casesOf(then.bounced, then.landed, now.landed);
    return Math.min(now.count, then.count);
}

export default function VisitsPanel({ overview, names }: { overview: Overview; names: Name[] }) {
    const current = overview.current.totals;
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
                    return {
                        label,
                        icon,
                        value: now === null ? '–' : format(now),
                        delta: now !== null && names.length > 0 && (
                            <ul className="stat-against">
                                {names.map(({ name, short, slack }, i) => {
                                    const then = overview.against[i]?.totals;
                                    return (
                                        <li key={name}>
                                            <span>{short}</span>
                                            <Change
                                                now={now}
                                                then={then && value(then)}
                                                rule={{
                                                    inverse,
                                                    points,
                                                    pieces: label === 'Visits',
                                                    cases: then && casesBehind(then, label, current),
                                                    tolerance: label === 'Visits' ? slack : 0,
                                                }}
                                                name={name}
                                            />
                                        </li>
                                    );
                                })}
                            </ul>
                        ),
                        detail: now === null ? undefined : detail(current),
                    };
                })}
            />
        </Panel>
    );
}
