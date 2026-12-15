import type { ReactNode } from 'react';

type Props = {
    title: string;
    /** Where a link to this part of a screen lands, such as Pages & search#search. */
    id?: string;
    aside?: ReactNode;
    className?: string;
    children: ReactNode;
};

// One contour per analysis: a quiet header with the title left and its actions right, then the data. Analyses stand
// beside or below each other and never hide behind tabs; a long list shows its first rows instead (see BarList).
export default function Panel({ title, id, aside, className = '', children }: Props) {
    return (
        <section id={id} className={('panel ' + className).trim()} aria-label={title}>
            <header className="panel-head">
                <h2>{title}</h2>
                {aside}
            </header>
            {children}
        </section>
    );
}

// One calm line in place of the data: there is none yet, it is on its way, or why it is missing.
export function PanelMessage({ children }: { children: ReactNode }) {
    return <p className="panel-message">{children}</p>;
}
