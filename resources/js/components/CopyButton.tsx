import { Check, Copy } from 'lucide-react';
import { useEffect, useState } from 'react';

type State = 'idle' | 'copied' | 'failed';

// The clipboard needs a secure context; on plain http the text stays selectable, and the button says so.
export default function CopyButton({ text, label = 'Copy' }: { text: string; label?: string }) {
    const [state, setState] = useState<State>('idle');
    useEffect(() => {
        if (state === 'idle') return;
        const reset = setTimeout(() => setState('idle'), 2000);
        return () => clearTimeout(reset);
    }, [state]);

    async function copy() {
        try {
            await navigator.clipboard.writeText(text);
            setState('copied');
        } catch {
            setState('failed');
        }
    }

    return (
        <button type="button" className="control" onClick={copy} aria-live="polite">
            {state === 'copied' ? <Check /> : <Copy />}
            {state === 'copied' ? 'Copied' : state === 'failed' ? 'Select and copy it' : label}
        </button>
    );
}
