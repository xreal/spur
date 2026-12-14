import { Tabs } from '@base-ui/react/tabs';
import type { ReactNode } from 'react';

type Props = {
    title: string;
    aside?: ReactNode;
    className?: string;
    children: ReactNode;
};

// One contour per analysis: a quiet header with the title left and its actions right, then the data.
export default function Panel({ title, aside, className = '', children }: Props) {
    return (
        <section className={'panel ' + className} aria-label={title}>
            <header className="panel-head">
                <h2>{title}</h2>
                {aside}
            </header>
            {children}
        </section>
    );
}

// One calm line in place of the data: there is none yet, it is on its way, or why it is missing.
export function PanelMessage({ children }: { children: ReactNode }) {
    return <p className="panel-message">{children}</p>;
}

type Tab = { value: string; label: string; content: ReactNode };

// Related breakdowns share one card; switching a tab swaps the table, never the card's size class. A screen that
// keeps the tab in its URL passes value and choose; a teaser leaves both out and starts on the first tab.
export function TabbedPanel({
    label,
    tabs,
    className = '',
    value,
    choose,
}: {
    label: string;
    tabs: Tab[];
    className?: string;
    value?: string;
    choose?: (value: string) => void;
}) {
    const controlled = value === undefined ? { defaultValue: tabs[0].value } : { value };
    return (
        <Tabs.Root
            className={'panel ' + className}
            {...controlled}
            onValueChange={choose && ((next) => choose(String(next)))}
            render={<section aria-label={label} />}
        >
            <Tabs.List className="panel-head tabs" aria-label={label}>
                {tabs.map((tab) => (
                    <Tabs.Tab key={tab.value} value={tab.value} className="tab">
                        {tab.label}
                    </Tabs.Tab>
                ))}
                <Tabs.Indicator className="tab-indicator" />
            </Tabs.List>
            {tabs.map((tab) => (
                <Tabs.Panel key={tab.value} value={tab.value} className="tab-panel">
                    {tab.content}
                </Tabs.Panel>
            ))}
        </Tabs.Root>
    );
}
