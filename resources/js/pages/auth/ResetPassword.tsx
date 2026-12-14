import { Form, Link } from '@inertiajs/react';
import CardPage from '@/components/CardPage';
import Field from '@/components/Field';

export default function ResetPassword({ token, email }: { token: string; email: string }) {
    return (
        <CardPage title="Choose a new password" footer={<Link href="/login">Back to sign in</Link>}>
            <Form action="/reset-password" method="post" resetOnError className="card-form">
                {({ errors, processing }) => (
                    <>
                        <input type="hidden" name="token" value={token} />
                        <Field label="Email" error={errors.email}>
                            <input name="email" type="email" autoComplete="username" defaultValue={email} readOnly />
                        </Field>
                        <Field label="New password" error={errors.password} hint="At least 8 characters.">
                            <input
                                name="password"
                                type="password"
                                autoComplete="new-password"
                                minLength={8}
                                required
                                autoFocus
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
                        <button type="submit" className="control primary" disabled={processing}>
                            Save password
                        </button>
                    </>
                )}
            </Form>
        </CardPage>
    );
}
