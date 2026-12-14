import { ChevronDown, CircleCheck, Funnel as FunnelIcon, LogIn } from 'lucide-react';
import { useState } from 'react';
import Funnel, { type Step } from '@/charts/Funnel';
import Delta from '@/components/Delta';
import Options from '@/components/Options';
import Panel, { PanelMessage } from '@/components/Panel';
import Stats from '@/components/Stats';
import { number, percent } from '@/lib/format';
import { More } from './panels';

export type FunnelData = { key: string; label: string; steps: Step[] };

// The figures above the columns answer the first question (did more people finish?), the columns the second (where did they leave?).
// A teaser of a single funnel links to the screen that breaks it down.
export default function Funnels({
    funnels,
    compare,
    more,
}: {
    funnels: FunnelData[];
    compare: boolean;
    more?: { href: string; label: string };
}) {
    const [key, setKey] = useState<string>(funnels[0].key);
    const funnel = funnels.find((f) => f.key === key) ?? funnels[0];
    const first = funnel.steps[0];
    const last = funnel.steps[funnel.steps.length - 1];
    const rate = last.value / (first.value || 1);
    const before = last.previous / (first.previous || 1);
    const previously = (value: number) => compare && number(value) + ' in the period before';
    const title = funnels.length > 1 ? 'Funnels' : funnel.label;

    if (first.value === 0) {
        return (
            <Panel title={title} className="funnels" aside={more && <More href={more.href}>{more.label}</More>}>
                <PanelMessage>Nobody entered the {funnel.label.toLowerCase()} in this period.</PanelMessage>
            </Panel>
        );
    }

    return (
        <Panel
            title={title}
            className="funnels"
            aside={
                funnels.length > 1 ? (
                    <Options
                        label={'Funnel: ' + funnel.label}
                        caption="Funnel"
                        value={funnel.key}
                        items={funnels.map((f) => ({ value: f.key, label: f.label }))}
                        onChange={setKey}
                    >
                        {funnel.label}
                        <ChevronDown />
                    </Options>
                ) : (
                    more && <More href={more.href}>{more.label}</More>
                )
            }
        >
            <Stats
                items={[
                    {
                        label: 'Conversion',
                        icon: FunnelIcon,
                        value: percent(rate),
                        // Without anybody entering before, there is no rate to compare with.
                        delta: compare && first.previous > 0 && <Delta current={rate} previous={before} points />,
                        detail: number(last.value) + ' of ' + number(first.value) + ' completed',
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
            <Funnel steps={funnel.steps} compare={compare} />
        </Panel>
    );
}
