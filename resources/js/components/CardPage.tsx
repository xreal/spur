import { Head, Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';
import type { AuthProps } from '@/auth/user';

/**
 * The one card of every page outside the dashboard: signing in, the first run, adding a site, invitations, alert
 * links and errors. The brand sits above it, a way out below.
 */
export default function CardPage({
    title,
    documentTitle = title,
    intro,
    footer,
    wide = false,
    children,
}: {
    title: string;
    /** The browser tab's title, where the heading is a sentence. */
    documentTitle?: string;
    intro?: ReactNode;
    /** A way out below the card, such as back to signing in. */
    footer?: ReactNode;
    /** Room for two fields side by side. */
    wide?: boolean;
    children?: ReactNode;
}) {
    const { name, status } = usePage<AuthProps>().props;
    return (
        <main className="card-page">
            <Head title={documentTitle} />
            <Link href="/" className="card-brand">
                <img src="/mark.svg" width="24" height="24" alt="" />
                {name}
            </Link>
            <section className="floating card" data-wide={wide || undefined} aria-labelledby="card-title">
                <header>
                    <h1 id="card-title">{title}</h1>
                    {intro && <p>{intro}</p>}
                </header>
                {status && (
                    <p className="card-status" role="status">
                        {status}
                    </p>
                )}
                {children}
            </section>
            {footer && <p className="card-footer">{footer}</p>}
        </main>
    );
}
