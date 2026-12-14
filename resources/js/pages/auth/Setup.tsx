import { Form } from '@inertiajs/react';
import CardPage from '@/components/CardPage';
import Field from '@/components/Field';

// The first run of a new installation: whoever opens it first becomes the owner. Where the installer printed a setup
// code, only who has the server's code gets that far.
export default function Setup({ asksForCode }: { asksForCode: boolean }) {
    return (
        <CardPage
            title="Set up your account"
            intro="You are the first person here, so you become the admin of your team. Add your shops next."
        >
            <Form
                action="/setup"
                method="post"
                resetOnError={['password', 'password_confirmation']}
                className="card-form"
            >
                {({ errors, processing }) => (
                    <>
                        {asksForCode && (
                            <Field
                                label="Setup code"
                                error={errors.code}
                                hint={
                                    <>
                                        The installer printed it. Run <code>spur setup-code</code> on the server to see
                                        it again.
                                    </>
                                }
                            >
                                <input
                                    name="code"
                                    autoComplete="off"
                                    autoCapitalize="characters"
                                    spellCheck={false}
                                    maxLength={64}
                                    placeholder="XXXX-XXXX-XXXX"
                                    required
                                    autoFocus
                                />
                            </Field>
                        )}
                        <Field label="Your name" error={errors.name}>
                            <input name="name" autoComplete="name" maxLength={255} required autoFocus={!asksForCode} />
                        </Field>
                        <Field label="Email" error={errors.email}>
                            <input name="email" type="email" autoComplete="username" maxLength={255} required />
                        </Field>
                        <Field label="Password" error={errors.password} hint="At least 8 characters.">
                            <input name="password" type="password" autoComplete="new-password" minLength={8} required />
                        </Field>
                        <Field label="Repeat the password">
                            <input
                                name="password_confirmation"
                                type="password"
                                autoComplete="new-password"
                                minLength={8}
                                required
                            />
                        </Field>
                        <Field label="Team name" error={errors.team} hint="Usually your company.">
                            <input name="team" autoComplete="organization" maxLength={255} required />
                        </Field>
                        <button type="submit" className="control primary" disabled={processing}>
                            Create account
                        </button>
                    </>
                )}
            </Form>
        </CardPage>
    );
}
