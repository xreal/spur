import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

/** One thing in a `rows` list: what it is, one line about it, and what can be done with it at the end. */
export default function Row({
    icon: Icon,
    kind,
    title,
    detail,
    actions,
    children,
}: {
    icon?: LucideIcon;
    /** What the icon says, where nothing else in the row does. */
    kind?: string;
    title: ReactNode;
    detail: ReactNode;
    actions?: ReactNode;
    children?: ReactNode;
}) {
    return (
        <li className="row">
            {Icon && <Icon aria-label={kind} aria-hidden={kind ? undefined : true} />}
            <div className="row-name">
                <strong>{title}</strong>
                <span>{detail}</span>
                {children}
            </div>
            {actions && <div className="actions">{actions}</div>}
        </li>
    );
}
