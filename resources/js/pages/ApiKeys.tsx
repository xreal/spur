import { Form, Head, router, usePage } from '@inertiajs/react';
import { KeyRound, Plus } from 'lucide-react';
import { accountLayout } from '@/account/AccountLayout';
import ConfirmDelete from '@/components/ConfirmDelete';
import CopyButton from '@/components/CopyButton';
import Field from '@/components/Field';
import LifetimeField from '@/components/LifetimeField';
import PageHeading from '@/components/PageHeading';
import Panel, { PanelMessage } from '@/components/Panel';
import Row from '@/components/Row';
import { formatDate } from '@/lib/format';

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

// The keys a user's scripts and AI assistants read the shop with.
export default function ApiKeys({ keys, lifetimes, maxKeys, requestsPerMinute }: Props) {
    const { flash } = usePage();
    const token = flash.token as { id: number; value: string } | undefined;
    const origin = location.origin;
    return (
        <main className="content narrow">
            <Head title="API keys" />
            <PageHeading
                summary={
                    <>
                        A key reads every shop you can see, through the API and from AI assistants over MCP. It changes
                        nothing, unless you make it to import ad spend, unit costs and targets into the shops you
                        manage. Each key may ask {requestsPerMinute} times a minute.
                    </>
                }
            />
            {token && (
                <section className="panel new-key" aria-label="Your new key">
                    <p>
                        <strong>Copy your new key now.</strong> It is shown only this once; afterwards only its
                        fingerprint stays.
                    </p>
                    <div>
                        <code className="code-block">{token.value}</code>
                        <CopyButton text={token.value} />
                    </div>
                </section>
            )}
            <Panel title="Keys">
                {keys.length ? (
                    <ul className="rows">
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
                        className="form"
                    >
                        {({ errors, processing }) => (
                            <>
                                <div className="field-row">
                                    <Field label="Name" error={errors.name} hint="Where the key is used.">
                                        <input name="name" maxLength={64} required placeholder="Claude Desktop" />
                                    </Field>
                                    <LifetimeField lifetimes={lifetimes} defaultDays={90} error={errors.days} />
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
                <div className="copyable">
                    <p className="panel-note">Ask the API with the key as a bearer token:</p>
                    <code className="code-block">{`curl -H "Authorization: Bearer $KEY" ${origin}/api/v1/sites`}</code>
                    <p className="panel-note">Or add the shop to Claude Code as an MCP server:</p>
                    <code className="code-block">{`claude mcp add --transport http shop ${origin}/mcp --header "Authorization: Bearer $KEY"`}</code>
                </div>
            </Panel>
        </main>
    );
}

function KeyRow({ apiKey }: { apiKey: Key }) {
    const expired = apiKey.expiresAt !== null && Date.parse(apiKey.expiresAt) <= Date.now();
    const detail = [
        apiKey.canImport ? 'reads and imports' : 'reads',
        apiKey.lastUsedAt ? 'last used ' + formatDate(apiKey.lastUsedAt) : 'never used',
        apiKey.expiresAt ? (expired ? 'expired ' : 'expires ') + formatDate(apiKey.expiresAt) : 'until revoked',
        'made ' + formatDate(apiKey.createdAt),
    ].join(' · ');
    return (
        <Row
            icon={KeyRound}
            title={apiKey.name}
            detail={detail}
            actions={
                <ConfirmDelete
                    question={'Revoke ' + apiKey.name + '?'}
                    action="Revoke"
                    onConfirm={() => router.delete('/account/api-keys/' + apiKey.id, { preserveScroll: true })}
                >
                    {(ask) => (
                        <button type="button" className="control" onClick={ask}>
                            Revoke
                        </button>
                    )}
                </ConfirmDelete>
            }
        />
    );
}

ApiKeys.layout = accountLayout;
