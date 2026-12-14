import { number, percent } from '@/lib/format';
import { swatch } from './palette';

export type Segment = { key: string; label: string; value: number; detail: string };

// One whole split into a few parts: a thin bar for the proportion, the rows carry names and figures.
export default function SegmentedBar({ segments, label }: { segments: Segment[]; label: string }) {
    const total = segments.reduce((sum, s) => sum + s.value, 0) || 1;
    return (
        <div className="segmented-bar">
            <div
                className="segments"
                role="img"
                aria-label={label + ': ' + segments.map((s) => s.label + ' ' + percent(s.value / total, 0)).join(', ')}
            >
                {segments.map((s, i) => (
                    <span key={s.key} style={{ flexGrow: s.value, background: swatch(i) }} />
                ))}
            </div>
            <ul>
                {segments.map((s, i) => (
                    <li key={s.key}>
                        <i style={{ background: swatch(i) }} />
                        <span>{s.label}</span>
                        <small>{s.detail}</small>
                        <strong>{number(s.value)}</strong>
                        <span className="share">{percent(s.value / total, 0)}</span>
                    </li>
                ))}
            </ul>
        </div>
    );
}
