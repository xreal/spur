import { Deferred } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { PanelMessage } from '@/components/Panel';
import Retry from '@/components/Retry';

/** Each panel family loads on its own: a placeholder of its final size first, a retry if its read failed. */
export default function Loads({
    prop,
    title,
    height,
    children,
}: {
    prop: string;
    title: string;
    height: number;
    children: ReactNode;
}) {
    const placeholder = (message: ReactNode) => (
        <section className="panel" aria-label={title} style={{ minHeight: height }}>
            <PanelMessage>{message}</PanelMessage>
        </section>
    );
    return (
        <Deferred
            data={prop}
            fallback={() => placeholder(<span role="status">Loading {title.toLowerCase()}…</span>)}
            rescue={({ reloading }) =>
                placeholder(
                    <>
                        <span role="alert">{title} could not be loaded.</span>
                        <Retry prop={prop} busy={reloading} />
                    </>,
                )
            }
        >
            {children}
        </Deferred>
    );
}

/** The body of a panel that loads on its own: its message waits in place of the list, never a card. */
export function Pending({ prop, ready, children }: { prop: string; ready: boolean; children: ReactNode }) {
    const waiting = (
        <PanelMessage>
            <span role="status">Loading…</span>
        </PanelMessage>
    );
    return (
        <Deferred
            data={prop}
            fallback={waiting}
            rescue={({ reloading }) => (
                <PanelMessage>
                    <span role="alert">Could not be loaded.</span>
                    <Retry prop={prop} busy={reloading} />
                </PanelMessage>
            )}
        >
            {ready ? children : waiting}
        </Deferred>
    );
}
