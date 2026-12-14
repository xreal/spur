import { Form, Link } from '@inertiajs/react';
import CardPage from '@/components/CardPage';
import Field from '@/components/Field';

export default function ForgotPassword() {
    return (
        <CardPage
            title="Reset your password"
            intro="Enter the address you sign in with. We'll email you a link to choose a new password."
            footer={<Link href="/login">Back to sign in</Link>}
        >
            <Form action="/forgot-password" method="post" className="card-form">
                {({ errors, processing }) => (
                    <>
                        <Field label="Email" error={errors.email}>
                            <input name="email" type="email" autoComplete="username" required autoFocus />
                        </Field>
                        <button type="submit" className="control primary" disabled={processing}>
                            Email me a link
                        </button>
                    </>
                )}
            </Form>
        </CardPage>
    );
}
