export type Rule = {
    /** A rise is bad news, e.g. returns or sold-out views. */
    inverse?: boolean;
    /** Compare ratios in percentage points instead of relative change. */
    points?: boolean;
    /** Whole things such as orders: below a few dozen, the change is told in pieces. */
    pieces?: boolean;
    /** Show the direction without judging it, for metrics whose good direction Spur cannot know. */
    neutral?: boolean;
    /**
     * How many cases stand behind the figure, such as the orders of an amount: those of the earlier stretch, or for a
     * rate the fewer of both sides. The fewer they are, the larger a change has to be before it is more than chance.
     */
    cases?: number;
    /** Writes a difference where a percentage has no meaning, as when a loss turns into a gain. */
    write?: (difference: number) => string;
    /** Relative change that still counts as normal noise and stays uncoloured, e.g. 0.2 for ±20%. */
    tolerance?: number;
    /** For lists: from ten percent on the decimals only cost the names beside them their room. */
    dense?: boolean;
};

export type Change = {
    direction: 'up' | 'down' | 'unchanged';
    text: string;
    tone: 'positive' | 'negative' | 'neutral';
};

/** Fewer orders than this prove nothing, whatever the percentage says. */
export const enough = 30;

/** Relative changes smaller than this are an ordinary day. */
const ordinary = 0.02;

/** What chance alone rarely moves a figure by: two standard errors of the difference. */
const chance = (cases: number) => 2 * Math.sqrt(2 / cases);

/** How many cases a rate rests on: the earlier ones, or those to expect today at the same rate if that is fewer. */
export const casesOf = (part: number, whole: number, wholeNow: number) =>
    whole ? part * Math.min(1, wholeNow / whole) : 0;

const count = new Intl.NumberFormat('en-US');

/**
 * How a figure moved. Colour is for changes worth acting on: a small one, or one that chance explains just as well,
 * stays grey. Null where there is nothing to compare with.
 */
export function changeOf(current: number, previous: number, rule: Rule = {}, digits = 1): Change | null {
    const { inverse, points, pieces, neutral, cases, write, tolerance = 0, dense } = rule;
    const difference = current - previous;
    if (pieces && Math.max(current, previous) < enough) {
        const more = Math.round(current) - Math.round(previous);
        return { direction: directionOf(more), text: count.format(Math.abs(more)), tone: 'neutral' };
    }
    if (!previous && !points) return null;
    // From a loss to a gain there is no percentage, only an amount.
    const crossed = !points && Math.min(current, previous) < 0;
    if (crossed && !write) return null;

    const size = Math.abs(points ? difference : difference / previous) * 100;
    const relative = Math.abs(difference) / Math.max(Math.abs(previous), previous < 0 ? Math.abs(current) : 0);
    const amount = size.toFixed(dense && !points && size >= 9.95 ? 0 : digits);
    let text = amount + (points ? ' pts' : '%');
    if (crossed) text = write!(Math.abs(difference));
    // Past ten times over, a percentage is a number nobody can picture.
    else if (!points && size >= 1000) text = Math.round(current / previous) + '×';

    const direction = directionOf(Number(amount) === 0 ? 0 : difference);
    const quiet =
        neutral ||
        direction === 'unchanged' ||
        (cases !== undefined && cases < enough) ||
        relative < Math.max(ordinary, tolerance + (cases ? chance(cases) : 0)) ||
        (points && size < 0.1);
    return { direction, text, tone: quiet ? 'neutral' : (direction === 'up') !== !!inverse ? 'positive' : 'negative' };
}

const directionOf = (change: number) => (change > 0 ? 'up' : change < 0 ? 'down' : 'unchanged');
