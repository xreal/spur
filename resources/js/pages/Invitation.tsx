import { Form, Link, usePage } from '@inertiajs/react';
import { Check, LogIn } from 'lucide-react';
import CardPage from '@/components/CardPage';
import Field from '@/components/Field';

type Props =
    | { state: 'withdrawn' }
    | {
          state: 'open' | 'accepted' | 'expired';
          team: string;
          /** Empty once the inviter has left the team. */
          inviter: string;
          email: string;
          role: 'admin' | 'member';
          /** Who opened an open invitation; a guest with an account was sent to sign in instead. */
          account?: 'new' | 'yours' | 'other';
          signedInAs?: string;
      };

// The page behind an invitation email. Each state says plainly what the link can still do.
export default function Invitation(props: Props) {
    // The signed URL of this page, which the answer is posted back to.
    const { url } = usePage();
    if (props.state === 'withdrawn') {
        return (
            <CardPage
                title="This invitation was withdrawn"
                intro="Ask whoever invited you for a new one if you still want to join."
            />
        );
    }

    const { state, team, inviter, email, role, account, signedInAs } = props;
    const from = inviter ? inviter + ' of ' + team : team;
    if (state === 'accepted') {
        return (
            <CardPage title={'You joined ' + team} intro={`This invitation for ${email} is accepted.`}>
                <Link href="/admin" className="control primary">
                    Open the dashboard
                </Link>
            </CardPage>
        );
    }
    if (state === 'expired') {
        return (
            <CardPage
                title="This invitation expired"
                intro={`Invitations work for 7 days. Ask ${from} to send it again; the new email holds a fresh link.`}
            />
        );
    }

    return (
        <CardPage
            title={'Join ' + team}
            intro={`${inviter ? inviter + ' invites you' : 'You are invited'} to see the shops of ${team} as ${role === 'admin' ? 'an admin' : 'a member'}.`}
        >
            {account === 'other' ? (
                <p className="card-note" role="status">
                    You are signed in as {signedInAs}, but this invitation is for {email}. Sign out, then open the link
                    from the email again.
                </p>
            ) : account === 'yours' ? (
                <Form action={url} method="post" className="card-form">
                    {({ processing }) => (
                        <button type="submit" className="control primary" disabled={processing}>
                            <Check />
                            Join {team}
                        </button>
                    )}
                </Form>
            ) : (
                <Form
                    action={url}
                    method="post"
                    className="card-form"
                    resetOnError={['password', 'password_confirmation']}
                >
                    {({ errors, processing }) => (
                        <>
                            <Field label="Email" hint="The invitation is for this address.">
                                <input value={email} readOnly autoComplete="username" />
                            </Field>
                            <Field label="Your name" error={errors.name}>
                                <input name="name" maxLength={255} required autoComplete="name" />
                            </Field>
                            <Field label="Password" error={errors.password} hint="At least 8 characters.">
                                <input name="password" type="password" required autoComplete="new-password" />
                            </Field>
                            <Field label="Password again" error={errors.password_confirmation}>
                                <input
                                    name="password_confirmation"
                                    type="password"
                                    required
                                    autoComplete="new-password"
                                />
                            </Field>
                            {errors.email && (
                                <p className="card-note" role="alert">
                                    {errors.email}
                                </p>
                            )}
                            <button type="submit" className="control primary" disabled={processing}>
                                <LogIn />
                                Create account and join
                            </button>
                        </>
                    )}
                </Form>
            )}
        </CardPage>
    );
}
