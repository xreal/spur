import { Form, Link } from '@inertiajs/react';
import { useState } from 'react';
import CardPage from '@/components/CardPage';
import Field from '@/components/Field';

// One field takes either kind of code; the switch only changes how the field helps typing it.
export default function TwoFactorChallenge() {
    const [recovery, setRecovery] = useState(false);
    return (
        <CardPage
            title="Enter your code"
            intro={
                recovery
                    ? 'Enter one of the recovery codes you saved when you turned on two-factor sign-in. Each works once.'
                    : 'Open your authenticator app and enter the 6-digit code for this account.'
            }
            footer={<Link href="/login">Start over</Link>}
        >
            <Form action="/two-factor-challenge" method="post" resetOnError className="card-form">
                {({ errors, processing }) => (
                    <>
                        <Field label={recovery ? 'Recovery code' : 'Code'} error={errors.code}>
                            {recovery ? (
                                <input
                                    key="recovery"
                                    name="code"
                                    autoComplete="off"
                                    autoCapitalize="none"
                                    spellCheck={false}
                                    placeholder="abcde-fghij"
                                    required
                                    autoFocus
                                />
                            ) : (
                                <input
                                    key="totp"
                                    name="code"
                                    inputMode="numeric"
                                    autoComplete="one-time-code"
                                    pattern="[0-9 ]*"
                                    maxLength={7}
                                    required
                                    autoFocus
                                />
                            )}
                        </Field>
                        <button type="submit" className="control primary" disabled={processing}>
                            Continue
                        </button>
                        <button type="button" className="auth-link" onClick={() => setRecovery(!recovery)}>
                            {recovery ? 'Use a code from my app' : 'Lost your phone? Use a recovery code'}
                        </button>
                    </>
                )}
            </Form>
        </CardPage>
    );
}
