import { Link } from '@inertiajs/react';
import { ArrowUpRight } from 'lucide-react';
import type { ReactNode } from 'react';

/** One provable finding: what happened and how big it is, then the way to the screen that shows the cases. */
export type Notice = {
    key: string;
    icon: ReactNode;
    title: ReactNode;
    detail?: ReactNode;
    /** Without href where the screen with the cases is out of reach, such as on a share link. */
    action: { label: string; href?: string };
};

const most = 3;

/**
 * What needs a look, under the figures. Callers list the notices by severity; a good day has none, and then
 * nothing is shown, not even an empty frame.
 */
export default function Attention({ notices = [] }: { notices?: Notice[] }) {
    if (!notices.length) return null;
    return (
        <section className="attention-list" aria-label="Needs attention">
            {notices.slice(0, most).map(({ key, icon, title, detail, action }) => (
                <div key={key} className="panel attention">
                    <span className="attention-icon">{icon}</span>
                    <p>
                        <strong>{title}</strong>
                        {detail && <span>{detail}</span>}
                    </p>
                    {action.href && (
                        <Link className="control overview-link" href={action.href}>
                            {action.label} <ArrowUpRight />
                        </Link>
                    )}
                </div>
            ))}
        </section>
    );
}
