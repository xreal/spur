import { Form, Head, Link, usePoll } from '@inertiajs/react';
import { ArrowRight } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import type { AdminProps } from '@/admin/scope';
import CopyButton from '@/components/CopyButton';
import Field from '@/components/Field';
import Notice from '@/components/Notice';
import PageHeading from '@/components/PageHeading';
import Panel from '@/components/Panel';
import Retry from '@/components/Retry';
import Segmented from '@/components/Segmented';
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
    /** Where OrbCart posts orders, and the key set their signatures are checked against. */
    orbcart: { url: string; jwks: string | null };
    /** Deferred: the start of the latest hour the tracker sent events in, ever. */
    tracking?: { lastHour: string | null };
    /** Deferred and polled until one comes in; null while none did. */
    arrival?: Arrival | null;
    status?: string;
};

type Platform = 'website' | 'orbcommerce';

const platforms: { value: Platform; label: string }[] = [
    { value: 'website', label: 'Any website' },
    { value: 'orbcommerce', label: 'OrbCommerce' },
];

const checkEvery = 3000;

/**
 * A calm checklist from a new site to its first event: install the script, watch for the first event, then, if the
 * shop runs on OrbCart, connect its signed orders. It stays reachable from Settings for a new storefront.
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
    orbcart,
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
            <Orders siteId={site.id} manages={manages} orbcart={orbcart} />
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

// Code to paste somewhere else: shown in full and selectable at once, the copy button beside what it explains.
function Copyable({ text, label, children }: { text: string; label: string; children: ReactNode }) {
    return (
        <div className="copyable">
            <pre className="code-block">{text}</pre>
            <div>
                <p className="panel-note">{children}</p>
                <CopyButton text={text} label={label} />
            </div>
        </div>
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

function Orders({ siteId, manages, orbcart }: { siteId: number; manages: boolean; orbcart: Props['orbcart'] }) {
    return (
        <Panel title="Connect orders" aside={<span className="panel-note">Optional</span>}>
            <p className="panel-lead">
                Revenue comes only from signed server events, never from the browser. OrbCart signs every order and
                refund it sends.
            </p>
            <div className="form">
                <Field label="Webhook URL" hint="Enter it in OrbCart as the endpoint of order and refund events.">
                    <span className="copy-field">
                        <input value={orbcart.url} readOnly onFocus={(event) => event.target.select()} />
                        <CopyButton text={orbcart.url} />
                    </span>
                </Field>
            </div>
            <Form
                action={`/admin/${siteId}/orbcart`}
                method="put"
                transform={(data) => ({ jwks: data.jwks || null })}
                options={{ preserveScroll: true }}
                className="form"
            >
                {({ errors, processing }) => (
                    <fieldset disabled={!manages}>
                        <Field
                            label="Key set (JWKS) URL"
                            error={errors.jwks}
                            hint="Orders count only once their signature checks out against this key set. Leave it empty to take no OrbCart orders."
                        >
                            <input
                                name="jwks"
                                type="url"
                                defaultValue={orbcart.jwks ?? ''}
                                maxLength={2048}
                                placeholder="https://shop.com/.well-known/jwks.json"
                                spellCheck={false}
                            />
                        </Field>
                        {manages ? (
                            <footer>
                                <button type="submit" className="control primary" disabled={processing}>
                                    Save
                                </button>
                            </footer>
                        ) : (
                            <p className="panel-note">An admin of the team connects the orders.</p>
                        )}
                    </fieldset>
                )}
            </Form>
        </Panel>
    );
}
