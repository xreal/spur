import { router, usePage } from '@inertiajs/react';
import { Check, Eye, EyeOff, RotateCcw, Users, X } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { PanelMessage } from '@/components/Panel';
import Arrange from './Arrange';
import Widgets from './Grid';
import { change, endOfRow, sameLayout, sourceNames, type Board as Arranged, type PanelWidget } from './layout';

/** What a board can show: each widget's title, the prop its figures arrive in and how it renders them. */
export type Panels = Record<string, { title: string; prop: string; render: () => ReactNode }>;

type Props = {
    board: Arranged;
    panels: Panels;
    /** Where the layouts of this board are saved, such as /admin/2. */
    base: string;
    customizing: boolean;
    onClose: () => void;
    /** What stands in a row of its own below the row of a panel, or below the first one while that is hidden. */
    aside?: { below: string; node: ReactNode };
};

/**
 * The overview's board: its visible panels, or, while customizing, a draft of every panel, hidden ones included.
 * Only saving asks the server, which then reads the figures that became visible.
 */
export default function Board({ board, panels, base, customizing, onClose, aside }: Props) {
    if (customizing) return <Customizer board={board} panels={panels} base={base} onClose={onClose} />;
    const widgets = board.layout.widgets.filter((widget) => panels[widget.id] && !widget.hidden);
    return (
        <Widgets
            widgets={widgets}
            render={(widget) => panels[widget.id].render()}
            aside={
                aside && {
                    after: endOfRow(widgets, aside.below) ?? endOfRow(widgets, widgets[0]?.id),
                    node: aside.node,
                }
            }
        />
    );
}

function Customizer({ board, panels, base, onClose }: Omit<Props, 'customizing' | 'aside'>) {
    const { props } = usePage<Record<string, unknown>>();
    const manages = props.manages === true;
    const [draft, setDraft] = useState(() => board.layout.widgets.filter((w) => panels[w.id]));
    const [saving, setSaving] = useState(false);
    const title = (widget: PanelWidget) => panels[widget.id].title;

    // Widgets the board hid were never read, so saving asks for the figures of those it now shows.
    function save(url: string) {
        const unread = draft
            .filter((w) => !w.hidden && props[panels[w.id].prop] === undefined)
            .map((w) => panels[w.id].prop);
        setSaving(true);
        router.put(
            url,
            { widgets: draft },
            {
                only: ['board', ...new Set(unread)],
                preserveScroll: true,
                preserveState: true,
                onSuccess: onClose,
                onFinish: () => setSaving(false),
            },
        );
    }

    function forget() {
        setSaving(true);
        router.delete(base + '/layout', { preserveScroll: true, onSuccess: onClose, onFinish: () => setSaving(false) });
    }

    const served = (widget: PanelWidget) =>
        props[panels[widget.id].prop] !== undefined ||
        board.layout.widgets.some((w) => w.id === widget.id && !w.hidden);

    return (
        <div className="customizing">
            <div className="board-toolbar" role="toolbar" aria-label="Customize overview">
                <p>
                    <strong>Customize overview</strong>
                    <span id="board-hint">
                        {sourceNames[board.source]} · Drag panels, or move one with the arrow keys on its handle.
                    </span>
                </p>
                <div className="actions">
                    <button
                        className="control"
                        disabled={saving || sameLayout(draft, board.default.widgets)}
                        onClick={() => setDraft(board.default.widgets)}
                    >
                        <RotateCcw />
                        Restore default
                    </button>
                    {board.source === 'member' && (
                        <button className="control" disabled={saving} onClick={forget}>
                            Use shared layout
                        </button>
                    )}
                    <button className="control" disabled={saving} onClick={onClose}>
                        <X />
                        Cancel
                    </button>
                    {manages && (
                        <button className="control" disabled={saving} onClick={() => save(base + '/team-layout')}>
                            <Users />
                            Save for team
                        </button>
                    )}
                    <button className="control primary" disabled={saving} onClick={() => save(base + '/layout')}>
                        <Check />
                        Save
                    </button>
                </div>
            </div>
            <Arrange
                widgets={draft}
                onChange={setDraft}
                title={title}
                hint="board-hint"
                controls={(widget) => (
                    <button
                        className="icon"
                        aria-label={(widget.hidden ? 'Show ' : 'Hide ') + title(widget)}
                        title={widget.hidden ? 'Show' : 'Hide'}
                        onClick={() => setDraft(change(draft, widget.id, { hidden: !widget.hidden }))}
                    >
                        {widget.hidden ? <EyeOff /> : <Eye />}
                    </button>
                )}
            >
                {(widget) =>
                    widget.hidden ? (
                        <section className="panel widget-stub" aria-label={title(widget)}>
                            <PanelMessage>Hidden from the overview</PanelMessage>
                        </section>
                    ) : served(widget) ? (
                        <div className="widget-preview" inert>
                            {panels[widget.id].render()}
                        </div>
                    ) : (
                        <section className="panel widget-stub" aria-label={title(widget)}>
                            <PanelMessage>Loads once you save</PanelMessage>
                        </section>
                    )
                }
            </Arrange>
        </div>
    );
}
