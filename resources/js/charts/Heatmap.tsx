import type { CSSProperties } from 'react';

type Props = {
    rows: string[];
    columns: string[];
    values: number[][];
    caption: string;
    describe: (row: number, column: number) => string;
    /** Column indexes that get a visible label under the grid. */
    ticks: number[];
};

// One hue, more is stronger. The strongest cell is outlined so the peak reads without hunting for it.
export default function Heatmap({ rows, columns, values, caption, describe, ticks }: Props) {
    const max = Math.max(...values.flat(), 1);
    const peak = values.flat().indexOf(max);
    return (
        <table className="heatmap" style={{ '--columns': columns.length } as CSSProperties}>
            <caption className="sr-only">{caption}</caption>
            <colgroup>
                <col className="heatmap-labels" />
                <col span={columns.length} />
            </colgroup>
            <tbody>
                {rows.map((row, r) => (
                    <tr key={row}>
                        <th scope="row">{row}</th>
                        {values[r].map((value, c) => (
                            <td
                                key={columns[c]}
                                title={describe(r, c)}
                                data-peak={r * columns.length + c === peak}
                                style={{ '--level': Math.round((100 * value) / max) + '%' } as CSSProperties}
                            >
                                <span className="sr-only">{describe(r, c)}</span>
                            </td>
                        ))}
                    </tr>
                ))}
            </tbody>
            <tfoot aria-hidden>
                <tr>
                    <td />
                    {columns.map((column, c) => (
                        <td key={column}>{ticks.includes(c) ? column : ''}</td>
                    ))}
                </tr>
            </tfoot>
        </table>
    );
}
