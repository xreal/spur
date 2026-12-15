import { Head } from '@inertiajs/react';
import { Pencil } from 'lucide-react';
import { useState } from 'react';
import { adminLayout } from '@/admin/AdminShell';
import { useScope, type AdminProps } from '@/admin/scope';
import BoardEditor from '@/boards/BoardEditor';
import type { Editor } from '@/boards/catalog';
import type { Figures } from '@/boards/figures';
import Widgets from '@/boards/Grid';
import QueryWidget, { type ShownWidget } from '@/boards/QueryWidget';
import usePickers from '@/boards/usePickers';
import PageHeading from '@/components/PageHeading';
import { PanelMessage } from '@/components/Panel';

type Props = AdminProps & {
    board: { id: number; name: string; widgets: ShownWidget[] };
    /** The widget editor's pickers, sent only when a manager starts editing. */
    editor?: Editor;
} & { [prop: `widget_${string}`]: Figures | undefined };

// A board of the team's own. Each widget loads on its own, so one slow or failing read never holds up the others.
export default function Board(props: Props) {
    const { site, board, manages, period } = props;
    const scope = useScope();
    const pickers = usePickers(props.editor);
    const [editing, setEditing] = useState(false);

    function edit() {
        setEditing(true);
        pickers.load();
    }

    const show = (widget: ShownWidget) => (
        <QueryWidget widget={widget} figures={props[`widget_${widget.id}`]} currency={site.currency} period={period} />
    );

    return (
        <main className="content">
            <Head title={board.name + ' · ' + site.name} />
            <PageHeading report={scope} summary={<strong>{board.name}</strong>}>
                {manages && !editing && (
                    <button className="control" onClick={edit}>
                        <Pencil />
                        Edit board
                    </button>
                )}
            </PageHeading>
            {editing ? (
                <BoardEditor
                    board={board}
                    url={`/admin/${site.id}/boards/${board.id}`}
                    unitUrl={`/admin/${site.id}/event-units`}
                    pickers={pickers}
                    preview={show}
                    onClose={() => setEditing(false)}
                />
            ) : board.widgets.length ? (
                <Widgets widgets={board.widgets} render={show} />
            ) : (
                <section className="panel widget-stub" aria-label="No widgets">
                    <PanelMessage>
                        {manages
                            ? 'No widgets yet. Edit the board to add the metrics the team should see.'
                            : 'No widgets yet. An admin of the shop adds them.'}
                    </PanelMessage>
                </section>
            )}
        </main>
    );
}
Board.layout = adminLayout;
