import { lazy, Suspense, useMemo, useState } from 'react';
import Panel from '@/components/Panel';
import { changeOf, enough } from '@/lib/change';
import { moneyIn, number, percent } from '@/lib/format';
import { dated } from '@/lib/period';
import Segmented from '@/components/Segmented';
import type { Totals } from './pulse';
import {
    endOf,
    figuresOf,
    linesOf,
    periodOf,
    reasonsFor,
    ruleOf,
    signed,
    type Name,
    type Overview,
    type Reason,
} from './overview';
import type { Metric, PulseKey } from './pulse';
import Change from './Change';

const Lines = lazy(() => import('@/charts/Lines'));

type Counting = 'total' | 'each';

const list = new Intl.ListFormat('en', { type: 'conjunction' });

/** One figure over the period against every earlier stretch, and what made the difference. */
export default function TrendPanel({
    overview,
    metric: key,
    name,
    names,
    height,
}: {
    overview: Overview;
    metric: PulseKey;
    /** What the period is called. */
    name: Name;
    names: Name[];
    height: number;
}) {
    const { hourly, running, current, against } = overview;
    const [picked, setPicked] = useState<Counting>();
    // A running day is a race against the others, which only sums can tell; longer periods show their rhythm first.
    const counting = picked ?? (hourly ? 'total' : 'each');
    const metric = useMemo(() => figuresOf(overview).find((m) => m.key === key)!, [overview, key]);
    const lines = useMemo(() => linesOf(overview, metric, counting === 'total'), [overview, metric, counting]);
    const series = useMemo(
        () => [
            { name: name.name, values: lines.now },
            ...lines.earlier.map((values, i) => ({ name: names[i].name, values })),
        ],
        [lines, name, names],
    );
    const { of, format, axis, points, label } = metric;
    const now = of(current.totals);
    const ratio = key === 'conversion' || key === 'aov';
    const racing = hourly && running !== null && counting === 'total';
    const explained = against.length > 0 && key !== 'visitors';
    const ends = racing ? against.map((stretch) => endOf(metric, stretch)) : [];

    // "Last year reached" would be heard as the whole of it.
    const pastDay = (i: number) =>
        ['month', 'year'].includes(against[i].comparison) ? dated(periodOf(against[i].period)) : names[i].name;

    return (
        <Panel
            title={label}
            id="trend"
            aside={
                <Segmented
                    label="Counting"
                    options={[
                        { value: 'total', label: ratio ? 'So far' : 'Running total' },
                        { value: 'each', label: hourly ? 'Per hour' : 'Per day' },
                    ]}
                    value={counting}
                    onChange={setPicked}
                />
            }
        >
            <ul className="line-keys">
                <li>
                    <i className="line-key" data-line="0" />
                    {name.name}
                    <b>{now === null ? '–' : format(now)}</b>
                </li>
                {against.map(({ totals }, i) => {
                    const then = of(totals);
                    return (
                        <li key={names[i].name}>
                            <i className="line-key" data-line={i + 1} />
                            {names[i].name}
                            <b>{then === null ? '–' : format(then)}</b>
                            {now !== null && then !== null && <span>{signed(metric, now - then)}</span>}
                        </li>
                    );
                })}
            </ul>
            <div className="trend">
                <Suspense fallback={<div style={{ height }} role="status" aria-label="Loading trend" />}>
                    <Lines
                        lines={series}
                        ticks={lines.ticks}
                        headings={lines.headings}
                        label={`${label} ${hourly ? 'by hour' : 'by day'}`}
                        axis={axis}
                        format={format}
                        // It takes the room of the sentence below a running day, and of the reasons where none are told.
                        height={height + (racing && ends.length ? 0 : 26) + (explained ? 0 : 120)}
                        filled={!ratio}
                        open={running !== null && (hourly || counting === 'total')}
                        change={(now, then, index, line) => (
                            <Change
                                now={now}
                                then={then}
                                name={names[line - 1].name}
                                digits={points ? 2 : 1}
                                rule={ruleOf(
                                    metric,
                                    lines.counts[0][index]!,
                                    lines.counts[line][index]!,
                                    index === running?.until ? names[line - 1].slack : 0,
                                )}
                            />
                        )}
                    />
                </Suspense>
                {running && !hourly && counting === 'each' && (
                    <p className="panel-note">Today joins the lines once it is over.</p>
                )}
                {ends.length > 0 && ends.every((end) => end !== null) && (
                    <p className="panel-note">
                        {pastDay(0)}{' '}
                        {list.format(
                            ends.map(
                                (end, i) =>
                                    (i ? pastDay(i).replace(/^L/, 'l') + ' ' : '') +
                                    (ratio ? 'ended at ' : 'reached ') +
                                    format(end!),
                            ),
                        )}{' '}
                        by midnight.
                    </p>
                )}
            </div>
            {explained && (
                <Reasons
                    metric={metric}
                    currency={overview.currency}
                    metrics={figuresOf(overview)}
                    now={current.totals}
                    against={against}
                    names={names}
                />
            )}
        </Panel>
    );
}

/** Brings the trend into view on a phone, where it stands below the figures, and the keyboard along with it. */
export function showTrend() {
    const trend = document.getElementById('trend');
    const heading = trend?.querySelector('h2');
    trend?.scrollIntoView({ block: 'start' });
    heading?.setAttribute('tabindex', '-1');
    heading?.focus({ preventScroll: true });
}

/** What made the difference to one earlier stretch: the parts of the figure, adding up to the whole change. */
function Reasons({
    metric,
    metrics,
    now,
    against,
    names,
    currency,
}: {
    metric: Metric;
    currency: string;
    metrics: Metric[];
    now: Totals;
    against: { totals: Totals }[];
    names: Name[];
}) {
    const [picked, setPicked] = useState(0);
    const index = Math.min(picked, against.length - 1);
    const then = against[index].totals;
    const reasons = reasonsFor(metric.key, metrics, now, then, names[index].slack);
    const most = Math.max(0, ...(reasons ?? []).map((r) => Math.abs(r.share)));
    // One rounding for all parts: a small one with cents would look like the most exact.
    const amounts = (metric.key === 'revenue' || metric.key === 'refunds') && most >= 1000_00;
    const written = amounts
        ? { ...metric, format: moneyIn(currency).wholeMoney }
        : metric.key === 'orders'
          ? { ...metric, format: (share: number) => number(Math.round(share)) }
          : metric;
    return (
        <section className="reasons" aria-label={'What moved ' + metric.label.toLowerCase()}>
            <header>
                <h3>What moved it</h3>
                {names.length > 1 ? (
                    <Segmented
                        label="Compared with"
                        options={names.map(({ name, short }, i) => ({
                            value: String(i),
                            label: short,
                            name: 'Compared with ' + name,
                        }))}
                        value={String(index)}
                        onChange={(value) => setPicked(Number(value))}
                    />
                ) : (
                    <span className="panel-note">vs. {names[index].inText}</span>
                )}
            </header>
            {reasons ? (
                <ul data-count={reasons.length}>
                    {reasons.map((reason) => (
                        <Part key={reason.label} reason={reason} metric={written} most={most || 1} />
                    ))}
                </ul>
            ) : (
                <p className="panel-note">
                    {Math.min(now.orders, then.orders) < enough
                        ? `Too few orders to tell: it takes ${enough} on both sides.`
                        : 'Cannot be told: one of the two sides is missing a part of this figure.'}
                </p>
            )}
        </section>
    );
}

function Part({ reason, metric, most }: { reason: Reason; metric: Metric; most: number }) {
    const { label, now, before, format, share, rest, rate, rule } = reason;
    // Each part is judged as it is in its own tile; one that hardly weighs in says nothing either way.
    const quiet = (changeOf(now, before, rule)?.tone ?? 'neutral') === 'neutral' || Math.abs(share) < most * 0.05;
    const good = share > 0 !== !!metric.inverse;
    const same = rate && format(now) === format(before);
    const write = (value: number) => (same ? percent(value, 3) : format(value));
    return (
        <li data-tone={quiet ? undefined : good ? 'positive' : 'negative'}>
            <span>{label}</span>
            <strong>{signed(metric, share)}</strong>
            <span className="share" data-falls={share < 0 || undefined}>
                <i style={{ inlineSize: (50 * Math.abs(share)) / most + '%' }} />
            </span>
            <small>{rest ? 'Visitors against visits' : `${write(before)} → ${write(now)}`}</small>
        </li>
    );
}
