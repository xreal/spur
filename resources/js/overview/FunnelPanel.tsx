import { CircleCheck, Funnel as FunnelIcon, LogIn } from 'lucide-react';
import Funnel, { type Step } from '@/charts/Funnel';
import Delta from '@/components/Delta';
import Panel, { PanelMessage } from '@/components/Panel';
import Stats from '@/components/Stats';
import { number, percent } from '@/lib/format';
import { More } from './panels';

// The figures above the columns answer the first question (did more people finish?), the columns the second (where
// did they leave?). A teaser links to the screen that breaks its funnel down.
export default function FunnelPanel({
    title,
    steps,
    compare,
    more,
}: {
    title: string;
    steps: Step[];
    compare: boolean;
    more?: { href: string; label: string };
}) {
    const first = steps[0];
    const last = steps[steps.length - 1];
    const aside = more && <More href={more.href}>{more.label}</More>;

    if (first.value === 0) {
        return (
            <Panel title={title} aside={aside}>
                <PanelMessage>Nobody entered the {title.toLowerCase()} in this period.</PanelMessage>
            </Panel>
        );
    }

    const rate = last.value / first.value;
    const before = last.previous / (first.previous || 1);
    const previously = (value: number) => compare && value > 0 && 'previously ' + number(value);
    return (
        <Panel title={title} aside={aside}>
            <Stats
                items={[
                    {
                        label: 'Conversion',
                        icon: FunnelIcon,
                        value: percent(rate),
                        // Without anybody entering before, there is no rate to compare with.
                        delta: compare && first.previous > 0 && <Delta current={rate} previous={before} points />,
                        detail: compare && first.previous > 0 && 'previously ' + percent(before),
                    },
                    {
                        label: 'Entered',
                        icon: LogIn,
                        value: number(first.value),
                        delta: compare && <Delta current={first.value} previous={first.previous} />,
                        detail: previously(first.previous),
                    },
                    {
                        label: 'Completed',
                        icon: CircleCheck,
                        value: number(last.value),
                        delta: compare && <Delta current={last.value} previous={last.previous} />,
                        detail: previously(last.previous),
                    },
                ]}
            />
            <Funnel steps={steps} compare={compare} />
        </Panel>
    );
}
