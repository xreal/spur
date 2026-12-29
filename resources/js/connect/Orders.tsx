import { Form, router } from '@inertiajs/react';
import { Download } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import ConfirmDelete from '@/components/ConfirmDelete';
import Copyable, { CopyInput } from '@/components/Copyable';
import Field from '@/components/Field';
import Panel from '@/components/Panel';
import Segmented from '@/components/Segmented';

export type ShopSystem = 'shopify' | 'shopware' | 'orbcart' | 'orders';

/** How one shop system sends the site its orders. */
export type Shop = {
    url: string;
    connected: boolean;
    /** The key set OrbCart's signatures are checked against. */
    jwks?: string;
    /** What the shop signs with, for admins only and never Shopify's own. */
    secret?: string;
};

type Props = {
    siteId: number;
    manages: boolean;
    shops: Record<ShopSystem, Shop>;
    /** The part of a shopify.app.toml that subscribes to the figures alone. */
    shopifyApp: string;
};

const systems: { value: ShopSystem; label: string }[] = [
    { value: 'shopify', label: 'Shopify' },
    { value: 'shopware', label: 'Shopware' },
    { value: 'orbcart', label: 'OrbCart' },
    { value: 'orders', label: 'Other shop' },
];

/** Connects the orders of whichever system the shop runs on. It opens on the one connected already. */
export default function Orders({ siteId, manages, shops, shopifyApp }: Props) {
    const [system, setSystem] = useState<ShopSystem>(
        () => systems.find(({ value }) => shops[value].connected)?.value ?? 'shopify',
    );
    const shop = shops[system];
    const action = `/admin/${siteId}/${system === 'orbcart' ? 'orbcart' : 'shops/' + system}`;

    return (
        <Panel
            title="Connect orders"
            aside={<Segmented label="Shop system" options={systems} value={system} onChange={setSystem} />}
        >
            <p className="panel-lead">
                Revenue comes only from signed server events, never from the browser. Only amounts are kept, never a
                name, an email or an address.
            </p>
            {!manages ? (
                <p className="panel-message">An admin of the team connects the orders.</p>
            ) : system === 'shopify' ? (
                <Shopify shop={shop} action={action} app={shopifyApp} />
            ) : system === 'shopware' ? (
                <Shopware shop={shop} action={action} plugin={`/admin/${siteId}/shopware-plugin`} />
            ) : system === 'orbcart' ? (
                <OrbCart shop={shop} action={action} />
            ) : (
                <OtherShop shop={shop} action={action} />
            )}
        </Panel>
    );
}

type ConnectionProps = { shop: Shop; action: string };

function Shopify({ shop, action, app }: ConnectionProps & { app: string }) {
    return (
        <>
            <Form key="shopify" action={action} method="put" options={{ preserveScroll: true }} className="form">
                {({ errors, processing }) => (
                    <>
                        <Field
                            label="Webhook URL"
                            hint="In Shopify under Settings, Notifications, Webhooks, create three webhooks in JSON with this URL: Order creation, Order cancellation and Refund create."
                        >
                            <CopyInput value={shop.url} />
                        </Field>
                        <Field
                            label="Signing secret"
                            error={errors.secret}
                            hint="Shopify shows it below its list of webhooks."
                        >
                            <input
                                name="secret"
                                type="password"
                                required
                                maxLength={255}
                                autoComplete="off"
                                placeholder={shop.connected ? 'Saved. Enter a new one to replace it.' : undefined}
                            />
                        </Field>
                        <footer>
                            <Disconnect shop={shop} action={action} />
                            <button type="submit" className="control primary" disabled={processing}>
                                {shop.connected ? 'Replace secret' : 'Connect Shopify'}
                            </button>
                        </footer>
                    </>
                )}
            </Form>
            <details className="disclosure">
                <summary>Keep the buyer out of what Shopify sends</summary>
                <Copyable text={app} label="Copy configuration">
                    Webhooks made in Shopify’s settings carry the whole order, and the buyer in it is dropped on
                    arrival. An app of your own sends only these figures: add this to its <code>shopify.app.toml</code>,
                    install it in the store and enter its client secret above instead.
                </Copyable>
            </details>
            <p className="panel-foot">
                Shopify’s checkout doesn’t run the script, so orders aren’t matched to visits: conversion rate and
                revenue by channel stay empty. Orders edited after they were placed keep their first amount.
            </p>
        </>
    );
}

function Shopware({ shop, action, plugin }: ConnectionProps & { plugin: string }) {
    if (!shop.connected)
        return (
            <ConnectFirst action={action} label="Connect Shopware">
                A small plugin for Shopware 6.5 to 6.7 sends the amounts of every order, cancellation and refund, and
                adds the script to the storefront.
            </ConnectFirst>
        );
    return (
        <div className="form">
            <p className="panel-note">
                Upload the plugin in Shopware under Extensions, My extensions, and activate it. It is already set up for
                this site. It contains the signing secret, so share it with nobody else.
            </p>
            <footer>
                <Disconnect shop={shop} action={action} />
                <a className="control primary" href={plugin} download>
                    <Download />
                    Download plugin
                </a>
            </footer>
        </div>
    );
}

function OtherShop({ shop, action }: ConnectionProps) {
    if (!shop.connected || !shop.secret)
        return (
            <ConnectFirst action={action} label="Create signing secret">
                Any shop can send its orders from its own code: one small signed message for each order, refund and
                cancellation.
            </ConnectFirst>
        );
    return (
        <>
            <div className="form">
                <Field label="Webhook URL" hint="Your shop’s server posts each message here.">
                    <CopyInput value={shop.url} />
                </Field>
                <Field
                    label="Signing secret"
                    hint="Sign with any Standard Webhooks library. Retries keep their webhook-id, so each message counts once."
                >
                    <CopyInput value={shop.secret} />
                </Field>
            </div>
            <Copyable text={orderExample} label="Copy example">
                Amounts are in cents. <code>type</code> is <code>order</code>, <code>refund</code> or{' '}
                <code>cancellation</code>. <code>shipping</code> and <code>discount</code> exclude tax. Any other field
                is refused.
            </Copyable>
            <div className="form">
                <footer>
                    <Disconnect shop={shop} action={action} />
                </footer>
            </div>
        </>
    );
}

const orderExample = JSON.stringify(
    {
        type: 'order',
        order: '10042',
        time: '2026-12-15T10:00:00Z',
        currency: 'EUR',
        total: 11900,
        tax: 1900,
        shipping: 500,
        discount: 0,
    },
    null,
    2,
);

function OrbCart({ shop, action }: ConnectionProps) {
    return (
        <Form
            key="orbcart"
            action={action}
            method="put"
            transform={(data) => ({ jwks: data.jwks || null })}
            options={{ preserveScroll: true }}
            className="form"
        >
            {({ errors, processing }) => (
                <>
                    <Field label="Webhook URL" hint="Enter it in OrbCart as the endpoint of order and refund events.">
                        <CopyInput value={shop.url} />
                    </Field>
                    <Field
                        label="Key set (JWKS) URL"
                        error={errors.jwks}
                        hint="Orders count only once their signature checks out against this key set. Leave it empty to take no OrbCart orders."
                    >
                        <input
                            name="jwks"
                            type="url"
                            defaultValue={shop.jwks ?? ''}
                            maxLength={2048}
                            placeholder="https://shop.com/.well-known/jwks.json"
                            spellCheck={false}
                        />
                    </Field>
                    <footer>
                        <button type="submit" className="control primary" disabled={processing}>
                            Save
                        </button>
                    </footer>
                </>
            )}
        </Form>
    );
}

// What the system sends, and the one button that makes its signing secret.
function ConnectFirst({ action, label, children }: { action: string; label: string; children: ReactNode }) {
    return (
        <Form key={action} action={action} method="put" options={{ preserveScroll: true }} className="form">
            {({ processing }) => (
                <>
                    <p className="panel-note">{children}</p>
                    <footer>
                        <button type="submit" className="control primary" disabled={processing}>
                            {label}
                        </button>
                    </footer>
                </>
            )}
        </Form>
    );
}

function Disconnect({ shop, action }: ConnectionProps) {
    if (!shop.connected) return null;
    return (
        <div>
            <ConfirmDelete
                question="Take no more orders from this shop?"
                action="Disconnect"
                onConfirm={() => router.delete(action, { preserveScroll: true })}
            >
                {(ask) => (
                    <button type="button" className="control" onClick={ask}>
                        Disconnect
                    </button>
                )}
            </ConfirmDelete>
        </div>
    );
}
