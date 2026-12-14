import type { ReactNode } from 'react';

// A labelled control with its error right under it, or a quiet hint while there is none.
export default function Field({
    label,
    error,
    hint,
    children,
}: {
    label: string;
    error?: string;
    hint?: ReactNode;
    children: ReactNode;
}) {
    return (
        <label className="field" data-invalid={error ? true : undefined}>
            <span>{label}</span>
            {children}
            {error ? <small role="alert">{error}</small> : hint && <small>{hint}</small>}
        </label>
    );
}
