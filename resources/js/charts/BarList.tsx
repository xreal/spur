import type { ReactNode } from 'react';

/** A wide column steps aside when its list gets narrow; the name and the strong figure always stay. */
type Column<T> = { label: string; value: (row: T) => ReactNode; strong?: boolean; wide?: boolean };

type Props<T> = {
    rows: T[];
    caption: string;
    name: string;
    label: (row: T) => ReactNode;
    measure: (row: T) => number;
    columns: Column<T>[];
    rowKey: (row: T) => string;
    onSelect?: (row: T) => void;
};

// A ranked list whose bar sits behind the name, so the label stays readable and the length stays comparable.
export default function BarList<T>({ rows, caption, name, label, measure, columns, rowKey, onSelect }: Props<T>) {
    const max = Math.max(0, ...rows.map(measure)) || 1;
    return (
        <table className="bar-list">
            <caption className="sr-only">{caption}</caption>
            <thead>
                <tr>
                    <th scope="col">{name}</th>
                    {columns.map((column) => (
                        <th key={column.label} scope="col" data-wide={column.wide}>
                            {column.label}
                        </th>
                    ))}
                </tr>
            </thead>
            <tbody>
                {rows.map((row) => {
                    const content = (
                        <>
                            <span className="bar" style={{ inlineSize: (100 * measure(row)) / max + '%' }} />
                            <span className="bar-label">{label(row)}</span>
                        </>
                    );
                    return (
                        <tr key={rowKey(row)}>
                            <th scope="row">
                                {onSelect ? (
                                    <button className="bar-cell" onClick={() => onSelect(row)}>
                                        {content}
                                    </button>
                                ) : (
                                    <span className="bar-cell">{content}</span>
                                )}
                            </th>
                            {columns.map((column) => (
                                <td key={column.label} data-strong={column.strong} data-wide={column.wide}>
                                    {column.value(row)}
                                </td>
                            ))}
                        </tr>
                    );
                })}
            </tbody>
        </table>
    );
}
