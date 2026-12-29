import { Fragment, type ReactNode } from 'react';
import type { Placed } from './layout';

export function Grid({ children }: { children: ReactNode }) {
    return (
        <div className="board">
            <div className="board-grid">{children}</div>
        </div>
    );
}

/**
 * The one renderer of a board: its visible widgets in order, each at its width. An aside takes a row of its own
 * right below the widget it follows.
 */
export default function Widgets<W extends Placed>({
    widgets,
    render,
    aside,
}: {
    widgets: W[];
    render: (widget: W) => ReactNode;
    aside?: { after?: string; node: ReactNode };
}) {
    return (
        <Grid>
            {widgets
                .filter((widget) => !widget.hidden)
                .map((widget) => (
                    <Fragment key={widget.id}>
                        <div className="widget" data-size={widget.size}>
                            {render(widget)}
                        </div>
                        {aside?.after === widget.id && aside.node && <div className="widget">{aside.node}</div>}
                    </Fragment>
                ))}
        </Grid>
    );
}
