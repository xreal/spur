import { Form, Head, router, usePage } from '@inertiajs/react';
import { KeyRound, Plus } from 'lucide-react';
import { useState } from 'react';
import { accountLayout } from '@/account/AccountLayout';
import CopyButton from '@/components/CopyButton';
import Field from '@/components/Field';
import Panel, { PanelMessage } from '@/components/Panel';

type Key = {
    id: number;
    name: string;
    /** Whether the key may import figures into the sites its user manages; every key reads. */
    canImport: boolean;
    lastUsedAt: string | null;
    expiresAt: string | null;
    createdAt: string;
};

type Props = {
    keys: Key[];
    /** The days a new key may live; 0 keeps it until revoked. */
    lifetimes: number[];
    maxKeys: number;
    requestsPerMinute: number;
};

const day = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' });

const lifetimeLabel = (days: number) =>
    days === 0 ? 'Until revoked' : days === 365 ? 'For a year' : `For ${days} days`;

// The keys a user's scripts and AI assistants read the shop with.
export default function ApiKeys({ keys, lifetimes, maxKeys, requestsPerMinute }: Props) {
    const { flash } = usePage();
    const token = flash.token as { id: number; value: string } | undefined;
    const origin = location.origin;
    return (
        <main className="content account api-keys">
            <Head title="API keys" />
            <header>
                <p>
                    A key reads every shop you can see, through the API and from AI assistants over MCP. It changes
                    nothing, unless you make it to import ad spend, unit costs and targets into the shops you manage.
                    Each key may ask {requestsPerMinute} times a minute.
                </p>
            </header>
            {token && (
                <section className="panel api-key-new" aria-label="Your new key">
                    <p>
                        <strong>Copy your new key now.</strong> It is shown only this once; afterwards only its
                        fingerprint stays.
                    </p>
                    <div className="api-key-token">
                        <code>{token.value}</code>
                        <CopyButton text={token.value} />
                    </div>
                </section>
            )}
            <Panel title="Keys">
                {keys.length ? (
                    <ul className="share-list">
                        {keys.map((key) => (
                            <KeyRow key={key.id} apiKey={key} />
                        ))}
                    </ul>
                ) : (
                    <PanelMessage>No keys yet.</PanelMessage>
                )}
            </Panel>
            {keys.length < maxKeys && (
                <Panel title="New key">
                    <Form
                        action="/account/api-keys"
                        method="post"
                        options={{ preserveScroll: true }}
                        transform={(data) => ({ ...data, days: Number(data.days), canImport: data.canImport === 'on' })}
                        resetOnSuccess
                        className="share-form"
                    >
                        {({ errors, processing }) => (
                            <>
                                <div className="field-row">
                                    <Field label="Name" error={errors.name} hint="Where the key is used.">
                                        <input name="name" maxLength={64} required placeholder="Claude Desktop" />
                                    </Field>
                                    <Field label="Expires" error={errors.days}>
                                        <select name="days" defaultValue="90">
                                            {lifetimes.map((days) => (
                                                <option key={days} value={days}>
                                                    {lifetimeLabel(days)}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                </div>
                                <label className="field-check">
                                    <input type="checkbox" name="canImport" />
                                    <span>
                                        May import data into the shops you manage, such as a nightly ad spend sync
                                    </span>
                                </label>
                                <footer>
                                    <button type="submit" className="control primary" disabled={processing}>
                                        <Plus />
                                        Create key
                                    </button>
                                </footer>
                            </>
                        )}
                    </Form>
                </Panel>
            )}
            <Panel title="Use a key">
                <div className="api-key-usage">
                    <p>Ask the API with the key as a bearer token:</p>
                    <code>{`curl -H "Authorization: Bearer $KEY" ${origin}/api/v1/sites`}</code>
                    <p>Or add the shop to Claude Code as an MCP server:</p>
                    <code>{`claude mcp add --transport http shop ${origin}/mcp --header "Authorization: Bearer $KEY"`}</code>
                </div>
            </Panel>
        </main>
    );
}

function KeyRow({ apiKey }: { apiKey: Key }) {
    const [revoking, setRevoking] = useState(false);
    const expired = apiKey.expiresAt !== null && Date.parse(apiKey.expiresAt) <= Date.now();
    return (
        <li className="share-row">
            <KeyRound className="share-icon" aria-hidden />
            <div className="share-detail">
                <strong>{apiKey.name}</strong>
                <span>
                    {apiKey.canImport ? 'reads and imports · ' : 'reads · '}
                    {apiKey.lastUsedAt ? 'last used ' + day.format(Date.parse(apiKey.lastUsedAt)) : 'never used'} ·{' '}
                    {apiKey.expiresAt
                        ? (expired ? 'expired ' : 'expires ') + day.format(Date.parse(apiKey.expiresAt))
                        : 'until revoked'}{' '}
                    · made {day.format(Date.parse(apiKey.createdAt))}
                </span>
            </div>
            <div className="actions">
                {revoking ? (
                    <span className="confirm-delete" role="group" aria-label={'Revoke ' + apiKey.name + '?'}>
                        <button
                            type="button"
                            className="control danger"
                            onClick={() => router.delete('/account/api-keys/' + apiKey.id, { preserveScroll: true })}
                        >
                            Revoke
                        </button>
                        <button type="button" className="control" onClick={() => setRevoking(false)}>
                            Keep
                        </button>
                    </span>
                ) : (
                    <button type="button" className="control" onClick={() => setRevoking(true)}>
                        Revoke
                    </button>
                )}
            </div>
        </li>
    );
}

ApiKeys.layout = accountLayout;
