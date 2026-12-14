import type { ReactNode } from 'react';
import {
    samples,
    type PageVitals,
    type Rating,
    type Reading,
    type SpeedBucket,
    type VitalKey,
    type Vitals as VitalsReading,
} from '@/admin/health';
import BarList from '@/charts/BarList';
import Gauge, { type Tone } from '@/charts/Gauge';
import Panel from '@/components/Panel';
import { number, percent } from '@/lib/format';

const seconds = (ms: number) => (ms / 1000).toFixed(1) + ' s';
const millis = (ms: number) => Math.round(ms) + ' ms';
const list = new Intl.ListFormat('en', { type: 'conjunction' });

export const vitalNames: Record<
    VitalKey,
    { name: string; label: string; core: boolean; format: (value: number) => string }
> = {
    lcp: { name: 'LCP', label: 'Largest paint', core: true, format: seconds },
    inp: { name: 'INP', label: 'Interaction', core: true, format: millis },
    cls: { name: 'CLS', label: 'Layout shift', core: true, format: (value) => value.toFixed(2) },
    ttfb: { name: 'TTFB', label: 'Server response', core: false, format: millis },
};
const keys: VitalKey[] = ['lcp', 'inp', 'cls', 'ttfb'];

export const tones: Record<Exclude<Rating, ''>, Tone> = {
    good: 'positive',
    needs_improvement: 'warning',
    poor: 'negative',
};
const verdicts: Record<Tone, string> = { positive: 'good', warning: 'needs improvement', negative: 'poor' };

// Google's lines for one page's LCP, the same the server rates with.
const lcpTone = (ms: number): Tone => (ms <= 2500 ? 'positive' : ms <= 4000 ? 'warning' : 'negative');

/** Google's assessment: every measured core vital good at the 75th percentile. Names the ones that hold it back. */
export function Assessment({ vitals }: { vitals: VitalsReading }) {
    if (!vitals.assessment) return <span className="status">Not measured yet</span>;
    if (vitals.assessment === 'passed')
        return (
            <span className="status" data-tone="positive">
                Core Web Vitals passed
            </span>
        );
    const failing = keys.filter((key) => vitalNames[key].core && vitals[key].rating && vitals[key].rating !== 'good');
    const poor = failing.some((key) => vitals[key].rating === 'poor');
    return (
        <span className="status" data-tone={poor ? 'negative' : 'warning'}>
            {list.format(failing.map((key) => vitalNames[key].name))} {failing.length > 1 ? 'need' : 'needs'} work
        </span>
    );
}

/** A part of the vitals panel; also the frame a screen fills while the part loads. */
export function VitalsSection({ id, title, children }: { id: string; title: string; children: ReactNode }) {
    return (
        <section aria-labelledby={id}>
            <h3 id={id}>{title}</h3>
            {children}
        </section>
    );
}

export function GoodLoads({ vitals }: { vitals: VitalsReading }) {
    return (
        <VitalsSection id="vitals-good" title="Good page loads">
            <div className="vitals-gauges">
                {keys.map((key) => (
                    <VitalGauge key={key} vital={key} reading={vitals[key]} />
                ))}
            </div>
        </VitalsSection>
    );
}

// A vital nobody measured (Safari and Firefox measure no INP or layout shift) shows as such, never as 0%.
function VitalGauge({ vital, reading }: { vital: VitalKey; reading: Reading }) {
    const { name, label, format } = vitalNames[vital];
    const total = samples(reading);
    if (!reading.rating || !total)
        return (
            <figure>
                <Gauge value={0} label={name + ': not measured in this period'}>
                    –
                </Gauge>
                <figcaption>
                    <strong>{name}</strong>
                    <span>{label}</span>
                    <span>Not measured</span>
                </figcaption>
            </figure>
        );
    const tone = tones[reading.rating];
    const good = reading.good / total;
    return (
        <figure>
            <Gauge
                value={good}
                tone={tone}
                label={`${name}: ${percent(good, 0)} of ${number(total)} page loads good, 75th percentile ${format(reading.p75)}, ${verdicts[tone]}`}
            >
                {Math.round(good * 100)}
                <small>%</small>
            </Gauge>
            <figcaption>
                <strong>{name}</strong>
                <span>{label}</span>
                <span>p75 {format(reading.p75)}</span>
            </figcaption>
        </figure>
    );
}

export const bucketLabel = ({ above, upTo }: SpeedBucket) =>
    !above ? 'Under ' + seconds(upTo ?? 0) : upTo ? `${above / 1000} to ${seconds(upTo)}` : 'Over ' + seconds(above);

const conversion = (bucket: SpeedBucket) => (bucket.visits ? bucket.purchased / bucket.visits : 0);

export function SpeedConversion({ buckets, note }: { buckets: SpeedBucket[]; note?: ReactNode }) {
    const measured = buckets.filter((b) => b.visits > 0);
    const fastest = measured[0];
    const slowest = measured[measured.length - 1];
    return (
        <VitalsSection id="vitals-speed" title="Conversion by landing page speed">
            {measured.length < 2 ? (
                <p className="vitals-lead">
                    {measured.length
                        ? 'Every measured visit landed at the same speed; there is nothing to compare yet.'
                        : 'No visit measured its landing page yet.'}
                </p>
            ) : (
                <p className="vitals-lead">
                    {bucketLabel(fastest)} converted at <strong>{percent(conversion(fastest))}</strong>,{' '}
                    {bucketLabel(slowest).toLowerCase()} at <strong>{percent(conversion(slowest))}</strong>.
                </p>
            )}
            {note && <p className="vitals-lead">{note}</p>}
            {measured.length > 0 && (
                <BarList
                    caption="Conversion rate by landing page load time"
                    name="Load time"
                    rows={buckets}
                    rowKey={(b) => String(b.above)}
                    measure={conversion}
                    label={bucketLabel}
                    columns={[
                        { label: 'Visits', value: (b) => number(b.visits) },
                        { label: 'Conv.', value: (b) => (b.visits ? percent(conversion(b)) : '–'), strong: true },
                    ]}
                />
            )}
        </VitalsSection>
    );
}

export function SlowestPages({ pages, minSamples }: { pages: PageVitals[]; minSamples: number }) {
    return (
        <VitalsSection id="vitals-pages" title="Slowest pages">
            <p className="vitals-lead">
                75th percentile, pages with {number(minSamples)}+ measured loads
                {!pages.length && ': none yet'}
            </p>
            {pages.length > 0 && (
                <BarList
                    caption="Slowest pages by largest contentful paint"
                    name="Page"
                    rows={pages}
                    rowKey={(p) => p.path}
                    measure={(p) => p.lcp}
                    label={(p) => p.path}
                    columns={[
                        { label: 'Loads', value: (p) => number(p.loads) },
                        {
                            label: 'LCP',
                            strong: true,
                            value: (p) => (
                                <span className="verdict" data-tone={lcpTone(p.lcp)}>
                                    {seconds(p.lcp)}
                                </span>
                            ),
                        },
                    ]}
                />
            )}
        </VitalsSection>
    );
}

/** The whole panel from figures already at hand, as the demo has them. */
export default function Vitals({
    vitals,
    speed,
    pages,
    minSamples,
}: {
    vitals: VitalsReading;
    speed: SpeedBucket[];
    pages: PageVitals[];
    minSamples: number;
}) {
    return (
        <Panel title="Web vitals" className="vitals" aside={<Assessment vitals={vitals} />}>
            <div className="vitals-body">
                <GoodLoads vitals={vitals} />
                <SpeedConversion buckets={speed} />
                <SlowestPages pages={pages} minSamples={minSamples} />
            </div>
        </Panel>
    );
}
