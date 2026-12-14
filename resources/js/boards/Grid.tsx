import type { ReactNode } from 'react';
import type { Placed } from './layout';

export function Grid({ children }: { children: ReactNode }) {
    return (
        <div className="board">
            <div className="board-grid">{children}</div>
        </div>
    );
}

/** The one renderer of a board: its visible widgets in order, each at its width. */
export default function Widgets<W extends Placed>({
    widgets,
    render,
}: {
    widgets: W[];
    render: (widget: W) => ReactNode;
}) {
    return (
        <Grid>
            {widgets
                .filter((widget) => !widget.hidden)
                .map((widget) => (
                    <div key={widget.id} className="widget" data-size={widget.size}>
                        {render(widget)}
                    </div>
                ))}
        </Grid>
    );
}
