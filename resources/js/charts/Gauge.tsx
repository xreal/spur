import type { ReactNode } from 'react';

export type Tone = 'positive' | 'warning' | 'negative';

const ticks = Array.from({ length: 36 }, (_, i) => -135 + (270 * i) / 35);

// A ring of ticks open at the bottom: the lit share is the value, the tone is its verdict; without a verdict it
// stays grey. Screen readers get one sentence through the label instead of the drawing.
export default function Gauge({
    value,
    tone,
    label,
    children,
}: {
    value: number;
    tone?: Tone;
    label: string;
    children: ReactNode;
}) {
    const lit = Math.round(Math.min(1, Math.max(0, value)) * ticks.length);
    return (
        <div className="gauge" data-tone={tone} role="img" aria-label={label}>
            <svg viewBox="0 0 100 100" aria-hidden>
                {ticks.map((angle, i) => (
                    <line
                        key={angle}
                        x1="50"
                        y1="5"
                        x2="50"
                        y2="14"
                        transform={`rotate(${angle} 50 50)`}
                        data-lit={i < lit}
                    />
                ))}
            </svg>
            <span className="gauge-value">{children}</span>
        </div>
    );
}
