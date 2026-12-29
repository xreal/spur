import { useState, type ReactNode } from 'react';
import { number } from '@/lib/format';

/** A column that needs room steps aside in a half-width list, in a narrow third, or only on a phone; the name and the strong figure stay. */
type Column<T> = { label: string; value: (row: T) => ReactNode; strong?: boolean; needs?: 'full' | 'half' | 'third' };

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

const few = 10;

// A ranked list whose bar sits behind the name, so the label stays readable and the length stays comparable. A long
// one starts with its first rows, so the lists below it stay in reach.
export default function BarList<T>({ rows, caption, name, label, measure, columns, rowKey, onSelect }: Props<T>) {
    const [whole, setWhole] = useState(false);
    const max = Math.max(0, ...rows.map(measure)) || 1;
    // Folding away one or two rows would only trade them for a button.
    const long = rows.length > few + 2;
    const shown = long && !whole ? rows.slice(0, few) : rows;
    const list = (
        <table className="bar-list">
            <caption className="sr-only">{caption}</caption>
            <thead>
                <tr>
                    <th scope="col">{name}</th>
                    {columns.map((column) => (
                        <th key={column.label} scope="col" data-needs={column.needs}>
                            {column.label}
                        </th>
                    ))}
                </tr>
            </thead>
            <tbody>
                {shown.map((row) => {
                    const content = (
                        <>
                            {measure(row) > 0 && (
                                <span className="bar" style={{ inlineSize: (100 * measure(row)) / max + '%' }} />
                            )}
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
                                <td key={column.label} data-strong={column.strong} data-needs={column.needs}>
                                    {column.value(row)}
                                </td>
                            ))}
                        </tr>
                    );
                })}
            </tbody>
        </table>
    );
    if (!long) return list;
    return (
        <>
            {list}
            <p className="bar-list-more">
                <button type="button" className="panel-link" aria-expanded={whole} onClick={() => setWhole(!whole)}>
                    {whole ? 'Show fewer' : 'Show all ' + number(rows.length)}
                </button>
            </p>
        </>
    );
}
