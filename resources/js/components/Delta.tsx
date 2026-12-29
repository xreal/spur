import { ArrowDownRight, ArrowUpRight } from 'lucide-react';
import { changeOf, type Rule } from '@/lib/change';

type Props = Rule & {
    current: number;
    previous: number;
    /** What the change is measured against, for screen readers. */
    baseline?: string;
    digits?: number;
};

// The arrow tells the direction, the colour tells whether that direction is good.
export default function Delta({ current, previous, baseline = 'previous period', digits, ...rule }: Props) {
    const change = changeOf(current, previous, rule, digits);
    if (!change) return null;
    const { direction, text, tone } = change;
    return (
        <span className="delta" data-tone={tone}>
            {direction === 'up' ? <ArrowUpRight aria-hidden /> : direction === 'down' && <ArrowDownRight aria-hidden />}
            <span className="sr-only">{direction} </span>
            {text}
            <span className="sr-only"> vs {baseline}</span>
        </span>
    );
}
