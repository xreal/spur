import { Head, Link, router } from '@inertiajs/react';
import { Ban, CreditCard, Gauge, Plug, ShieldAlert, SlidersHorizontal, Unplug } from 'lucide-react';
import { useMemo, useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import Attention, { type Notice } from '@/admin/Attention';
import { daysUntil, expiresSoon, isDown, type Monitor, type VitalKey, type VitalsSummary } from '@/admin/health';
import Loads from '@/admin/Loads';
import type { Activity, LiveNow } from '@/admin/live';
import { methodName, type Checkout, type Chosen } from '@/admin/sales';
import { isCurrent, useScope, useScreenLink, type AdminProps, type Days } from '@/admin/scope';
import Board, { type Panels } from '@/boards/Board';
import type { Board as Arranged } from '@/boards/layout';
import type { Channels } from '@/admin/sources';
import PageHeading from '@/components/PageHeading';
import { formatClock, number, percent } from '@/lib/format';
import { isToday, parseDay, type PeriodScope } from '@/lib/period';
import useMediaQuery from '@/lib/useMediaQuery';
import useRescued from '@/lib/useRescued';
import RightNow, { KeepCurrent } from '@/overview/Now';
import { LivePill } from '@/overview/Live';
import {
    comparable,
    comparisonName,
    heldAgainst,
    missesSales,
    nameOf,
    namesOf,
    periodOf,
    summaryOf,
    type Comparison,
    type Overview,
} from '@/overview/overview';
import { SearchesWithoutResults, TopChannels, TopProducts } from '@/overview/panels';
import { ratio, type PulseKey, type TopProduct, type ZeroResultSearch } from '@/overview/pulse';
import SoldOut from '@/overview/SoldOut';
import Statement from '@/overview/Statement';
import StoreFunnel from '@/overview/StoreFunnel';
import Tiles from '@/overview/Tiles';
import TrendPanel, { showTrend } from '@/overview/TrendPanel';
import VisitsPanel from '@/overview/Visits';
import { MonitorStatus } from '@/health/Uptime';
import { vitalNames } from '@/overview/Vitals';

type Props = AdminProps & {
    board: Arranged;
    /** The earlier stretches the figures are held against, and all this period offers. */
    against: Comparison[];
    comparisons: { key: Comparison; period: Days }[];
    pulse?: Overview;
    products?: TopProduct[];
    searches?: ZeroResultSearch[];
    channels?: Channels;
    checkout?: Checkout;
    monitors: Monitor[];
    mobileVitals?: VitalsSummary;
    live?: Activity;
    now?: LiveNow;
    /** Deferred: the start of the latest hour the tracker sent events in, ever; never on a share link. */
    tracking?: { lastHour: string | null };
};

// The day at a glance: six figures against two earlier stretches, how the chosen one ran, who is in the shop, and
// what sold through which channel. Members arrange the panels on the board; the heading and the notices stay where
// they are. A share link shows the team's board without the operations: no live visitors, reachability or way to
// customize.
export default function Home(props: Props) {
    const { board, site, base, shared, period, today, against, products, searches, channels } = props;
    const { checkout, monitors, mobileVitals, live, now, tracking } = props;
    const pulse = useMemo(() => props.pulse && comparable(props.pulse), [props.pulse]);
    const link = useLinkFrom(props);
    const scope = useComparing(props);
    const [opened] = useState(Date.now);
    const [metric, setMetric] = useState<PulseKey>('revenue');
    const phone = useMediaQuery('(max-width: 767px)');
    const [customizing, setCustomizing] = useState(false);
    const day = parseDay(today);
    // The panels name what their figures were read for, never what the controls already ask for.
    const name = useMemo(() => nameOf(periodOf(pulse?.period ?? period), parseDay(today)), [pulse, period, today]);
    const names = useMemo(() => (pulse ? heldAgainst(pulse, parseDay(today)) : []), [pulse, today]);
    // The lists arrive on their own and carry every stretch that was asked for.
    const listed = namesOf(against, periodOf(period), day).map((asked) => ({
        ...asked,
        slack: names.find(({ name }) => name === asked.name)?.slack,
        left: pulse && !names.some(({ name }) => name === asked.name),
    }));

    const health = (filters?: Record<string, string>) => link('health', filters);
    // Most severe first: the shop being unreachable costs money now, a slow phone experience over the period.
    const notices = [
        ...outages(monitors, health()),
        ...certificates(monitors, opened, health()),
        ...(checkout && isCurrent(checkout, period)
            ? checkoutFailures(checkout, (filters) => link('sales', filters))
            : []),
        ...(mobileVitals && isCurrent(mobileVitals, period)
            ? slowOnPhones(mobileVitals, health({ device: 'mobile' }))
            : []),
    ];
    // A row opens its screen filtered to it, where that screen is in reach.
    const opens = (path: string, filters: (key: string) => Record<string, string>) =>
        link(path) ? (key: string) => router.visit(link(path, filters(key))!) : undefined;
    // The board waits to learn whether the site ever tracked, so a new site never flashes empty charts first.
    const trackingFailed = useRescued('tracking');
    const neverTracked = tracking?.lastHour === null;
    const showsBoard = !neverTracked && (Boolean(shared) || trackingFailed || tracking !== undefined);
    const shows = (id: string) => board.layout.widgets.some((widget) => widget.id === id && !widget.hidden);

    function choose(key: PulseKey) {
        setMetric(key);
        // Stacked on a phone the trend is out of sight, and choosing a figure asks to see it.
        if (phone) requestAnimationFrame(showTrend);
    }

    const panels: Panels = {
        performance: {
            title: 'Shop performance',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Shop performance" height={phone ? 420 : 262}>
                    {pulse && (
                        <Tiles
                            overview={pulse}
                            names={names}
                            chosen={metric}
                            choose={shows('trend') ? choose : undefined}
                        />
                    )}
                </Loads>
            ),
        },
        trend: {
            title: 'Trend',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Trend" height={540}>
                    {pulse && (
                        <TrendPanel
                            overview={pulse}
                            metric={metric}
                            name={name}
                            names={names}
                            height={phone ? 240 : 296}
                        />
                    )}
                </Loads>
            ),
        },
        now: {
            title: 'Right now',
            prop: 'now',
            render: () => (
                <Loads prop="now" title="Right now" height={540}>
                    {now && <RightNow now={now} more={link('live')} />}
                </Loads>
            ),
        },
        products: {
            title: 'Top products',
            prop: 'products',
            render: () => (
                <Loads prop="products" title="Top products" height={300}>
                    {products && (
                        <TopProducts
                            products={products}
                            names={listed}
                            more={link('products')}
                            open={opens('products', (sku) => ({ sku }))}
                        />
                    )}
                </Loads>
            ),
        },
        channels: {
            title: 'Channels',
            prop: 'channels',
            render: () => (
                <Loads prop="channels" title="Channels" height={300}>
                    {channels && isCurrent(channels, period) && (
                        <TopChannels
                            channels={channels}
                            names={listed}
                            more={link('acquisition')}
                            open={opens('acquisition', (acquisition) => ({ acquisition }))}
                        />
                    )}
                </Loads>
            ),
        },
        funnel: {
            title: 'Store funnel',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Store funnel" height={300}>
                    {pulse && <StoreFunnel overview={pulse} names={names} more={link('sales')} />}
                </Loads>
            ),
        },
        sales: {
            title: 'Sales statement',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Sales statement" height={340}>
                    {pulse && <Statement overview={pulse} name={name} names={names} more={link('sales')} />}
                </Loads>
            ),
        },
        visits: {
            title: 'Visits',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Visits" height={190}>
                    {pulse && <VisitsPanel overview={pulse} names={names} />}
                </Loads>
            ),
        },
        searches: {
            title: 'Searches without results',
            prop: 'searches',
            render: () => (
                <Loads prop="searches" title="Searches without results" height={190}>
                    {searches && (
                        <SearchesWithoutResults searches={searches} more={link('pages', { zero: '1' }, 'search')} />
                    )}
                </Loads>
            ),
        },
    };

    return (
        <main className="content">
            <Head title={site.name} />
            <PageHeading report={scope} title={nameOf(scope.period, day).title} summary={summaryOf(scope, props.pulse)}>
                {!shared && (
                    <>
                        <LivePill activity={shows('now') ? now : live} href={base + '/live'} />
                        <KeepCurrent key={String(shows('now'))} prop={shows('now') ? 'now' : 'live'} />
                        <Reachability monitors={monitors} href={base + '/health'} />
                        {showsBoard && !customizing && (
                            <button className="control" onClick={() => setCustomizing(true)}>
                                <SlidersHorizontal />
                                <span>Customize</span>
                            </button>
                        )}
                    </>
                )}
            </PageHeading>
            <Attention notices={notices} />
            {neverTracked && <NotConnected href={base + '/connect'} />}
            {showsBoard && (
                <Board
                    board={board}
                    panels={panels}
                    base={base}
                    customizing={customizing}
                    onClose={() => setCustomizing(false)}
                    aside={{
                        below: 'trend',
                        node:
                            pulse && isCurrent(pulse, period) && missesSales(pulse) ? (
                                <SoldOut overview={pulse} names={names} href={link('products', { stock: 'out' })} />
                            ) : null,
                    }}
                />
            )}
        </main>
    );
}
Home.layout = adminLayout;

/** The controls of the page: its period, and which earlier stretches it is held against. */
function useComparing({ comparisons, against, period }: Props): PeriodScope {
    const scope = useScope(period);
    return useMemo(() => {
        const { period, today, change } = scope;
        const choices = comparisons.map(({ key, period: earlier }) => ({
            key,
            ...comparisonName(key, period, today!),
            period: periodOf(earlier),
        }));
        const choose = (keys: string[]) => change({ compare: keys.length ? keys.join(',') : 'off' });
        return { ...scope, comparing: { choices, chosen: against, most: 2, choose } };
    }, [scope, comparisons, against]);
}

/** Links to other screens keep the period in view, also when the page chose today by itself. */
function useLinkFrom({ period, today }: Props) {
    const link = useScreenLink();
    return (path: string, filters: Record<string, string> = {}, panel?: string) => {
        const chosen = isToday({ period: periodOf(period), today: parseDay(today) }) ? { ...period } : {};
        return link(path, { ...chosen, ...filters }, panel);
    };
}

// A site that never sent an event has no figures to chart, only the way to its first one.
function NotConnected({ href }: { href: string }) {
    return (
        <section className="panel not-connected" aria-label="No events yet">
            <Plug size={18} />
            <p>
                <strong>No event has arrived from this shop yet.</strong>
                <span>Install the script, and its visitors, products and sales show up here.</span>
            </p>
            <Link className="control primary" href={href}>
                Connect shop
            </Link>
        </section>
    );
}

// A quiet word on whether the shop answers, the way into Health. Without monitors there is nothing to tell.
function Reachability({ monitors, href }: { monitors: Monitor[]; href: string }) {
    const watched = monitors.filter((m) => m.enabled);
    if (!monitors.length) return null;
    const shown: Monitor =
        watched.find(isDown) ?? watched.find((m) => m.status === 'pending') ?? watched[0] ?? monitors[0];
    const down = watched.filter(isDown).length;
    return (
        <Link className="control" href={href} aria-label="Reachability, open Health">
            {down > 1 ? (
                <span className="status" data-tone="negative">
                    {down} pages down
                </span>
            ) : shown.enabled && shown.status === 'up' ? (
                <span className="status" data-tone="positive">
                    Reachable
                </span>
            ) : (
                <MonitorStatus monitor={shown} />
            )}
        </Link>
    );
}

function outages(monitors: Monitor[], health?: string): Notice[] {
    return monitors.filter(isDown).map((monitor) => ({
        key: 'down-' + monitor.id,
        icon: <Unplug size={18} />,
        title: monitor.name + ' is down.',
        detail: (
            <>
                {monitor.lastStatusCode ? 'Answered ' + monitor.lastStatusCode : 'No valid answer'}
                {monitor.lastCheckedAt && <> · last checked {formatClock(monitor.lastCheckedAt)}</>}
            </>
        ),
        action: { label: 'Incidents', href: health },
    }));
}

function certificates(monitors: Monitor[], now: number, health?: string): Notice[] {
    return monitors
        .filter((monitor) => expiresSoon(monitor, now))
        .map((monitor) => {
            const left = daysUntil(monitor.tlsExpiresAt!, now);
            return {
                key: 'tls-' + monitor.id,
                icon: <ShieldAlert size={18} />,
                title:
                    left < 0
                        ? `The certificate of ${monitor.name} has expired.`
                        : `The certificate of ${monitor.name} expires in ${left === 1 ? '1 day' : left + ' days'}.`,
                detail: 'Browsers warn visitors once it has run out.',
                action: { label: 'Uptime', href: health },
            };
        });
}

const coreVitals: VitalKey[] = ['lcp', 'inp', 'cls'];
const list = new Intl.ListFormat('en', { type: 'conjunction' });

// One notice for the worst of it: a core vital that most phones fail at the 75th percentile.
function slowOnPhones(summary: VitalsSummary, health?: string): Notice[] {
    const poor = coreVitals.filter((key) => summary.current[key].rating === 'poor');
    if (!poor.length) return [];
    const [first] = poor;
    const { name, format } = vitalNames[first];
    return [
        {
            key: 'mobile-vitals',
            icon: <Gauge size={18} />,
            title: `${list.format(poor.map((key) => vitalNames[key].name))} on phones ${poor.length > 1 ? 'are' : 'is'} poor.`,
            detail: (
                <>
                    A quarter of mobile page loads had {name} above {format(summary.current[first].p75)}.
                </>
            ),
            action: { label: 'Web vitals', href: health },
        },
    ];
}

const failureRate = (chosen: Chosen) => percent(chosen.failed / chosen.carts, 0);

// The server names a rise only with enough failures and a clear jump over the period before, never noise. One
// method failing is the sharper finding, so it stands in for the shop-wide rate it is part of.
function checkoutFailures(
    checkout: Checkout,
    sales: (filters?: Record<string, string>) => string | undefined,
): Notice[] {
    const { rise, current, previous } = checkout;
    const notices: Notice[] = [];
    if (rise.method) {
        const { key, current: now, previous: before } = rise.method;
        notices.push({
            key: 'payment-method-failures',
            icon: <CreditCard size={18} />,
            title: `${methodName(key)} payments failed for ${failureRate(now)} of the carts that chose it.`,
            detail: (
                <>
                    {number(now.failed)} of {number(now.carts)} carts · previously {failureRate(before)}
                </>
            ),
            action: { label: 'Checkouts with ' + methodName(key), href: sales({ payment_method: key }) },
        });
    } else if (rise.failed) {
        notices.push({
            key: 'payment-failures',
            icon: <CreditCard size={18} />,
            title: `Payments failed for ${percent(ratio(current.failed.count, current.payment) ?? 0, 0)} of the carts that reached payment.`,
            detail: (
                <>
                    {number(current.failed.count)} of {number(current.payment)} carts · previously{' '}
                    {percent(ratio(previous.failed.count, previous.payment) ?? 0, 0)}
                </>
            ),
            action: { label: 'Payment methods', href: sales() },
        });
    }
    if (rise.refused) {
        notices.push({
            key: 'checkout-refusals',
            icon: <Ban size={18} />,
            title: `The checkout refused ${percent(ratio(current.refused.count, current.began) ?? 0, 0)} of the carts.`,
            detail: (
                <>
                    {number(current.refused.count)} of {number(current.began)} checkouts · previously{' '}
                    {percent(ratio(previous.refused.count, previous.began) ?? 0, 0)}
                </>
            ),
            action: { label: 'Refusal reasons', href: sales() },
        });
    }
    return notices;
}
