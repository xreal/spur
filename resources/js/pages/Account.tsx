import { Form, Head, router, usePage } from '@inertiajs/react';
import { Check, KeyRound, LogOut, ShieldCheck, ShieldOff } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { accountLayout } from '@/account/AccountLayout';
import type { AuthProps, SignedIn } from '@/auth/user';
import Field from '@/components/Field';
import Panel from '@/components/Panel';

type TwoFactor = {
    enabled: boolean;
    /** The secret waiting for its first code, while two-factor sign-in is being set up. */
    setup: Setup | null;
    recoveryCodesLeft: number;
};

type Props = AuthProps & { twoFactor: TwoFactor };

export default function Account({ auth, status, twoFactor }: Props) {
    // The route lets only signed-in people through.
    const user = auth.user as SignedIn;
    return (
        <main className="content account">
            <Head title="Account" />
            {status && (
                <p className="account-status" role="status">
                    <Check />
                    {status}
                </p>
            )}
            <Profile user={user} />
            <Password email={user.email} />
            <TwoFactorPanel state={twoFactor} />
            <Panel title="Devices">
                <div className="account-row">
                    <p>Signed in on a shared or lost computer? End every session but this one.</p>
                    <Confirm action="/account/sessions" method="delete" bag="sessions" label="Sign out other devices">
                        <LogOut />
                    </Confirm>
                </div>
            </Panel>
        </main>
    );
}

Account.layout = accountLayout;

function Profile({ user }: { user: SignedIn }) {
    const [email, setEmail] = useState(user.email);
    const changesEmail = email.trim().toLowerCase() !== user.email;
    return (
        <Panel title="Profile">
            <Form
                action="/account/profile"
                method="put"
                errorBag="profile"
                options={{ preserveScroll: true }}
                resetOnSuccess={['current_password']}
                className="account-form"
            >
                {({ errors, processing }) => (
                    <>
                        <Field label="Name" error={errors.name}>
                            <input name="name" defaultValue={user.name} autoComplete="name" maxLength={255} required />
                        </Field>
                        <Field label="Email" error={errors.email} hint="Password reset links go to this address.">
                            <input
                                name="email"
                                type="email"
                                value={email}
                                onChange={(event) => setEmail(event.target.value)}
                                autoComplete="username"
                                maxLength={255}
                                required
                            />
                        </Field>
                        {changesEmail && (
                            <Field
                                label="Current password"
                                error={errors.current_password}
                                hint="A new email address takes your password."
                            >
                                <input
                                    name="current_password"
                                    type="password"
                                    autoComplete="current-password"
                                    required
                                />
                            </Field>
                        )}
                        <footer>
                            <button type="submit" className="control primary" disabled={processing}>
                                Save profile
                            </button>
                        </footer>
                    </>
                )}
            </Form>
        </Panel>
    );
}

// The hidden username tells a password manager whose password changes.
function Password({ email }: { email: string }) {
    return (
        <Panel title="Password">
            <Form
                action="/account/password"
                method="put"
                errorBag="password"
                options={{ preserveScroll: true }}
                resetOnSuccess
                resetOnError
                className="account-form"
            >
                {({ errors, processing }) => (
                    <>
                        <input type="text" name="username" autoComplete="username" value={email} readOnly hidden />
                        <Field label="Current password" error={errors.current_password}>
                            <input name="current_password" type="password" autoComplete="current-password" required />
                        </Field>
                        <div className="field-row">
                            <Field label="New password" error={errors.password} hint="At least 8 characters.">
                                <input
                                    name="password"
                                    type="password"
                                    autoComplete="new-password"
                                    minLength={8}
                                    required
                                />
                            </Field>
                            <Field label="Repeat the new password">
                                <input
                                    name="password_confirmation"
                                    type="password"
                                    autoComplete="new-password"
                                    minLength={8}
                                    required
                                />
                            </Field>
                        </div>
                        <footer>
                            <p className="account-note">Changing it signs you out on your other devices.</p>
                            <button type="submit" className="control primary" disabled={processing}>
                                Change password
                            </button>
                        </footer>
                    </>
                )}
            </Form>
        </Panel>
    );
}

function TwoFactorPanel({ state }: { state: TwoFactor }) {
    const { recoveryCodes } = usePage().flash;
    const codes = Array.isArray(recoveryCodes) ? (recoveryCodes as string[]) : null;

    if (state.setup) {
        return (
            <Panel title="Two-factor sign-in" className="two-factor">
                <TwoFactorSetup setup={state.setup} />
            </Panel>
        );
    }
    if (!state.enabled) {
        return (
            <Panel title="Two-factor sign-in" className="two-factor">
                <div className="account-row">
                    <p>
                        <ShieldOff />
                        Off. Ask for a code from an authenticator app after the password, so a leaked password alone
                        doesn't open the shop's figures.
                    </p>
                    <Confirm action="/account/two-factor" method="post" bag="twoFactor" label="Set up">
                        <ShieldCheck />
                    </Confirm>
                </div>
            </Panel>
        );
    }

    return (
        <Panel title="Two-factor sign-in" className="two-factor">
            {codes && <RecoveryCodes codes={codes} />}
            <div className="account-row">
                <p>
                    <ShieldCheck className="on" />
                    On. Signing in asks for a code from your authenticator app.{' '}
                    {state.recoveryCodesLeft === 1
                        ? '1 recovery code is left.'
                        : `${state.recoveryCodesLeft} recovery codes are left.`}
                </p>
                <div className="actions">
                    <Confirm
                        action="/account/two-factor/recovery-codes"
                        method="post"
                        bag="recoveryCodes"
                        label="New recovery codes"
                    >
                        <KeyRound />
                    </Confirm>
                    <Confirm action="/account/two-factor" method="delete" bag="twoFactor" label="Turn off" danger />
                </div>
            </div>
        </Panel>
    );
}

// The secret in groups of four, as people type it from one screen into another.
const grouped = (secret: string) => secret.match(/.{1,4}/g)?.join(' ') ?? secret;

/** What an authenticator app needs: a code to scan, the link that sets it up on the phone itself, the key to type. */
type Setup = { secret: string; uri: string; qrCode: string };

function TwoFactorSetup({ setup }: { setup: Setup }) {
    return (
        <Form
            action="/account/two-factor/confirm"
            method="post"
            errorBag="twoFactor"
            options={{ preserveScroll: true }}
            resetOnError
            className="account-form"
        >
            {({ errors, processing }) => (
                <>
                    <ol className="setup-steps">
                        <li>
                            Scan this code with your authenticator app:
                            <img
                                className="setup-qr"
                                src={'data:image/svg+xml;utf8,' + encodeURIComponent(setup.qrCode)}
                                width={176}
                                height={176}
                                alt="QR code that adds this account to an authenticator app"
                            />
                            On this phone, open <a href={setup.uri}>the setup link</a> instead. Or add the account by
                            hand with this key:
                            <code className="secret" aria-label="Setup key">
                                {grouped(setup.secret)}
                            </code>
                        </li>
                        <li>Enter the 6-digit code the app shows to turn two-factor sign-in on.</li>
                    </ol>
                    <Field label="Code" error={errors.code}>
                        <input
                            name="code"
                            inputMode="numeric"
                            autoComplete="one-time-code"
                            pattern="[0-9 ]*"
                            maxLength={7}
                            required
                        />
                    </Field>
                    <footer>
                        <button
                            type="button"
                            className="control"
                            onClick={() =>
                                router.delete('/account/two-factor', { preserveScroll: true, errorBag: 'twoFactor' })
                            }
                        >
                            Cancel
                        </button>
                        <button type="submit" className="control primary" disabled={processing}>
                            Turn on
                        </button>
                    </footer>
                </>
            )}
        </Form>
    );
}

function RecoveryCodes({ codes }: { codes: string[] }) {
    return (
        <section className="recovery-codes" aria-label="Recovery codes">
            <p>
                <strong>Save these recovery codes now.</strong> They are shown only this once. Each one signs you in
                once if you lose your phone.
            </p>
            <ol>
                {codes.map((code) => (
                    <li key={code}>
                        <code>{code}</code>
                    </li>
                ))}
            </ol>
            <button
                type="button"
                className="control"
                onClick={() => void navigator.clipboard?.writeText(codes.join('\n'))}
            >
                Copy all
            </button>
        </section>
    );
}

/** An action that takes the current password: a button first, the password field once someone means it. */
function Confirm({
    action,
    method,
    bag,
    label,
    danger = false,
    children,
}: {
    action: string;
    method: 'post' | 'delete';
    bag: string;
    label: string;
    danger?: boolean;
    children?: ReactNode;
}) {
    const [asking, setAsking] = useState(false);
    const style = danger ? 'control danger' : 'control';
    if (!asking) {
        return (
            <button type="button" className={style} onClick={() => setAsking(true)}>
                {children}
                {label}
            </button>
        );
    }

    return (
        <Form
            action={action}
            method={method}
            errorBag={bag}
            options={{ preserveScroll: true }}
            resetOnError
            onSuccess={() => setAsking(false)}
            className="confirm-password"
        >
            {({ errors, processing }) => (
                <>
                    <Field label="Your password" error={errors.password}>
                        <input name="password" type="password" autoComplete="current-password" required autoFocus />
                    </Field>
                    <button type="button" className="control" onClick={() => setAsking(false)}>
                        Cancel
                    </button>
                    <button type="submit" className={danger ? style : 'control primary'} disabled={processing}>
                        {label}
                    </button>
                </>
            )}
        </Form>
    );
}
