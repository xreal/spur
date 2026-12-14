import { Form, Link } from '@inertiajs/react';
import CardPage from '@/components/CardPage';
import Field from '@/components/Field';

export default function Login() {
    return (
        <CardPage title="Sign in">
            <Form
                action="/login"
                method="post"
                transform={(data) => ({ ...data, remember: data.remember === 'on' })}
                resetOnError={['password']}
                className="card-form"
            >
                {({ errors, processing }) => (
                    <>
                        <Field label="Email" error={errors.email}>
                            <input name="email" type="email" autoComplete="username" required autoFocus />
                        </Field>
                        <Field label="Password" error={errors.password}>
                            <input name="password" type="password" autoComplete="current-password" required />
                        </Field>
                        <div className="auth-row">
                            <label className="field-check">
                                <input type="checkbox" name="remember" />
                                <span>Keep me signed in</span>
                            </label>
                            <Link href="/forgot-password">Forgot your password?</Link>
                        </div>
                        <button type="submit" className="control primary" disabled={processing}>
                            Sign in
                        </button>
                    </>
                )}
            </Form>
        </CardPage>
    );
}
