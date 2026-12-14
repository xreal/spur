import { Form, Head, router } from '@inertiajs/react';
import { Send, UserPlus, X } from 'lucide-react';
import { useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import type { AdminProps } from '@/admin/scope';
import CopyButton from '@/components/CopyButton';
import Field from '@/components/Field';
import Panel, { PanelMessage } from '@/components/Panel';

type Role = 'admin' | 'member';
type Member = { id: number; name: string; email: string; role: Role };
/** An open invitation with the signed link its email carries, which admins may copy and send themselves. */
type Invitation = { id: number; email: string; role: Role; expiresAt: string; expired: boolean; link: string };

type Props = AdminProps & {
    /** The organization whose members see every one of its sites. */
    team: string;
    members: Member[];
    /** The signed-in member's id. */
    you: number;
    /** Open invitations, for admins only. */
    invitations?: Invitation[];
    /** For admins: whether this server sends email at all; without, they send the links themselves. */
    sendsEmail?: boolean;
    status?: string;
    errors: Record<string, string>;
};

const roles: Record<Role, { label: string; hint: string }> = {
    admin: {
        label: 'Admin',
        hint: 'Also adds sites, changes their settings and alert channels, and manages the team.',
    },
    member: { label: 'Member', hint: 'Sees every site of the team.' },
};

const day = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric' });

export default function Team({ site, manages, team, members, you, invitations, sendsEmail, status, errors }: Props) {
    const admins = members.filter((member) => member.role === 'admin').length;
    return (
        <main className="content team">
            <Head title={'Team · ' + site.name} />
            <div className="page-heading">
                <p className="summary">
                    <strong>{team}</strong> ·{' '}
                    {members.length === 1 ? 'one member, who sees' : members.length + ' members, who see'} all of its
                    sites.
                </p>
            </div>
            {status && (
                <p className="settings-status" role="status">
                    {status}
                </p>
            )}
            <Panel title="Members" className="members">
                {(errors.role || errors.member) && (
                    <p className="team-error" role="alert">
                        {errors.role ?? errors.member}
                    </p>
                )}
                <ul className="people">
                    {members.map((member) => (
                        <MemberRow
                            key={member.id}
                            member={member}
                            you={member.id === you}
                            lastAdmin={member.role === 'admin' && admins === 1}
                            url={manages ? `/admin/${site.id}/members/${member.id}` : undefined}
                        />
                    ))}
                </ul>
            </Panel>
            {manages && invitations && (
                <>
                    <Panel title="Invite someone" className="invite">
                        <Form
                            action={`/admin/${site.id}/invitations`}
                            method="post"
                            options={{ preserveScroll: true }}
                            resetOnSuccess
                            className="settings-form"
                        >
                            {({ errors, processing }) => (
                                <InviteFields errors={errors} processing={processing} sendsEmail={sendsEmail ?? true} />
                            )}
                        </Form>
                    </Panel>
                    <Panel title="Open invitations" className="invitations">
                        {invitations.length ? (
                            <ul className="people">
                                {invitations.map((invitation) => (
                                    <InvitationRow
                                        key={invitation.id}
                                        invitation={invitation}
                                        url={`/admin/${site.id}/invitations/${invitation.id}`}
                                        sendsEmail={sendsEmail ?? true}
                                    />
                                ))}
                            </ul>
                        ) : (
                            <PanelMessage>No open invitation. Accepted ones show up as members.</PanelMessage>
                        )}
                    </Panel>
                </>
            )}
        </main>
    );
}
Team.layout = adminLayout;

function InviteFields({
    errors,
    processing,
    sendsEmail,
}: {
    errors: Record<string, string>;
    processing: boolean;
    sendsEmail: boolean;
}) {
    const [role, setRole] = useState<Role>('member');
    return (
        <>
            <div className="field-row">
                <Field label="Email" error={errors.email}>
                    <input
                        name="email"
                        type="email"
                        inputMode="email"
                        autoComplete="off"
                        maxLength={255}
                        required
                        placeholder="colleague@shop.com"
                    />
                </Field>
                <Field label="Role" error={errors.role} hint={roles[role].hint}>
                    <select name="role" value={role} onChange={(event) => setRole(event.target.value as Role)}>
                        {Object.entries(roles).map(([value, { label }]) => (
                            <option key={value} value={value}>
                                {label}
                            </option>
                        ))}
                    </select>
                </Field>
            </div>
            <footer>
                <small>
                    {sendsEmail
                        ? 'The email holds a link that works for 7 days.'
                        : 'Email is not set up on this server, so copy the link and send it yourself. It works for 7 days.'}
                </small>
                <button type="submit" className="control primary" disabled={processing}>
                    <UserPlus />
                    {sendsEmail ? 'Send invitation' : 'Create invitation'}
                </button>
            </footer>
        </>
    );
}

function MemberRow({
    member,
    you,
    lastAdmin,
    url,
}: {
    member: Member;
    you: boolean;
    lastAdmin: boolean;
    /** Only admins change roles and remove members. */
    url?: string;
}) {
    const [removing, setRemoving] = useState(false);
    const visit = { preserveScroll: true };
    return (
        <li className="person">
            <div className="person-name">
                <strong>
                    {member.name}
                    {you && <span className="you"> · you</span>}
                </strong>
                <span>{member.email}</span>
            </div>
            {url ? (
                <div className="actions">
                    <select
                        className="control"
                        aria-label={'Role of ' + member.name}
                        value={member.role}
                        disabled={lastAdmin}
                        title={lastAdmin ? 'The team’s only admin stays an admin.' : undefined}
                        onChange={(event) => router.put(url, { role: event.target.value }, visit)}
                    >
                        {Object.entries(roles).map(([value, { label }]) => (
                            <option key={value} value={value}>
                                {label}
                            </option>
                        ))}
                    </select>
                    {removing ? (
                        <span className="confirm-delete" role="group" aria-label={'Remove ' + member.name + '?'}>
                            <button type="button" className="control danger" onClick={() => router.delete(url, visit)}>
                                {you ? 'Leave team' : 'Remove'}
                            </button>
                            <button type="button" className="control" onClick={() => setRemoving(false)}>
                                Keep
                            </button>
                        </span>
                    ) : (
                        <button
                            type="button"
                            className="icon"
                            aria-label={you ? 'Leave the team' : 'Remove ' + member.name}
                            title={lastAdmin ? 'The team’s only admin can’t leave.' : you ? 'Leave team' : 'Remove'}
                            disabled={lastAdmin}
                            onClick={() => setRemoving(true)}
                        >
                            <X />
                        </button>
                    )}
                </div>
            ) : (
                <span className="person-role">{roles[member.role].label}</span>
            )}
        </li>
    );
}

function InvitationRow({ invitation, url, sendsEmail }: { invitation: Invitation; url: string; sendsEmail: boolean }) {
    const visit = { preserveScroll: true };
    return (
        <li className="person">
            <div className="person-name">
                <strong>{invitation.email}</strong>
                <span>
                    {roles[invitation.role].label} ·{' '}
                    {invitation.expired ? (
                        <span className="status" data-tone="warning">
                            Expired
                        </span>
                    ) : (
                        'link works until ' + day.format(Date.parse(invitation.expiresAt))
                    )}
                </span>
            </div>
            <div className="actions">
                <CopyButton text={invitation.link} label="Copy link" />
                <button type="button" className="control" onClick={() => router.post(url + '/resend', {}, visit)}>
                    <Send />
                    {sendsEmail ? 'Send again' : 'Renew'}
                </button>
                <button
                    type="button"
                    className="icon"
                    aria-label={'Withdraw the invitation for ' + invitation.email}
                    title="Withdraw"
                    onClick={() => router.delete(url, visit)}
                >
                    <X />
                </button>
            </div>
        </li>
    );
}
