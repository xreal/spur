import Delta from '@/components/Delta';
import type { Rule } from '@/lib/change';

/**
 * How a figure changed since an earlier stretch, in a place that is always there: a dash where that stretch has
 * nothing to compare with, and "new" where it had none of it yet.
 */
export default function Change({
    now,
    then,
    rule,
    digits,
    name,
}: {
    now: number | null;
    then: number | null | undefined;
    rule?: Rule;
    digits?: number;
    /** What the earlier stretch is called. */
    name: string;
}) {
    if (now === null || then === null || then === undefined) return <span className="delta">–</span>;
    if (then === 0 && !rule?.points) return <span className="delta">{now === 0 ? '–' : 'new'}</span>;
    return <Delta current={now} previous={then} baseline={name} digits={digits} {...rule} />;
}
