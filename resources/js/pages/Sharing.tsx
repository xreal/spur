import { Form, Head, router } from '@inertiajs/react';
import { Link2, Plus } from 'lucide-react';
import { useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import { navigation } from '@/admin/navigation';
import type { AdminProps } from '@/admin/scope';
import CopyButton from '@/components/CopyButton';
import Field from '@/components/Field';
import Panel, { PanelMessage } from '@/components/Panel';

type ShareLink = { id: number; url: string; screens: string[]; expiresAt: string | null; createdAt: string };

type Props = AdminProps & {
    links: ShareLink[];
    /** The screens a link may open, by name; the overview's is "overview". */
    screens: string[];
    /** The days a new link may live; 0 keeps it until revoked. */
    lifetimes: number[];
    maxLinks: number;
};

const day = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' });

const screenLabel = (name: string) =>
    navigation.flatMap((group) => group.screens).find((s) => s.path === (name === 'overview' ? '' : name))?.label ??
    name;

const lifetimeLabel = (days: number) =>
    days === 0 ? 'Until revoked' : days === 365 ? 'For a year' : `For ${days} days`;

// Share links open chosen screens of the shop to people outside the team, read only and without an account: an agency,
// an investor, a screen on the office wall. Anyone holding a link sees what it shows, so revoking is one click.
export default function Sharing({ site, base, links, screens, lifetimes, maxLinks }: Props) {
    return (
        <main className="content sharing">
            <Head title={'Sharing · ' + site.name} />
            <div className="page-heading">
                <p className="summary">
                    <strong>Share screens read only.</strong> Whoever holds a link sees the screens it names for{' '}
                    {site.name}, with the period picker, but nothing else: no other shop, no settings, no way to change
                    anything.
                </p>
            </div>
            <Panel title="Share links" className="share-links">
                {links.length ? (
                    <ul className="share-list">
                        {links.map((link) => (
                            <ShareRow key={link.id} link={link} revoke={() => revoke(base, link)} />
                        ))}
                    </ul>
                ) : (
                    <PanelMessage>No share links yet. Only the team sees this shop.</PanelMessage>
                )}
            </Panel>
            {links.length < maxLinks && (
                <Panel title="New share link" className="share-new">
                    <Form
                        action={base + '/share-links'}
                        method="post"
                        options={{ only: ['links', 'errors'], preserveScroll: true }}
                        transform={(data) => ({ ...data, days: Number(data.days) })}
                        resetOnSuccess
                        className="share-form"
                    >
                        {({ errors, processing }) => (
                            <>
                                <fieldset className="share-screens">
                                    <legend>Screens</legend>
                                    {screens.map((name) => (
                                        <label key={name} className="field-check">
                                            <input
                                                type="checkbox"
                                                name="screens[]"
                                                value={name}
                                                defaultChecked={name === 'overview'}
                                            />
                                            <span>{screenLabel(name)}</span>
                                        </label>
                                    ))}
                                    {(errors.screens || errors['screens.0']) && (
                                        <small role="alert">{errors.screens || errors['screens.0']}</small>
                                    )}
                                </fieldset>
                                <Field label="Expires" error={errors.days}>
                                    <select name="days" defaultValue="0">
                                        {lifetimes.map((days) => (
                                            <option key={days} value={days}>
                                                {lifetimeLabel(days)}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                                <footer>
                                    <button type="submit" className="control primary" disabled={processing}>
                                        <Plus />
                                        Create link
                                    </button>
                                </footer>
                            </>
                        )}
                    </Form>
                </Panel>
            )}
        </main>
    );
}
Sharing.layout = adminLayout;

function revoke(base: string, link: ShareLink) {
    router.delete(`${base}/share-links/${link.id}`, { only: ['links'], preserveScroll: true });
}

function ShareRow({ link, revoke }: { link: ShareLink; revoke: () => void }) {
    const [revoking, setRevoking] = useState(false);
    const embed = `<iframe src="${link.url}" width="100%" height="900" style="border:0" loading="lazy"></iframe>`;
    return (
        <li className="share-row">
            <Link2 className="share-icon" aria-hidden />
            <div className="share-detail">
                <code className="share-url">{link.url}</code>
                <span>
                    {link.screens.map(screenLabel).join(', ')} ·{' '}
                    {link.expiresAt ? 'expires ' + day.format(Date.parse(link.expiresAt)) : 'until revoked'} · made{' '}
                    {day.format(Date.parse(link.createdAt))}
                </span>
                <details className="share-embed">
                    <summary>Embed on another site</summary>
                    <code>{embed}</code>
                </details>
            </div>
            <div className="actions">
                <CopyButton text={link.url} label="Copy link" />
                {revoking ? (
                    <span className="confirm-delete" role="group" aria-label="Revoke this link?">
                        <button type="button" className="control danger" onClick={revoke}>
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
