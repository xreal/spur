import { Head, Link, usePoll } from '@inertiajs/react';
import { ArrowRight } from 'lucide-react';
import { useEffect, useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import type { AdminProps } from '@/admin/scope';
import Copyable from '@/components/Copyable';
import Notice from '@/components/Notice';
import PageHeading from '@/components/PageHeading';
import Panel from '@/components/Panel';
import Retry from '@/components/Retry';
import Segmented from '@/components/Segmented';
import Orders, { type Shop, type ShopSystem } from '@/connect/Orders';
import { formatMoment, formatSecond } from '@/lib/format';
import useRescued from '@/lib/useRescued';

/** The latest event of the last 30 minutes. */
type Arrival = { name: string; path: string; at: string };

type Props = AdminProps & {
    domain: string;
    /** The script tag for every page of the shop, with the ingest's URL and the site's key. */
    snippet: string;
    /** The .env lines that point an OrbCommerce storefront at the ingest, and OrbCart at its order webhook. */
    storefrontEnv: string;
    orbcartEnv: string;
    shops: Record<ShopSystem, Shop>;
    shopifyApp: string;
    /** Deferred: the start of the latest hour the tracker sent events in, ever. */
    tracking?: { lastHour: string | null };
    /** Deferred and polled until one comes in; null while none did. */
    arrival?: Arrival | null;
    status?: string;
};

type Platform = 'website' | 'shopware' | 'orbcommerce';

const platforms: { value: Platform; label: string }[] = [
    { value: 'website', label: 'Any website' },
    { value: 'shopware', label: 'Shopware' },
    { value: 'orbcommerce', label: 'OrbCommerce' },
];

const checkEvery = 3000;

/**
 * A calm checklist from a new site to its first event: install the script, watch for the first event, then connect the
 * shop's signed orders. It stays reachable from Settings for a new storefront.
 */
export default function Connect({
    site,
    base,
    today,
    manages,
    domain,
    snippet,
    storefrontEnv,
    orbcartEnv,
    shops,
    shopifyApp,
    tracking,
    arrival,
    status,
}: Props) {
    return (
        <main className="content narrow">
            <Head title={'Connect shop · ' + site.name} />
            <PageHeading
                summary={
                    <>
                        <strong>Connect {domain}</strong> to see its visitors, products and sales here.
                    </>
                }
            />
            <Notice>{status}</Notice>
            <Install domain={domain} snippet={snippet} storefrontEnv={storefrontEnv} orbcartEnv={orbcartEnv} />
            {/* The overview defaults to completed days, so the first event shows under today. */}
            <Check
                domain={domain}
                dashboard={arrival ? `${base}?from=${today}&to=${today}` : base}
                tracking={tracking}
                arrival={arrival}
            />
            <Orders siteId={site.id} manages={manages} shops={shops} shopifyApp={shopifyApp} />
        </main>
    );
}
Connect.layout = adminLayout;

function Install({
    domain,
    snippet,
    storefrontEnv,
    orbcartEnv,
}: Pick<Props, 'domain' | 'snippet' | 'storefrontEnv' | 'orbcartEnv'>) {
    const [platform, setPlatform] = useState<Platform>('website');
    return (
        <Panel
            title="Install the script"
            aside={<Segmented label="Shop system" options={platforms} value={platform} onChange={setPlatform} />}
        >
            {platform === 'website' ? (
                <Copyable text={snippet} label="Copy snippet">
                    Put it into the <code>&lt;head&gt;</code> of every page of {domain}. It loads after the page and
                    never holds it up.
                </Copyable>
            ) : platform === 'shopware' ? (
                <p className="panel-message">
                    The Shopware plugin adds the script to the storefront. Get it under Connect orders below.
                </p>
            ) : (
                <>
                    <Copyable text={storefrontEnv} label="Copy variables">
                        Add these to the storefront’s environment and deploy it. Its built-in events then arrive here.
                    </Copyable>
                    <Copyable text={orbcartEnv} label="Copy variable">
                        And this one to OrbCart’s environment, for the orders below.
                    </Copyable>
                </>
            )}
        </Panel>
    );
}

// Polls only the latest arrival, and stops once one is in: from then on the page has said what it is for.
function Check({
    domain,
    dashboard,
    tracking,
    arrival,
}: {
    domain: string;
    dashboard: string;
    tracking?: Props['tracking'];
    arrival?: Arrival | null;
}) {
    const failed = useRescued('arrival');
    const { start, stop } = usePoll(checkEvery, { only: ['arrival'] }, { autoStart: false, mode: 'rest' });
    const waiting = arrival === null;
    useEffect(() => {
        if (!waiting) return;
        start();
        return stop;
    }, [waiting, start, stop]);

    const before = tracking?.lastHour;
    return (
        <Panel title="Check it works">
            <div className="ask" role="status">
                {arrival ? (
                    <p>
                        <span className="status" data-tone="positive">
                            {before ? 'Latest event' : 'First event received'}
                        </span>
                        <span>
                            <code>{arrival.path || arrival.name}</code> at{' '}
                            <time dateTime={arrival.at}>{formatSecond(arrival.at)}</time>
                        </span>
                    </p>
                ) : failed ? (
                    <p>
                        <span>Whether events arrive can’t be checked right now.</span>
                        <Retry prop="arrival" />
                    </p>
                ) : arrival === undefined ? (
                    <p>Checking for events…</p>
                ) : (
                    <p>
                        <span className="status">
                            {before ? 'No event in the last 30 minutes' : 'Waiting for the first event'}
                        </span>
                        <span>
                            Open{' '}
                            <a href={'https://' + domain} target="_blank" rel="noreferrer">
                                {domain}
                            </a>{' '}
                            in a browser.
                            {before && <> The latest came in the hour from {formatMoment(before)}.</>}
                        </span>
                    </p>
                )}
                <Link className={arrival || before ? 'control primary' : 'control'} href={dashboard}>
                    Open dashboard
                    <ArrowRight />
                </Link>
            </div>
            <p className="panel-foot">
                {waiting ? 'Checking every few seconds. ' : ''}You can come back here any time from Settings.
            </p>
        </Panel>
    );
}
