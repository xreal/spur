// The shape of a figure beside it, against the nearest earlier stretch. It repeats what the trend tells in full, has
// neither axis nor tooltip and stands on a screen six times over, so it is a plain drawing instead of a chart.
// An amount stands on zero; a ratio shows the range it moves in and is not filled.
export default function Spark({ now, then, ratio }: { now: Values; then?: Values; ratio?: boolean }) {
    const known = [...now, ...(then ?? [])].filter((v) => v !== null);
    const zero = ratio ? [] : [0];
    const top = Math.max(...known, ...zero);
    const low = Math.min(...known, ...zero);
    const last = now.findLastIndex((v) => v !== null);
    if (!known.length) return null;

    const steps = Math.max(now.length, then?.length ?? 0) - 1 || 1;
    const y = (v: number) => (height - 2 - ((v - low) / (top - low || 1)) * (height - 5)).toFixed(1);
    const path = (values: Values) =>
        values.reduce((d, v, i) => {
            if (v === null) return d;
            const pen = i > 0 && values[i - 1] !== null ? 'L' : 'M';
            // A value between two gaps becomes a dot: a stroke of no length with round ends.
            const alone = pen === 'M' && (values[i + 1] ?? null) === null ? 'h0' : '';
            return d + pen + ((i * width) / steps).toFixed(1) + ' ' + y(v) + alone;
        }, '');
    const first = now.findIndex((v) => v !== null);
    const whole = !ratio && first >= 0 && !now.slice(first, last + 1).includes(null);
    // Down to the edge of the tile, unless refunds pull the line below zero.
    const ground = low < 0 ? y(0) : height;
    const x = (i: number) => ((i * width) / steps).toFixed(1);

    return (
        <svg className="spark" viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none" aria-hidden>
            {whole && <path className="spark-area" d={`${path(now)}L${x(last)} ${ground}L${x(first)} ${ground}Z`} />}
            {then && <path className="spark-then" d={path(then)} />}
            <path className="spark-now" d={path(now)} />
        </svg>
    );
}

type Values = (number | null)[];

const width = 360;
const height = 34;
