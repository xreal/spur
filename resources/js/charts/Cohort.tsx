import type { CSSProperties } from 'react';
import { number, percent } from '@/lib/format';

export type CohortRow = { label: string; size: number; rates: (number | null)[] };

// Rates share one sequential scale across the table, so a strong cohort stands out in any column.
export default function Cohort({ rows, columns, caption }: { rows: CohortRow[]; columns: string[]; caption: string }) {
    const max = Math.max(...rows.flatMap((row) => row.rates.filter((rate) => rate !== null)), 0.01);
    return (
        <table className="cohort" style={{ '--columns': columns.length } as CSSProperties}>
            <caption className="sr-only">{caption}</caption>
            <thead>
                <tr>
                    <th scope="col">First order</th>
                    <th scope="col">Customers</th>
                    {columns.map((column) => (
                        <th key={column} scope="col">
                            {column}
                        </th>
                    ))}
                </tr>
            </thead>
            <tbody>
                {rows.map((row) => (
                    <tr key={row.label}>
                        <th scope="row">{row.label}</th>
                        <td className="cohort-size">{number(row.size)}</td>
                        {row.rates.map((rate, i) =>
                            rate === null ? (
                                <td key={columns[i]} className="cohort-open" aria-label="Not yet known" />
                            ) : (
                                <td
                                    key={columns[i]}
                                    data-strong={rate / max > 0.55}
                                    style={{ '--level': Math.round((100 * rate) / max) + '%' } as CSSProperties}
                                >
                                    {percent(rate, 0)}
                                </td>
                            ),
                        )}
                    </tr>
                ))}
            </tbody>
        </table>
    );
}
