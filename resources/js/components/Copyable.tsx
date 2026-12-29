import type { ReactNode } from 'react';
import CopyButton from './CopyButton';

/** Code to paste somewhere else: shown in full and selectable at once, the copy button beside what it explains. */
export default function Copyable({ text, label, children }: { text: string; label: string; children: ReactNode }) {
    return (
        <div className="copyable">
            <pre className="code-block">{text}</pre>
            <div>
                <p className="panel-note">{children}</p>
                <CopyButton text={text} label={label} />
            </div>
        </div>
    );
}

/** One value to copy into another system's settings. */
export function CopyInput({ value }: { value: string }) {
    return (
        <span className="copy-field">
            <input value={value} readOnly onFocus={(event) => event.target.select()} />
            <CopyButton text={value} />
        </span>
    );
}
