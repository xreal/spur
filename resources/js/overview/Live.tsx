import { Link, usePoll } from '@inertiajs/react';
import { lazy, Suspense, useMemo } from 'react';
import { pollEvery, windowName, type Activity, type LiveNow, type OrderBucket } from '@/admin/live';
import { measureName } from '@/admin/sources';
import BarList from '@/charts/BarList';
import type { Column } from '@/charts/Columns';
import Delta from '@/components/Delta';
import { PanelMessage } from '@/components/Panel';
import { moneyIn, number } from '@/lib/format';
import useRescued from '@/lib/useRescued';

const Columns = lazy(() => import('@/charts/Columns'));
const Sparkline = lazy(() => import('@/charts/Sparkline'));

const visitors = (n: number) => number(n) + (n === 1 ? ' visitor' : ' visitors');
const describeMinute = (minute: Column) => minute.label + ' · ' + visitors(minute.value);
const clock = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' });

// Counts in a short window swing by about √n on their own. Only a change beyond two of those swings gets a colour,
// so a quiet half hour reads as normal and a broken checkout still turns red.
const noise = (usual: number) => 2 / Math.sqrt(Math.max(usual, 1));

function describeBucket(bucket: OrderBucket, minutes: number) {
    const start = new Date(bucket.start);
    const end = new Date(start.getTime() + minutes * 60_000);
    const usual = bucket.usualOrders < 10 ? bucket.usualOrders.toFixed(1) : number(Math.round(bucket.usualOrders));
    const orders = number(bucket.orders) + (bucket.orders === 1 ? ' order' : ' orders');
    return clock.format(start) + ' to ' + clock.format(end) + ' · ' + orders + ', usually ' + usual;
}

const sum = (buckets: OrderBucket[], figure: (bucket: OrderBucket) => number) =>
    buckets.reduce((total, bucket) => total + figure(bucket), 0);

// Live stands apart from the reporting period: what is happening in the shop right now.
export default function Live({ live }: { live: LiveNow }) {
    const { orders } = live;
    const minutes = useMemo(
        () =>
            live.minutes.map((value, i, all) => ({
                label: i === all.length - 1 ? 'now' : all.length - 1 - i + ' min ago',
                value,
                emphasis: i === all.length - 1,
            })),
        [live.minutes],
    );
    const bucketMinutes = orders.minutes / (orders.buckets.length || 1);
    const buckets = useMemo(
        () =>
            orders.buckets.map((bucket) => ({
                key: bucket.start,
                value: bucket.orders,
                usual: bucket.usualOrders,
                label: describeBucket(bucket, bucketMinutes),
            })),
        [orders.buckets, bucketMinutes],
    );
    const { money, compactMoney } = moneyIn(orders.currency);
    const placed = { current: sum(orders.buckets, (b) => b.orders), usual: sum(orders.buckets, (b) => b.usualOrders) };
    const earned = { current: sum(orders.buckets, (b) => b.money), usual: sum(orders.buckets, (b) => b.usualMoney) };
    const label = windowName(orders.minutes);
    const figures = [
        { name: 'Orders', value: number(placed.current), tolerance: noise(placed.usual), ...placed },
        {
            name: measureName(orders.netSales),
            value: (earned.current < 100_000_00 ? money : compactMoney)(earned.current),
            tolerance: noise(placed.usual),
            ...earned,
        },
    ];

    return (
        <section className="panel live" aria-label="Live">
            <div className="live-now">
                <h2>
                    <span className="live-dot" /> Live
                </h2>
                <p className="live-figure">
                    <strong>{number(live.active)}</strong> {live.active === 1 ? 'visitor' : 'visitors'} now
                </p>
                <p className="live-carts">
                    {visitors(live.visitors)} in 30 minutes · {number(live.carts)} open{' '}
                    {live.carts === 1 ? 'cart' : 'carts'}
                </p>
                <h3>Visitors per minute, last 30 minutes</h3>
                <Suspense fallback={<div style={{ height: 56 }} />}>
                    <Columns
                        columns={minutes}
                        label="Visitors per minute, last 30 minutes"
                        format={describeMinute}
                        height={56}
                        axis={false}
                    />
                </Suspense>
            </div>
            <div className="live-products">
                {live.products.length ? (
                    <BarList
                        caption="Products viewed in the last 30 minutes"
                        name="Viewed now"
                        rows={live.products}
                        rowKey={(p) => p.key}
                        measure={(p) => p.visitors}
                        label={(p) => <span className="code">{p.key}</span>}
                        columns={[{ label: 'Visitors', value: (p) => number(p.visitors), strong: true }]}
                    />
                ) : (
                    <PanelMessage>No product views in the last 30 minutes.</PanelMessage>
                )}
            </div>
            <section className="live-recent" aria-labelledby="live-recent">
                <h3 id="live-recent">
                    {label}
                    <span>vs. usual for this time</span>
                </h3>
                <dl>
                    {figures.map((figure) => (
                        <div key={figure.name}>
                            <dt>{figure.name}</dt>
                            <dd>
                                {figure.value}
                                <Delta
                                    current={figure.current}
                                    previous={figure.usual}
                                    tolerance={figure.tolerance}
                                    baseline="usual for this time"
                                />
                            </dd>
                        </div>
                    ))}
                </dl>
                <div className="legend" aria-hidden>
                    <span>Orders</span>
                    <span>Usual</span>
                </div>
                <Suspense fallback={<div style={{ height: 80 }} />}>
                    <Sparkline points={buckets} label={'Orders, ' + label.toLowerCase()} height={80} />
                </Suspense>
            </section>
        </section>
    );
}

/**
 * The shop right now in a few words, the way into Live. It stays current while the page is open and says nothing
 * while its figures are missing or could not be refreshed: an old count would pass for a current one.
 */
export function LivePill({ activity, href }: { activity?: Activity; href: string }) {
    const failed = useRescued('live');
    usePoll(pollEvery * 3, { only: ['live'] }, { background: 'pause', mode: 'rest' });
    if (!activity || failed) return null;
    return (
        <Link className="control live-pill" href={href} aria-label="Visitors and carts right now, open Live">
            <span className="status" data-tone={activity.active ? 'positive' : undefined}>
                {number(activity.active)} active · {number(activity.carts)} {activity.carts === 1 ? 'cart' : 'carts'}
            </span>
        </Link>
    );
}
