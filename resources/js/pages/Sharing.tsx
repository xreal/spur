import { Form, Head, router } from '@inertiajs/react';
import { Link2, Plus } from 'lucide-react';
import { adminLayout } from '@/admin/AdminShell';
import { navigation } from '@/admin/navigation';
import type { AdminProps } from '@/admin/scope';
import ConfirmDelete from '@/components/ConfirmDelete';
import CopyButton from '@/components/CopyButton';
import LifetimeField from '@/components/LifetimeField';
import PageHeading from '@/components/PageHeading';
import Panel, { PanelMessage } from '@/components/Panel';
import Row from '@/components/Row';
import { formatDate } from '@/lib/format';

type ShareLink = { id: number; url: string; screens: string[]; expiresAt: string | null; createdAt: string };

type Props = AdminProps & {
    links: ShareLink[];
    /** The screens a link may open, by name; the overview's is "overview". */
    screens: string[];
    /** The days a new link may live; 0 keeps it until revoked. */
    lifetimes: number[];
    maxLinks: number;
};

const screenLabel = (name: string) =>
    navigation.flatMap((group) => group.screens).find((s) => s.path === (name === 'overview' ? '' : name))?.label ??
    name;

// Share links open chosen screens of the shop to people outside the team, read only and without an account: an agency,
// an investor, a screen on the office wall. Anyone holding a link sees what it shows, so revoking is one click.
export default function Sharing({ site, base, links, screens, lifetimes, maxLinks }: Props) {
    return (
        <main className="content narrow">
            <Head title={'Sharing · ' + site.name} />
            <PageHeading
                summary={
                    <>
                        <strong>Share screens read only.</strong> Whoever holds a link sees the screens it names for{' '}
                        {site.name}, with the period picker, but nothing else: no other shop, no settings, no way to
                        change anything.
                    </>
                }
            />
            <Panel title="Share links">
                {links.length ? (
                    <ul className="rows">
                        {links.map((link) => (
                            <ShareRow key={link.id} link={link} revoke={() => revoke(base, link)} />
                        ))}
                    </ul>
                ) : (
                    <PanelMessage>No share links yet. Only the team sees this shop.</PanelMessage>
                )}
            </Panel>
            {links.length < maxLinks && (
                <Panel title="New share link">
                    <Form
                        action={base + '/share-links'}
                        method="post"
                        options={{ only: ['links', 'errors'], preserveScroll: true }}
                        transform={(data) => ({ ...data, days: Number(data.days) })}
                        resetOnSuccess
                        className="form"
                    >
                        {({ errors, processing }) => (
                            <>
                                <fieldset className="screen-choice">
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
                                        <p className="error" role="alert">
                                            {errors.screens || errors['screens.0']}
                                        </p>
                                    )}
                                </fieldset>
                                <LifetimeField lifetimes={lifetimes} defaultDays={0} error={errors.days} />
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
    const embed = `<iframe src="${link.url}" width="100%" height="900" style="border:0" loading="lazy"></iframe>`;
    return (
        <Row
            icon={Link2}
            title={<code>{link.url}</code>}
            detail={[
                link.screens.map(screenLabel).join(', '),
                link.expiresAt ? 'expires ' + formatDate(link.expiresAt) : 'until revoked',
                'made ' + formatDate(link.createdAt),
            ].join(' · ')}
            actions={
                <>
                    <CopyButton text={link.url} label="Copy link" />
                    <ConfirmDelete question="Revoke this link?" action="Revoke" onConfirm={revoke}>
                        {(ask) => (
                            <button type="button" className="control" onClick={ask}>
                                Revoke
                            </button>
                        )}
                    </ConfirmDelete>
                </>
            }
        >
            <details className="disclosure">
                <summary>Embed on another site</summary>
                <code className="code-block">{embed}</code>
            </details>
        </Row>
    );
}
