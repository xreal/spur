import { Deferred, router } from '@inertiajs/react';
import { RotateCw } from 'lucide-react';
import type { ReactNode } from 'react';
import { PanelMessage } from '@/components/Panel';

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
                        <button
                            className="control"
                            disabled={reloading}
                            onClick={() => router.reload({ only: [prop] })}
                        >
                            <RotateCw />
                            Try again
                        </button>
                    </>,
                )
            }
        >
            {children}
        </Deferred>
    );
}

/** A part of a panel that loads on its own, such as a tab: its message waits in place of the list, never a card. */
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
                    <button
                        className="inline-action"
                        disabled={reloading}
                        onClick={() => router.reload({ only: [prop] })}
                    >
                        Try again
                    </button>
                </PanelMessage>
            )}
        >
            {ready ? children : waiting}
        </Deferred>
    );
}
