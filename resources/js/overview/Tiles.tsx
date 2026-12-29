import Spark from '@/charts/Spark';
import type { Name, Overview } from './overview';
import { figuresOf, linesOf, ruleOf } from './overview';
import type { Metric, PulseKey } from './pulse';
import Change from './Change';

/**
 * The six figures, each beside every earlier stretch and above its own small curve. Choosing one opens it in the
 * trend, where the board shows it.
 */
export default function Tiles({
    overview,
    names,
    chosen,
    choose,
}: {
    overview: Overview;
    names: Name[];
    chosen?: PulseKey;
    choose?: (key: PulseKey) => void;
}) {
    const { current, against } = overview;
    return (
        <section className="tiles" aria-label="Shop performance">
            {figuresOf(overview).map((metric) => {
                const { key, label, of, brief, points } = metric;
                const now = of(current.totals);
                const ratio = key === 'conversion' || key === 'aov';
                const { now: line, earlier } = ratio ? ratioLines(overview, metric) : linesOf(overview, metric, false);
                const content = (
                    <span className="tile-body">
                        <span className="tile-figure">
                            <span className="tile-name">{label}</span>
                            <strong>{now === null ? '–' : brief(now)}</strong>
                        </span>
                        {against.length > 0 && (
                            <span className="tile-against">
                                {against.map(({ totals }, i) => {
                                    const then = of(totals);
                                    return (
                                        <span key={names[i].name}>
                                            <span>
                                                {i === 0 && <i className="line-key" data-line="1" />}
                                                {names[i].short}
                                            </span>
                                            <span>{then === null ? '–' : brief(then)}</span>
                                            <Change
                                                now={now}
                                                then={then}
                                                rule={ruleOf(metric, current.totals, totals, names[i].slack)}
                                                digits={points ? 2 : 1}
                                                name={names[i].name}
                                            />
                                        </span>
                                    );
                                })}
                            </span>
                        )}
                        <Spark now={line} then={earlier[0]} ratio={ratio} />
                    </span>
                );
                return choose ? (
                    <button key={key} className="panel tile" aria-pressed={key === chosen} onClick={() => choose(key)}>
                        {content}
                    </button>
                ) : (
                    <div key={key} className="panel tile">
                        {content}
                    </div>
                );
            })}
        </section>
    );
}

/** A rate or an average by the hour is mostly chance: over a day it is drawn so far, from its first ten orders on. */
function ratioLines(overview: Overview, metric: Metric) {
    const { now, earlier, counts } = linesOf(overview, metric, overview.hourly, 24);
    if (!overview.hourly) return { now, earlier };
    const founded = (values: (number | null)[], line: number) =>
        values.map((value, i) => ((counts[line][i]?.orders ?? 0) < 10 ? null : value));
    return { now: founded(now, 0), earlier: earlier.map((values, i) => founded(values, i + 1)) };
}
