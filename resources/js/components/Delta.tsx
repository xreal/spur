import { ArrowDownRight, ArrowUpRight } from 'lucide-react';

type Props = {
    current: number;
    previous: number;
    /** A rise is bad news, e.g. refunds or out-of-stock views. */
    inverse?: boolean;
    /** Compare ratios in percentage points instead of relative change. */
    points?: boolean;
    /** What the change is measured against, for screen readers. */
    baseline?: string;
    /** Relative change that still counts as normal noise and stays uncoloured, e.g. 0.2 for ±20%. */
    tolerance?: number;
    /** Show the direction without judging it, for metrics whose good direction Spur cannot know. */
    neutral?: boolean;
};

// The arrow tells the direction, the colour tells whether that direction is good.
export default function Delta({
    current,
    previous,
    inverse = false,
    points = false,
    baseline = 'previous period',
    tolerance = 0,
    neutral = false,
}: Props) {
    if (!previous && !points) return null;
    const change = points ? (current - previous) * 100 : (current / previous - 1) * 100;
    const rounded = Math.round(change * 10) / 10;
    const tone =
        neutral || Math.abs(rounded) <= tolerance * 100 ? 'neutral' : rounded > 0 !== inverse ? 'positive' : 'negative';
    const text = Math.abs(rounded).toFixed(1) + (points ? ' pts' : '%');
    return (
        <span
            className="delta"
            data-tone={tone}
            aria-label={(rounded > 0 ? 'up ' : rounded < 0 ? 'down ' : 'unchanged ') + text + ' vs ' + baseline}
        >
            {rounded > 0 ? <ArrowUpRight /> : rounded < 0 ? <ArrowDownRight /> : null}
            {rounded > 0 ? '+' : rounded < 0 ? '−' : ''}
            {text}
        </span>
    );
}
