import { Check } from 'lucide-react';
import type { ReactNode } from 'react';

/** What just worked, as the server answered it. Nothing happened, nothing shows. */
export default function Notice({ children }: { children: ReactNode }) {
    if (!children) return null;
    return (
        <p className="notice" role="status">
            <Check />
            <span>{children}</span>
        </p>
    );
}
