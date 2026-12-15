import { useState, type ReactNode } from 'react';

/** Asks once, in place, before something is gone: the button that started it becomes the question. */
export default function ConfirmDelete({
    question,
    action,
    onConfirm,
    children,
}: {
    question: string;
    /** What the red button says it does, such as "Delete monitor". */
    action: string;
    onConfirm: () => void;
    /** The button that asks; it calls `ask` when pressed. */
    children: (ask: () => void) => ReactNode;
}) {
    const [asking, setAsking] = useState(false);
    if (!asking) return children(() => setAsking(true));
    return (
        <span className="actions" role="group" aria-label={question}>
            <button type="button" className="control danger" onClick={onConfirm}>
                {action}
            </button>
            <button type="button" className="control" onClick={() => setAsking(false)}>
                Keep
            </button>
        </span>
    );
}
