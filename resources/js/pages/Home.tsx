import { Deferred, Head, Link, router } from '@inertiajs/react';
import { Ban, CreditCard, Gauge, PackageX, Plug, ShieldAlert, SlidersHorizontal, Unplug } from 'lucide-react';
import { useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import Attention, { type Notice } from '@/admin/Attention';
import { daysUntil, expiresSoon, isDown, type Monitor, type VitalKey, type VitalsSummary } from '@/admin/health';
import Loads from '@/admin/Loads';
import type { Activity } from '@/admin/live';
import type { Stock } from '@/admin/products';
import { methodName, type Checkout, type Chosen } from '@/admin/sales';
import { isCurrent, useScope, useScreenLink, type AdminProps, type Reported } from '@/admin/scope';
import Board, { type Panels } from '@/boards/Board';
import type { Board as Arranged } from '@/boards/layout';
import type { Sources } from '@/admin/sources';
import PageHeading from '@/components/PageHeading';
import { number, percent } from '@/lib/format';
import useMediaQuery from '@/lib/useMediaQuery';
import useRescued from '@/lib/useRescued';
import Funnels from '@/overview/Funnels';
import { SearchesWithoutResults, TopChannels, TopProducts } from '@/overview/panels';
import { ratio, storeFunnel, type ProductActivity, type Pulse, type ZeroResultSearch } from '@/overview/pulse';
import PulseMetrics, { PulseSummary } from '@/overview/PulseMetrics';
import { LivePill } from '@/overview/Live';
import SalesBreakdown from '@/overview/SalesBreakdown';
import VisitsPanel from '@/overview/Visits';
import { MonitorStatus } from '@/health/Uptime';
import { vitalNames } from '@/overview/Vitals';

type Props = AdminProps & {
    board: Arranged;
    pulse?: Pulse & Reported;
    products?: ProductActivity[];
    searches?: ZeroResultSearch[];
    channels?: Sources;
    stock?: Stock;
    checkout?: Checkout;
    monitors: Monitor[];
    mobileVitals?: VitalsSummary;
    live?: Activity;
    /** Deferred: the start of the latest hour the tracker sent events in, ever; never on a share link. */
    tracking?: { lastHour: string | null };
};

// Only panels with a real data source appear here. The search funnel, audience and retention stay in the demo until
// Spur reads them for a site; live figures, vitals and the checkout have their own screens and speak up here. Members
// arrange the panels on the board; the heading and the notices stay where they are. A share link shows the team's
// board without the operations: no live visitors, reachability or way to customize.
export default function Home({
    board,
    site,
    base,
    shared,
    period,
    pulse,
    products,
    searches,
    channels,
    stock,
    checkout,
    monitors,
    mobileVitals,
    live,
    tracking,
}: Props) {
    const link = useScreenLink();
    const scope = useScope();
    const [now] = useState(Date.now);
    const health = (filters?: Record<string, string>) => link('health', filters);
    // Most severe first: the shop being unreachable costs money now, a slow phone experience over the period.
    const notices = [
        ...outages(monitors, health()),
        ...certificates(monitors, now, health()),
        ...(mobileVitals && isCurrent(mobileVitals, period)
            ? slowOnPhones(mobileVitals, health({ device: 'mobile' }))
            : []),
        ...(stock && isCurrent(stock, period)
            ? soldOut(stock, scope.compare, (filters) => link('products', filters))
            : []),
        ...(checkout && isCurrent(checkout, period)
            ? checkoutFailures(checkout, (filters) => link('sales', filters))
            : []),
    ];
    // The pulse panels describe the period the pulse was read for, never the one the controls already ask for.
    const figures = useScope(pulse?.period);
    const sales = link('sales');
    // A row opens its screen filtered to it, where that screen is in reach.
    const opens = (path: string, filters: (key: string) => Record<string, string>) =>
        link(path) ? (key: string) => router.visit(link(path, filters(key))!) : undefined;
    const phone = useMediaQuery('(max-width: 767px)');
    const [customizing, setCustomizing] = useState(false);
    // The board waits to learn whether the site ever tracked, so a new site never flashes empty charts first.
    const trackingFailed = useRescued('tracking');
    const neverTracked = tracking?.lastHour === null;
    const showsBoard = !neverTracked && (Boolean(shared) || trackingFailed || tracking !== undefined);
    const panels: Panels = {
        performance: {
            title: 'Shop performance',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Shop performance" height={phone ? 269 : 358}>
                    {pulse && <PulseMetrics pulse={pulse} scope={figures} phone={phone} />}
                </Loads>
            ),
        },
        visits: {
            title: 'Visits',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Visits" height={108}>
                    {pulse && <VisitsPanel pulse={pulse} compare={figures.compare} />}
                </Loads>
            ),
        },
        sales: {
            title: 'Sales',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Sales" height={108}>
                    {pulse && <SalesBreakdown pulse={pulse} compare={figures.compare} />}
                </Loads>
            ),
        },
        funnel: {
            title: 'Store funnel',
            prop: 'pulse',
            render: () => (
                <Loads prop="pulse" title="Store funnel" height={320}>
                    {pulse && (
                        <Funnels
                            funnels={[{ key: 'store', label: 'Store funnel', steps: storeFunnel(pulse) }]}
                            compare={figures.compare}
                            more={sales ? { href: sales, label: 'Sales & checkout' } : undefined}
                        />
                    )}
                </Loads>
            ),
        },
        products: {
            title: 'Top products',
            prop: 'products',
            render: () => (
                <Loads prop="products" title="Top products" height={108}>
                    {products && <TopProducts products={products} open={opens('products', (sku) => ({ sku }))} />}
                </Loads>
            ),
        },
        channels: {
            title: 'Top channels',
            prop: 'channels',
            render: () => (
                <Loads prop="channels" title="Top channels" height={108}>
                    {channels && isCurrent(channels, period) && (
                        <TopChannels
                            channels={channels}
                            more={link('acquisition')}
                            open={opens('acquisition', (acquisition) => ({ acquisition }))}
                        />
                    )}
                </Loads>
            ),
        },
        searches: {
            title: 'Searches without results',
            prop: 'searches',
            render: () => (
                <Loads prop="searches" title="Searches without results" height={108}>
                    {searches && (
                        <SearchesWithoutResults
                            searches={searches}
                            more={link('pages', { tab: 'search', zero: '1' })}
                        />
                    )}
                </Loads>
            ),
        },
    };

    return (
        <main className="content overview">
            <Head title={site.name} />
            <PageHeading
                report={scope}
                summary={
                    <Deferred data="pulse" fallback={' '} rescue={' '}>
                        {pulse && <PulseSummary pulse={pulse} scope={figures} />}
                    </Deferred>
                }
            >
                {!shared && (
                    <>
                        <LivePill activity={live} href={base + '/live'} />
                        <Reachability monitors={monitors} href={base + '/health'} />
                        {!customizing && (
                            <button className="control" onClick={() => setCustomizing(true)}>
                                <SlidersHorizontal />
                                Customize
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
                />
            )}
        </main>
    );
}
Home.layout = adminLayout;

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
        <Link className="control reachability" href={href} aria-label="Reachability, open Health">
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

const hourMinute = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' });

function outages(monitors: Monitor[], health?: string): Notice[] {
    return monitors.filter(isDown).map((monitor) => ({
        key: 'down-' + monitor.id,
        icon: <Unplug size={18} />,
        title: monitor.name + ' is down.',
        detail: (
            <>
                {monitor.lastStatusCode ? 'Answered ' + monitor.lastStatusCode : 'No valid answer'}
                {monitor.lastCheckedAt && <> · last checked {hourMinute.format(Date.parse(monitor.lastCheckedAt))}</>}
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

// Views of sold-out products are counted only where the shop sends its stock; no such views, no notice.
function soldOut(
    stock: Stock,
    compare: boolean,
    products: (filters: Record<string, string>) => string | undefined,
): Notice[] {
    const { views, unavailable } = stock.current;
    if (!unavailable) return [];
    const before = stock.previous.views ? stock.previous.unavailable / stock.previous.views : null;
    return [
        {
            key: 'sold-out',
            icon: <PackageX size={18} />,
            title: percent(unavailable / views, 0) + ' of product views were for sold-out items.',
            detail: (
                <>
                    {number(unavailable)} of {number(views)} views
                    {compare && before !== null && <> · previously {percent(before, 0)}</>}
                </>
            ),
            action: { label: 'Affected products', href: products({ stock: 'out' }) },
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
