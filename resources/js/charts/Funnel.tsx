import type { CSSProperties } from 'react';
import { compact, duration, number, percent } from '@/lib/format';

export type Step = { label: string; value: number; previous: number; seconds?: number };

const figure = (value: number) => (value >= 10_000 ? compact(value) : number(value));

// Each column keeps its share of the first step, so the loss between two steps reads as a drop in height. A step
// counted on its own may outgrow the one before, such as carts filled from a list without a product view.
// The steepest loss is the leak worth naming; narrow cards turn the columns into rows (see charts.css).
export default function Funnel({ steps, compare }: { steps: Step[]; compare: boolean }) {
    const first = steps[0].value || 1;
    const losses = steps.map((step, i) => (i ? 1 - step.value / (steps[i - 1].value || 1) : 0));
    const leak = losses.indexOf(Math.max(...losses));
    return (
        <>
            <ol className="funnel">
                {steps.map((step, i) => {
                    const share = step.value / first;
                    const before = steps[0].previous ? step.previous / steps[0].previous : null;
                    return (
                        <li key={step.label} style={{ '--share': share * 100 + '%' } as CSSProperties}>
                            {i > 0 && (
                                <p className="funnel-drop" data-leak={i === leak}>
                                    <strong>
                                        {losses[i] < 0 ? (
                                            <>
                                                <span className="sr-only">Grew: </span>+{percent(-losses[i], 0)}
                                            </>
                                        ) : (
                                            <>
                                                <span className="sr-only">Dropped off: </span>−{percent(losses[i], 0)}
                                            </>
                                        )}
                                    </strong>
                                    {step.seconds !== undefined && (
                                        <small>
                                            <span className="sr-only">Median time from the previous step: </span>
                                            {duration(step.seconds)}
                                        </small>
                                    )}
                                </p>
                            )}
                            <p className="funnel-step">
                                <span>{i + 1}</span> {step.label}
                            </p>
                            <p className="funnel-figure">
                                <strong>{figure(step.value)}</strong>
                                <span>{percent(share)}</span>
                            </p>
                            <div className="funnel-column" aria-hidden>
                                <span />
                                {compare && i > 0 && before !== null && (
                                    <i
                                        style={{ '--before': before * 100 + '%' } as CSSProperties}
                                        title={'Previous period: ' + percent(before)}
                                    />
                                )}
                            </div>
                        </li>
                    );
                })}
            </ol>
            {compare && (
                <p className="funnel-legend" aria-hidden>
                    <i /> Previous period
                </p>
            )}
        </>
    );
}
